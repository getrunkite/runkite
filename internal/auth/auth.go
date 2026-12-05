// Package auth implements authentication middleware for the Agent Protocol API.
// Auth is opt-in: when no provider is configured (type=none), all requests pass through.
package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/getrunkite/runkite/internal/execution"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

// AuthResult is the output of a successful authentication.
type AuthResult struct {
	Provenance  *models.IdentityProvenance `json:"identity_provenance,omitempty"`
	Identity    string                     `json:"identity"`
	Permissions []string                   `json:"permissions,omitempty"`
	// TenantID scopes this caller's data for multi-tenancy.
	// Empty means "no tenant claim configured" -- resolves to
	// tenant.DefaultTenant, not an error; multi-tenancy is opt-in.
	TenantID string `json:"tenant_id,omitempty"`
	// DisplayName and Extra exist for the Factory Graph runtime.user
	// passthrough (see internal/transport.UserContext / the Python
	// runner's factory_graph.py): JWT (extra_claims/forward_token/
	// forward_headers), API-key entry metadata, and webhook user
	// fields all populate Extra. Never used for authorization
	// decisions in Go -- purely forwarded to the runner.
	DisplayName string                 `json:"display_name,omitempty"`
	Extra       map[string]interface{} `json:"extra,omitempty"`
	// identityMissing records provider compatibility placeholders which are
	// not verified principals and cannot enter the scoped review surface.
	identityMissing bool
	// delegatedJWT is captured only from strict JWT authentication with explicit
	// token forwarding. Extra and forwarded headers never establish this proof.
	delegatedJWT string
}

// Provider is the interface all auth providers implement.
type Provider interface {
	Authenticate(r *http.Request) (*AuthResult, error)
}

// ErrUnauthorized is returned when authentication fails.
type ErrUnauthorized struct {
	Message string
}

func (e *ErrUnauthorized) Error() string { return e.Message }

// ErrForbidden is returned when the user is authenticated but not allowed.
type ErrForbidden struct {
	Message string
}

func (e *ErrForbidden) Error() string { return e.Message }

// Header names for runner authentication on /internal/* HTTP routes. Mirrors
// the gRPC metadata keys (runner-kind/runner-token) used by the bridge
// server's interceptors -- same credential, same trust boundary, just
// carried over HTTP instead of gRPC metadata.
const (
	HeaderRunnerKind  = "X-Runner-Kind"
	HeaderRunnerToken = "X-Runner-Token"
	// HeaderTenantID is sent by runners on /internal/* that are not
	// run-bound (schema publish, status, A2A, connector metadata). On
	// run-bound proxy paths (store/vectors/connector session+MCP),
	// tenant is derived from the in-flight RunAssignment instead -- see
	// MiddlewareOpts.Inflight and requiresRunBinding. When
	// RUNNER_TENANTS_<KIND> is set, the effective tenant (header claim
	// or assignment) must be on that kind's allow-list.
	HeaderTenantID       = "X-Runkite-Tenant-Id"
	HeaderTenantIDBase64 = "X-Runkite-Tenant-Id-B64"
	// HeaderSimulation marks a create-run as fixture replay. The server
	// sets run metadata.simulation = true only when this is set and the
	// caller is allowed (see AllowsSimulation). Clients cannot set the
	// flag through the metadata body.
	HeaderSimulation = "X-Runkite-Simulation"
)

// MiddlewareOpts configures optional authorization behavior for Middleware.
type MiddlewareOpts struct {
	// StrictPermissions rejects authenticated callers whose app-level
	// permissions list is empty (see authorized). Default false preserves
	// the backward-compatible "empty = unrestricted" convention.
	StrictPermissions bool
	// AdminSessions, when set, accepts the Admin UI httpOnly session
	// cookie on /admin-api/* (when no Authorization/X-API-Key header is
	// present). Mutating methods require X-CSRF-Token. Bearer auth is
	// unchanged for machine clients.
	AdminSessions SessionStore
	// ReviewSessions uses a separate store and accepts scoped review cookies
	// only on the allowlisted /review-api surface.
	ReviewSessions SessionStore
	// Inflight, when set, enables run-binding on connector session/MCP,
	// store, and vector /internal/* paths: callers must present
	// X-Runkite-Run-Id + X-Runkite-Generation for an active assignment,
	// and tenant/agent are taken from that assignment (runner tenant
	// headers are ignored on those paths). Production serve always sets
	// this to the job queue; nil keeps the legacy header-only tenant
	// model (test helpers that do not wire a queue).
	Inflight InflightLookup
}

