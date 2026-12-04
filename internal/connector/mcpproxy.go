package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// This file makes IsToolAllowed an actual enforcement gate instead of dead
// code -- previously, anyone who configured a connector's tool whitelist,
// assuming it actually restricted what a compromised or misbehaving agent
// could invoke, was trusting something that didn't do that yet.
//
// Before this file existed, GetSession handed a runner the connector's
// RAW downstream MCP URL and credentials -- the runner's own MCP client
// library (whatever the agent author wired up) then talked directly to
// the real server, completely bypassing Runkite. The advertised, filtered
// Tools list on MCPSession was advisory only: it steered a well-behaved
// agent away from denied tools, but did nothing against one that queried
// the real server directly for its own tools/list and called whatever it
// found.
//
// This proxy closes that gap the only way it structurally can be closed
// without redesigning the whole session contract: GetSession now points
// MCP.URL at THIS proxy (see registry.go) instead of the raw downstream
// URL, so every tools/call request -- regardless of which MCP client
// library the agent's own code uses -- passes through here, where a
// denied tool never reaches the downstream server at all. This also
// fixes a real correctness bug in allowedToolsForConfig() along the way: a
// deny-only filter (no allow list) couldn't be represented in the
// advisory tools list at session-creation time without knowing the full
// tool universe the downstream server exposes -- this proxy CAN
// correctly apply a deny-only filter, because it filters the downstream
// server's own real tools/list response, not a static guess.
//
// tools/call is gated and tools/list is filtered. The optional tools_only
// profile additionally restricts incoming methods and initialization
// capabilities. Without it, other methods retain the existing transport
// behavior. Runner-facing responses are request-scoped JSON, not a persistent
// SSE channel for server-initiated pushes.

// jsonRPCRequest / jsonRPCResponse are MCP's JSON-RPC 2.0 envelope --
// only the fields this proxy needs to inspect or construct, not a full
// JSON-RPC or MCP schema implementation. ID is json.RawMessage because
// JSON-RPC ids can be a string, a number, or null -- passing it through
// verbatim (not re-typing it) is what lets a real ID round-trip correctly
// regardless of which shape the caller used.
type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// toolNotAllowedCode is a custom JSON-RPC error code in the
// implementation-defined server-error range (-32000 to -32099 per the
// JSON-RPC 2.0 spec), distinct from tools/call's own "unknown tool"
// error (which would come from the downstream server, if the request
// ever reached it) -- a caller can tell "denied by policy" apart from
// "the tool doesn't exist" by checking this code.
const toolNotAllowedCode = -32000

// ProxyMCPResult is a successful proxy outcome: a JSON-RPC response body
// (which may itself carry a JSON-RPC-level error, e.g. tool-not-allowed
// or whatever the downstream server returned) and the HTTP status to
// send it with. Distinct from the error return, which is reserved for
// transport-level failures this call couldn't even get a JSON-RPC
// response for (unknown connector, circuit open, downstream unreachable)
// -- the same split GetSession already uses, so handleProxyMCPRequest
// in internal/api/server.go can reuse its exact error-handling pattern.
type ProxyMCPResult struct {
	Body       []byte
	StatusCode int
}

// ProxyMCPRequest forwards one JSON-RPC request to a connector's
// configured downstream MCP server, enforcing its tool allow/deny list
// at the two points where it actually matters. See this file's own doc
// comment for the full rationale.
func (r *Registry) ProxyMCPRequest(ctx context.Context, name string, userCtx map[string]interface{}, body []byte) (*ProxyMCPResult, error) {
	trace := actionTrace(ctx)
	target, err := r.requestTarget(ctx, name)
	if err != nil {
		trace.notDispatched("connector_target_changed")
		return nil, err
	}
	c, cfg := target.connector, target.config

	req, err := ParseMCPRequest(body)
	if err != nil {
		return nil, err
	}
	if cfg.MCP.ToolsOnly {
		if !toolsOnlyMethodAllowed(req.Method) {
			trace.notDispatched("connector_mcp_method_denied")
			return deniedMCPMethodResult(req.ID)
		}
		if req.Method == "initialize" {
			if err := clearInitializationClientCapabilities(req); err != nil {
				return nil, err
			}
		}
	}
	body = req.Body

	if req.Method == "tools/call" {
		if req.Tool == "" || !isAllowed(cfg.Tools, req.Tool) {
			trace.notDispatched("connector_tool_denied")
			return deniedToolResult(req.ID, name, req.Tool)
		}
	}
	ctx, releaseDestination, err := withDestinationPolicy(ctx, cfg)
	if err != nil {
		trace.notDispatched("connector_destination_denied")
		return nil, err
	}
	defer releaseDestination()

	if !c.breaker.Allow() {
		trace.notDispatched("connector_circuit_open")
		return nil, &ErrCircuitOpen{Connector: c.Name}
	}

	if req.Method == "tools/call" {
		if err := r.recheckToolRevision(ctx, target, req.Tool, userCtx); err != nil {
			trace.notDispatched("connector_tool_revision_changed")
			c.breaker.abandonTrial()
			return nil, err
		}
	}
	authorization, err := mcpAuthorization(ctx, c, cfg, userCtx, req.Method)
	if err != nil {
		trace.notDispatched("connector_credentials_unavailable")
		if destinationRequestError(err) != nil {
			c.breaker.abandonTrial()
		} else {
			c.breaker.RecordFailure()
		}
		return nil, err
	}

	var respBody []byte
	var statusCode int
	if cfg.MCP.Transport == "streamable_http" {
		respBody, statusCode, err = forwardStreamableMCPAuthorization(ctx, cfg.MCP.URL, authorization, req)
	} else {
		respBody, statusCode, err = forwardMCPRequestAuthorization(ctx, cfg.MCP.URL, authorization, body)
	}
	if err != nil {
		if errors.Is(err, ErrMCPDispatchBlocked) || destinationRequestError(err) != nil {
			c.breaker.abandonTrial()
		} else {
			c.breaker.RecordFailure()
		}
		return nil, fmt.Errorf("connector %s: mcp request failed: %w", name, err)
	}
	// JSON mode supplies raw response bytes; streamable mode supplies the SDK's
	// normalized result. This does not attest the original SDK negotiation wire.
	if cfg.MCP.ToolsOnly && req.Method == "initialize" && statusCode >= 200 && statusCode < 300 {
		respBody, err = toolsOnlyInitializationResponse(respBody, req.ID)
		if err != nil {
			c.breaker.RecordFailure()
			return nil, err
		}
	}
	c.breaker.RecordSuccess()
	if trace != nil && req.Method == "tools/call" {
		if err := trace.observe(respBody, req.ID, cfg.MCP.Transport == "streamable_http"); err != nil {
			return nil, err
		}
	}

	if req.Method == "tools/list" {
		respBody = filterToolsListResponse(respBody, cfg.Tools)
	}

	return &ProxyMCPResult{Body: respBody, StatusCode: statusCode}, nil
}

