package credentials

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/getrunkite/runkite/internal/jsonvalue"
)

func (v *VaultVerification) perform(ctx context.Context, receipt *ProviderCheckReceipt) []byte {
	if ctx.Err() != nil {
		receipt.ReasonCode = "provider_destination_unavailable"
		return nil
	}
	client, cleanup, err := v.factory(ctx)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil || client == nil || client.Transport == nil || cleanup == nil {
		receipt.ReasonCode = "provider_destination_unavailable"
		return nil
	}
	// The origin-pinned transport is supplied only by trusted bootstrap. Enforce
	// redirect and cookie exclusion here as well, without mutating its client.
	bounded := *client
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	bounded.Jar = nil
	bounded.Timeout = providerCheckTimeout
	token, err := readProviderCheckToken(v.provider.cfg.TokenFile)
	if err != nil {
		receipt.ReasonCode = "provider_material_unavailable"
		return nil
	}
	body, status, err := v.request(ctx, &bounded, token, http.MethodGet, "auth/token/lookup-self", nil)
	if err != nil {
		receipt.SelfLookup = "unavailable"
		receipt.ReasonCode = "provider_self_lookup_unavailable"
		clear(body)
		return token
	}
	if status != http.StatusOK {
		receipt.SelfLookup = "unavailable"
		receipt.ReasonCode = "provider_self_lookup_unavailable"
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			receipt.SelfLookup = "denied"
			receipt.ReasonCode = "provider_self_lookup_denied"
		}
		clear(body)
		return token
	}
	valid := providerCheckSelfResponse(body, token, receipt)
	clear(body)
	if !valid {
		return token
	}
	paths := []string{v.provider.cfg.Mount + "/creds/" + v.provider.cfg.Role, "sys/leases/lookup", "sys/leases/renew", "sys/leases/revoke"}
	body, status, err = v.request(ctx, &bounded, token, http.MethodPost, "sys/capabilities-self", map[string]any{"paths": paths})
	if err != nil || status != http.StatusOK {
		receipt.ReasonCode = "provider_capabilities_unavailable"
		clear(body)
		return token
	}
	capabilities, valid := providerCheckCapabilitiesResponse(body, paths)
	clear(body)
	if !valid {
		receipt.ReasonCode = "provider_response_invalid"
		return token
	}
	receipt.Capabilities = capabilities
	receipt.ReasonCode = "provider_capabilities_reported"
	return token
}

func (v *VaultVerification) request(ctx context.Context, client *http.Client, token []byte, method, path string, payload any) ([]byte, int, error) {
	if ctx.Err() != nil {
		return nil, 0, ErrProviderCheckUnavailable
	}
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return nil, 0, ErrProviderCheckUnavailable
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, v.provider.cfg.Address+"/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, ErrProviderCheckUnavailable
	}
	req.Header.Set("X-Vault-Token", string(token))
	if v.provider.cfg.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", v.provider.cfg.Namespace)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, 0, ErrProviderCheckUnavailable
	}
	if response == nil || response.Body == nil {
		return nil, 0, ErrProviderCheckUnavailable
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(raw) > 65536 {
		clear(raw)
		return nil, response.StatusCode, ErrProviderCheckUnavailable
	}
	return raw, response.StatusCode, nil
}

func providerCheckData(raw []byte) (map[string]any, bool) {
	decoded, err := jsonvalue.DecodeUnique(raw)
	if err != nil {
		return nil, false
	}
	root, ok := decoded.(map[string]any)
	if !ok {
		return nil, false
	}
	// Wrapped or mixed authentication responses do not establish a direct
	// self-lookup observation. Never unwrap or return their credential material.
	if root["wrap_info"] != nil || root["auth"] != nil || root["errors"] != nil {
		return nil, false
	}
	data, ok := root["data"].(map[string]any)
	return data, ok
}

func providerCheckInteger(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := number.Int64()
	return n, err == nil && n >= 0
}

func providerCheckSelfResponse(raw, token []byte, receipt *ProviderCheckReceipt) bool {
	receipt.SelfLookup = "malformed"
	receipt.ReasonCode = "provider_response_invalid"
	data, ok := providerCheckData(raw)
	if !ok {
		return false
	}
	id, ok := data["id"].(string)
	if !ok || subtle.ConstantTimeCompare([]byte(id), token) != 1 {
		return false
	}
	numUses, ok := providerCheckInteger(data["num_uses"])
	if !ok {
		return false
	}
	if numUses != 0 {
		receipt.SelfLookup = "limited_use"
		receipt.ReasonCode = "limited_use_token_not_supported"
		return false
	}
	tokenType, ok := data["type"].(string)
	if !ok || tokenType == "" {
		return false
	}
	if tokenType != "service" {
		receipt.SelfLookup = "unsupported_token"
		receipt.ReasonCode = "token_type_not_supported"
		return false
	}
	ttl, ok := providerCheckInteger(data["ttl"])
	if !ok || ttl > int64((1<<63-1)/time.Second) {
		return false
	}
	// Bound evidence by request-start plus reported TTL, not response receipt,
	// so a slow response cannot extend a provider's remaining lifetime.
	if ttl > 0 {
		providerCheckExpiry(receipt, receipt.StartedAt.Add(time.Duration(ttl)*time.Second))
	}
	if value := data["expire_time"]; value != nil {
		expiry, valid := value.(string)
		if !valid {
			return false
		}
		if expiry != "" {
			at, err := time.Parse(time.RFC3339Nano, expiry)
			if err != nil {
				return false
			}
			providerCheckExpiry(receipt, at.UTC())
		}
	}
	receipt.SelfLookup = "accepted"
	receipt.ReasonCode = "provider_check_observed"
	return true
}

func providerCheckExpiry(receipt *ProviderCheckReceipt, at time.Time) {
	if receipt.EvidenceExpiresAt == nil || at.Before(*receipt.EvidenceExpiresAt) {
		receipt.EvidenceExpiresAt = &at
	}
}

func providerCheckCapabilitiesResponse(raw []byte, paths []string) (ProviderCheckCapabilities, bool) {
	data, ok := providerCheckData(raw)
	if !ok || len(data) != len(paths) {
		return ProviderCheckCapabilities{}, false
	}
	states := make([]string, len(paths))
	for i, path := range paths {
		values, valid := data[path].([]any)
		if !valid || len(values) == 0 || len(values) > 10 {
			return ProviderCheckCapabilities{}, false
		}
		wanted := "update"
		if i == 0 {
			wanted = "read"
		}
		present, denied := false, false
		seen := map[string]bool{}
		for _, value := range values {
			capability, valid := value.(string)
			if !valid || seen[capability] {
				return ProviderCheckCapabilities{}, false
			}
			seen[capability] = true
			switch capability {
			case "create", "read", "update", "delete", "list", "sudo", "patch", "root", "deny", "subscribe":
			default:
				return ProviderCheckCapabilities{}, false
			}
			present = present || capability == wanted || capability == "root"
			denied = denied || capability == "deny"
		}
		if denied && len(values) != 1 {
			return ProviderCheckCapabilities{}, false
		}
		states[i] = "reported_missing"
		if present && !denied {
			states[i] = "reported_present"
		}
	}
	return ProviderCheckCapabilities{states[0], states[1], states[2], states[3]}, true
}