// Middleware returns an http.Handler that enforces auth before delegating to
// next with default (non-strict) permission semantics. See MiddlewareWithOpts.
func Middleware(provider Provider, adminProvider Provider, runnerTokens *RunnerTokens, next http.Handler) http.Handler {
	return MiddlewareWithOpts(provider, adminProvider, runnerTokens, MiddlewareOpts{}, next)
}

// MiddlewareWithOpts is Middleware plus MiddlewareOpts. client auth
// (provider), admin auth (adminProvider), and runner auth (runnerTokens)
// are three separate trust boundaries: provider protects the client-facing
// Agent Protocol surface, adminProvider is an optional, independent
// credential accepted ONLY for /admin-api/* (see its own doc comment below
// for why a deployment would configure one), and runnerTokens protects
// /internal/* (connector credentials, run status) which client auth always
// bypasses. Pass nil/disabled for any of the three that aren't configured
// -- adminProvider and a disabled runnerTokens are both common (local mode,
// or a deployment happy to gate /admin-api/* via the primary provider's own
// "admin" permission, the pre-existing behavior).
func MiddlewareWithOpts(provider Provider, adminProvider Provider, runnerTokens *RunnerTokens, opts MiddlewareOpts, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if isReviewAPIPath(path) || path == "/admin-api/operation-investigations" || strings.HasPrefix(path, "/admin-api/operation-investigations/") {
			w.Header().Set("Cache-Control", "no-store")
		}

		if strings.HasPrefix(path, "/admin-api/operation-investigations/") && strings.HasSuffix(path, "/export") {
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}

		// Public paths must be decided HERE, not by the mux: this
		// middleware wraps the entire API handler, so a trailing-slash
		// mismatch (or bare prefix) never reaches ServeMux's redirect
		// logic -- see isPublicPath / isInternalPath.
		if isPublicPath(r.Method, path) {
			next.ServeHTTP(w, r)
			return
		}
		if isReviewAPIPath(path) {
			serveReviewRequest(w, r, provider, opts, next)
			return
		}

		// Internal routes (runner-facing) use runner auth, not client auth.
		if isInternalPath(path) {
			kind := r.Header.Get(HeaderRunnerKind)
			if runnerTokens.Enabled() {
				token := r.Header.Get(HeaderRunnerToken)
				if kind == "" || token == "" || !runnerTokens.Validate(kind, token) {
					writeDenied(w, http.StatusUnauthorized, ReasonRunnerCredentialsInvalid,
						"invalid or missing runner credentials")
					return
				}
			}
			if runnerTokens.Enabled() {
				r = r.WithContext(withAuthenticatedRunnerKind(r.Context(), kind))
			}
			if runnerTokens.WorkloadIdentityEnabled() {
				ctx, err := runnerTokens.AuthenticateWorkloadTLS(r.Context(), r.TLS, kind)
				if err != nil {
					writeDenied(w, http.StatusUnauthorized, "workload_identity_required", "verified workload identity required")
					return
				}
				ctx, cancel := context.WithDeadline(ctx, WorkloadIdentityFromContext(ctx).NotAfter)
				defer cancel()
				r = r.WithContext(ctx)
				if opts.Inflight == nil {
					writeDenied(w, http.StatusServiceUnavailable, ReasonRunBindingLookupFailed, "workload identity requires active assignment lookup")
					return
				}
			}
			// Run-bound proxy paths: prove an active assignment and derive
			// tenant/agent from it. Inflight nil → legacy tenant header
			// (unit tests); production serve always wires the job queue.
			poolKind := execution.IsPoolKind(kind)
			if poolKind && !runnerTokens.Validate(kind, r.Header.Get(HeaderRunnerToken)) {
				writeDenied(w, http.StatusUnauthorized, ReasonRunnerCredentialsInvalid, "invalid runner credentials")
				return
			}
			poolSchema := poolKind && poolSchemaAgentAllowed(runnerTokens, kind, r)
			if poolKind && !poolSchema && opts.Inflight == nil {
				writeDenied(w, http.StatusServiceUnavailable, ReasonRunBindingLookupFailed, "execution pool requires active assignment lookup")
				return
			}
			statusProbe := r.Method == http.MethodGet && strings.HasPrefix(path, "/internal/runs/") && strings.HasSuffix(path, "/status")
			strictRun := runnerTokens.WorkloadIdentityEnabled() && strings.HasPrefix(path, "/internal/runs/") && !statusProbe
			if opts.Inflight != nil && (requiresRunBinding(path) || strictRun || (poolKind && !poolSchema && !statusProbe)) {
				ctx, ok := bindInternalRun(w, r, kind, runnerTokens, opts.Inflight)
				if !ok {
					return
				}
				if poolKind && !poolRunPathAllowed(r, RunBindingFromContext(ctx)) {
					writeDenied(w, http.StatusForbidden, "execution_pool_denied", "route is not allowed for this execution pool")
					return
				}
				if strictRun && !poolRunPathAllowed(r, RunBindingFromContext(ctx)) {
					writeDenied(w, http.StatusForbidden, "workload_run_path_mismatch", "route does not match the bound workload assignment")
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			// Optional per-run tenant from the runner (assignment.tenant_id).
			// Without this, /internal/store|* always landed in "default".
			// When RUNNER_TENANTS_<KIND> is set, the claimed tenant (missing
			// header → "default") must be on that kind's allow-list.
			claimed, validTenant := exactIdentityHeader(r, HeaderTenantID, HeaderTenantIDBase64)
			if !validTenant {
				writeDenied(w, http.StatusForbidden, ReasonRunnerTenantDenied, "invalid tenant identity header")
				return
			}
			if runnerTokens.Enabled() && !runnerTokens.AllowsTenant(kind, claimed) {
				writeDenied(w, http.StatusForbidden, ReasonRunnerTenantDenied,
					"tenant not allowed for this runner kind")
				return
			}
			ctx := r.Context()
			if claimed != "" {
				ctx = tenant.WithContext(ctx, claimed)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Browser Admin UI session cookie (httpOnly). Only when the
		// caller did not send a machine Bearer/API-Key header -- those
		// keep the existing path (no CSRF). Cookie auth requires
		// X-CSRF-Token on mutating methods.
		if isAdminAPIPath(path) && opts.AdminSessions != nil && !hasAuthHeader(r) {
			if sess := opts.AdminSessions.Get(SessionIDFromRequest(r)); sess != nil {
				if (sess.Purpose != "" && sess.Purpose != SessionPurposeAdmin) || !authorizedAdmin(&sess.Result, opts.StrictPermissions) {
					writeUnauthorized(w, "invalid admin session authority")
					return
				}
				if isMutatingMethod(r.Method) && !csrfTokenMatch(r.Header.Get(HeaderCSRF), sess.CSRF) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{"message": "invalid or missing CSRF token"})
					return
				}
				ctx := WithContext(r.Context(), &sess.Result)
				ctx = tenant.WithContext(ctx, sess.Result.TenantID)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
		}

		// An independent admin credential for the Admin API/UI, if
		// configured, is tried first for /admin-api/* only --
		// never for the client-facing surface. This exists because the
		// primary provider is often a real end-user identity system
		// (e.g. SSO) issuing short-lived tokens: fine for a browser
		// session that silently refreshes them, awkward for an
		// operator who just wants to check the dashboard and doesn't
		// want to keep re-pasting a token that expires every few
		// minutes. Falling through (rather than failing) when it's
		// absent or rejects the request preserves the pre-existing
		// path unchanged: authenticate via the primary provider and
		// require it to carry "admin".
		if isAdminAPIPath(path) && adminProvider != nil {
			if result, err := adminProvider.Authenticate(r); err == nil {
				ctx := WithContext(r.Context(), result)
				ctx = tenant.WithContext(ctx, result.TenantID)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			// Admin key absent/invalid. If a primary provider also
			// exists, fall through to it unchanged (a normal credential
			// carrying "admin" via the primary provider should still
			// work -- admin_keys is additive, not exclusive). But if
			// there's no primary provider at all, don't fall through to
			// client-facing local-dev "trust everyone" here: configuring
			// admin_keys is an explicit signal the operator wants
			// /admin-api/* protected, and silently granting access on a
			// failed/missing admin credential would make configuring a
			// credential leave the dashboard LESS protected than
			// configuring none -- the opposite of what "admin_keys" was
			// for. Fail closed instead.
			if provider == nil {
				writeUnauthorized(w, "invalid or missing admin credential")
				return
			}
		}

		if provider == nil {
			next.ServeHTTP(w, r)
			return
		}

		result, err := provider.Authenticate(r)
		if err != nil {
			status := http.StatusUnauthorized
			msg := "unauthorized"

			if e, ok := err.(*ErrForbidden); ok {
				status = http.StatusForbidden
				msg = e.Message
			} else if e, ok := err.(*ErrUnauthorized); ok {
				msg = e.Message
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"message": msg})
			return
		}

		// The Admin API/UI is a stricter tier than the rest of the
		// client-facing surface: every method,
		// including GET, requires "admin" specifically -- viewing the
		// dashboard is itself an admin action, not something "read"
		// should imply. With StrictPermissions off, empty permissions
		// still means unrestricted (backward compatible). With it on,
		// empty means denied -- admin must be explicit.
		if isAdminAPIPath(path) {
			if !authorizedAdmin(result, opts.StrictPermissions) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"message": "insufficient permissions (requires 'admin')"})
				return
			}
		} else if !authorized(result, r.Method, path, opts.StrictPermissions) && !scopedObservationRoute(result, r.Method, r.URL.EscapedPath()) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "insufficient permissions for " + r.Method + " (requires '" + requiredPermission(r.Method, path) + "')",
			})
			return
		}

		ctx := WithContext(r.Context(), result)
		ctx = tenant.WithContext(ctx, result.TenantID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// isPublicPath reports paths that must skip client auth entirely.
// Auth runs *before* the mux, so every form a browser/probe might hit
// (with or without trailing slash; GET or HEAD) has to be listed here --
// otherwise the mux never gets to redirect or serve, and the client
// sees raw 401 JSON (the /admin vs /admin/ bug).
//
// Deliberately does NOT use HasPrefix("/admin") without the slash:
// "/admin-api/..." must stay authenticated (admin permission gate),
// except the session bootstrap endpoints which authenticate the
// pasted credential inside their own handlers (or report status).
func isPublicPath(method, path string) bool {
	// Admin UI login + session probe -- handlers do their own auth.
	// Logout (DELETE) is NOT public: it requires the session cookie + CSRF.
	if path == "/admin-api/session" || path == "/admin-api/session/" || path == "/review-api/session" || path == "/review-api/session/" {
		if method == http.MethodPost || method == http.MethodGet || method == http.MethodHead {
			return true
		}
	}
	if method != http.MethodGet && method != http.MethodHead {
		return false
	}
	switch path {
	case "/health", "/health/", "/livez", "/livez/", "/readyz", "/readyz/":
		return true
	case "/admin":
		return true
	}
	return strings.HasPrefix(path, "/admin/")
}

// isInternalPath is the runner-auth surface. Bare "/internal" is included
// so it doesn't fall through to client JWT auth (same pre-mux trap).
func isInternalPath(path string) bool {
	return path == "/internal" || strings.HasPrefix(path, "/internal/")
}

// isAdminAPIPath is the stricter admin-permission gate. Bare "/admin-api"
// included for the same pre-mux reason as /admin and /internal.
func isAdminAPIPath(path string) bool {
	return path == "/admin-api" || strings.HasPrefix(path, "/admin-api/")
}

// GovernanceDecidePermission is the permission for POST /governance/decide
// and GET /governance/actions/{id}. It is not implied by "write", "read",
// or agents:<id>:run. "admin" still implies it, via hasPermission. An
// empty permission list stays unrestricted when strict mode is off, same
// as every other client route.
const GovernanceDecidePermission = "governance:decide"

// requiredPermission maps an HTTP method to the permission string a caller
// must hold to use it: reads need "read", mutations need "write", except
// the embedded governance routes, which need GovernanceDecidePermission.
// This is deliberately coarse-grained (route-level RBAC, not per-resource
// ACLs) and matches the "read"/"write" permission strings already used
// throughout the auth providers and connector config examples.
func requiredPermission(method, path string) string {
	if isGovernanceClientPath(method, path) {
		return GovernanceDecidePermission
	}
	if method == http.MethodGet || method == http.MethodHead {
		return "read"
	}
	return "write"
}

// isGovernanceClientPath reports the embedded-governance decide and poll
// routes. Checked in the auth middleware, which runs before the mux, so a
// trailing slash has to match here too.
func isGovernanceClientPath(method, path string) bool {
	path = strings.TrimSuffix(path, "/")
	if method == http.MethodPost && path == "/governance/decide" {
		return true
	}
	return method == http.MethodGet && strings.HasPrefix(path, "/governance/actions/") &&
		len(path) > len("/governance/actions/")
}

// authorized checks whether an authenticated caller may perform the given
// HTTP method on path.
//
// With strict=false (default), an EMPTY permissions list means
// "unrestricted" (backward compatible -- authenticating without
// configuring fine-grained permissions keeps today's all-access behavior;
// you only get restricted access by explicitly granting a limited list).
// With strict=true, empty means denied: every caller must carry an
// explicit read/write/admin allow-list (auth.strict_permissions).
//
// A NON-EMPTY list is always a real allow-list: the caller must hold the
// specific permission the request requires. "write" implies "read"
// (a writer can GET). "admin" implies everything. agents:<id>:run
// satisfies run-create routes and the MCP transport lifecycle. Observe grants
// admit only exact public GET/wait routes, whose handlers check stored agents.
// Neither grants cancel/store/thread mutations or embedded governance routes.
func authorized(result *AuthResult, method, path string, strict bool) bool {
	if result == nil {
		return !strict
	}
	if len(result.Permissions) == 0 {
		return !strict
	}
	return hasPermission(result.Permissions, requiredPermission(method, path), method, path)
}

// authorizedAdmin is the /admin-api/* gate: requires "admin" when
// permissions are non-empty, and with strict=true also rejects empty
// (no implicit unrestricted admin).
func authorizedAdmin(result *AuthResult, strict bool) bool {
	if result == nil {
		return !strict
	}
	if len(result.Permissions) == 0 {
		return !strict
	}
	return hasPermission(result.Permissions, "admin", "", "")
}

// AllowsSimulation is the same rule as Admin: fixture replay is tagged
// only for callers who could already mutate governance. write and
// agents:<id>:run are not enough. No auth configured (result nil) and
// empty permissions with strict=false follow the Admin convention.
func AllowsSimulation(result *AuthResult, strict bool) bool {
	return authorizedAdmin(result, strict)
}

// SimulationRequested reports whether a header value asks for fixture replay.
func SimulationRequested(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes":
		return true
	default:
		return false
	}
}