// deniedToolResult builds a JSON-RPC error response for a denied tool
// call. This is NOT a transport failure -- it's a normal, successful
// proxy outcome whose body happens to carry a JSON-RPC-level error, the
// same way a downstream server's own "unknown tool" response would be.
// The downstream server is never contacted for a denied call.
func deniedToolResult(id json.RawMessage, connectorName, toolName string) (*ProxyMCPResult, error) {
	return DeniedRPCResult(id, fmt.Sprintf("tool %q is not allowed by connector %q's tool filter", toolName, connectorName), nil)
}

// DeniedRPCResult builds an HTTP-200 JSON-RPC error (-32000) for a
// denied tools/call. data is optional (e.g. reason_code from policy).
// Does not contact the downstream server or the circuit breaker.
func DeniedRPCResult(id json.RawMessage, message string, data map[string]interface{}) (*ProxyMCPResult, error) {
	errBody := &jsonRPCError{
		Code:    toolNotAllowedCode,
		Message: message,
	}
	if len(data) > 0 {
		raw, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("marshal denied-tool data: %w", err)
		}
		errBody.Data = raw
	}
	resp := jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   errBody,
	}
	out, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("marshal denied-tool response: %w", err)
	}
	return &ProxyMCPResult{Body: out, StatusCode: http.StatusOK}, nil
}

// forwardMCPRequest sends body to the downstream MCP server as-is,
// injecting the connector's own access token as a Bearer credential so
// the runner never needs to see or forward raw downstream credentials
// for MCP traffic -- it only ever talks to this proxy.
func forwardMCPRequest(ctx context.Context, url, accessToken string, body []byte) ([]byte, int, error) {
	authorization := ""
	if accessToken != "" {
		authorization = "Bearer " + accessToken
	}
	return forwardMCPRequestAuthorization(ctx, url, authorization, body)
}

func forwardMCPRequestAuthorization(ctx context.Context, url, authorization string, body []byte) ([]byte, int, error) {
	trace := actionTrace(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, safeConnectorRequestError(ctx, "build MCP request failed", err)
	}
	req.Header.Set("Content-Type", "application/json")
	applyActionCorrelation(ctx, req.Header)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if err := trace.beforeDispatch(ctx); err != nil {
		return nil, 0, err
	}

	resp, err := destinationHTTPClient(ctx).Do(req)
	if err != nil {
		trace.failure("connector_transport_failed")
		return nil, 0, safeConnectorRequestError(ctx, "MCP request failed", err)
	}
	defer resp.Body.Close()
	trace.status(resp.StatusCode)

	respBody, err := readLimitedBody(resp.Body, MaxMCPResponseBytes)
	if err != nil {
		trace.failure("connector_response_incomplete")
		return nil, 0, safeConnectorRequestError(ctx, "read MCP response failed", err)
	}
	return respBody, resp.StatusCode, nil
}

// filterToolsListResponse filters a tools/list response's tool array
// against filter, using the DOWNSTREAM SERVER'S OWN real tool list --
// unlike allowedToolsForConfig() (registry.go), which only has a static allow
// list to work with at session-creation time and can't correctly
// represent a deny-only filter without knowing the full tool universe.
// Passes the response through unchanged if it doesn't parse as expected
// (e.g. the downstream server returned a JSON-RPC error instead of a
// tools/list result) -- this proxy forwards a downstream failure
// verbatim rather than masking it.
func filterToolsListResponse(body []byte, filter *ToolFilter) []byte {
	if filter == nil {
		return body
	}
	var resp map[string]json.RawMessage
	if err := json.Unmarshal(body, &resp); err != nil {
		return body
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(resp["result"], &result); err != nil || result == nil {
		return body
	}
	var tools []json.RawMessage
	if err := json.Unmarshal(result["tools"], &tools); err != nil {
		return body
	}
	filtered := make([]json.RawMessage, 0, len(tools))
	for _, raw := range tools {
		var tool map[string]json.RawMessage
		if json.Unmarshal(raw, &tool) != nil {
			continue
		}
		var name string
		if json.Unmarshal(tool["name"], &name) == nil && isAllowed(filter, name) {
			filtered = append(filtered, raw)
		}
	}
	result["tools"], _ = json.Marshal(filtered)
	resp["result"], _ = json.Marshal(result)

	out, err := json.Marshal(resp)
	if err != nil {
		return body
	}
	return out
}