// hasPermission reports whether permissions grants required. "admin"
// always grants everything; "write" implies "read" (a writer can GET).
// An agents:<id>:run grant admits run-create and MCP lifecycle routes;
// CanRunAgent enforces the specific agent inside admission and MCP discovery.
// Observe grants admit only exact public GET/wait, checked against stored agents.
func hasPermission(permissions []string, required, method, path string) bool {
	for _, p := range permissions {
		if p == "admin" || p == required {
			return true
		}
		if required == "read" && p == "write" {
			return true
		}
		if isAgentRunPermission(p) && ((required == "write" && isRunCreatePath(method, path)) || isMCPLifecyclePath(method, path)) {
			return true
		}
		if isAgentObservePermission(p) && isRunObservationPath(method, path) {
			return true
		}
	}
	return false
}

// appPermission reports whether p is one of this control plane's own
// RBAC vocabulary strings (read/write/admin, governance roles, or
// agents:<id>:run). Anything else (OIDC consent scopes, Auth0 API
// permissions like "read:messages", custom realm roles) is not something
// authorized() understands, and must NOT be kept in AuthResult.Permissions:
// a non-empty list of unknown strings is treated as a restrictive
// allow-list and silently 403s every real request (the Keycloak scope
// bug; same class for an always-on "permissions" claim from Auth0).
func appPermission(p string) bool {
	switch p {
	case "read", "write", "admin", GovernanceDecidePermission, GovernanceReadPermission, GovernanceApprovePermission:
		return true
	default:
		return isAgentRunPermission(p) || isAgentObservePermission(p)
	}
}

// filterAppPermissions keeps only this control plane's RBAC vocabulary.
// Unknown values are dropped so IdP-native claim vocabularies collapse
// to empty. With StrictPermissions off that empty list means
// unrestricted; with it on empty means deny -- either way the foreign
// vocabulary never becomes a bogus restrictive allow-list of strings
// authorized() does not understand.
func filterAppPermissions(perms []string) []string {
	if len(perms) == 0 {
		return nil
	}
	out := make([]string, 0, len(perms))
	for _, p := range perms {
		if appPermission(p) {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parsePermissionsClaim accepts the shapes real issuers emit for a
// permissions-like claim: JSON array of strings, or a single
// space-separated string. Anything else yields nil (treated as
// "no app RBAC"), never a bogus non-empty list.
func parsePermissionsClaim(raw interface{}) []string {
	switch v := raw.(type) {
	case []interface{}:
		perms := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				perms = append(perms, s)
			}
		}
		return filterAppPermissions(perms)
	case []string:
		return filterAppPermissions(v)
	case string:
		if v == "" {
			return nil
		}
		return filterAppPermissions(strings.Fields(v))
	default:
		return nil
	}
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"message": msg})
}

// --- Context helpers ---

type contextKey struct{}

// FromContext extracts AuthResult from request context.
func FromContext(ctx context.Context) *AuthResult {
	v, _ := ctx.Value(contextKey{}).(*AuthResult)
	return v
}

// WithContext attaches AuthResult to context.
func WithContext(ctx context.Context, result *AuthResult) context.Context {
	return context.WithValue(ctx, contextKey{}, result)
}
