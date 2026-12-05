package policy

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/jsonvalue"
)

// ParsePreviewRequest accepts one bounded, unique-key JSON document. Schema keys
// are exact; business argument keys and identity bytes are never normalized.
func ParsePreviewRequest(raw []byte) (*PreviewRequest, error) {
	if len(raw) == 0 || len(raw) > MaxPreviewBytes || !previewJSONDepth(raw) {
		return nil, ErrPreviewInvalid
	}
	value, err := jsonvalue.DecodeUnique(raw)
	if err != nil || !previewSchemaKeys(value, reflect.TypeFor[PreviewRequest]()) {
		return nil, ErrPreviewInvalid
	}
	var request PreviewRequest
	if err := json.Unmarshal(raw, &request); err != nil || validatePreviewRequest(&request) != nil {
		return nil, ErrPreviewInvalid
	}
	return &request, nil
}

func previewJSONDepth(raw []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return depth == 0
		}
		if err != nil {
			return false
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '{', '[':
				depth++
				if depth > maxPreviewDepth {
					return false
				}
			case '}', ']':
				depth--
			}
		}
	}
}

func previewSchemaKeys(value any, typ reflect.Type) bool {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == reflect.TypeFor[json.RawMessage]() {
		return true
	}
	if value == nil {
		return false
	}
	switch typ.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		fields := make(map[string]reflect.Type, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name != "" && name != "-" {
				fields[name] = field.Type
			}
		}
		for key, child := range object {
			field, exists := fields[key]
			if !exists || !previewSchemaKeys(child, field) {
				return false
			}
		}
		if typ == reflect.TypeFor[PreviewRemoteFixture]() {
			_, present := object["contract_revision"]
			return present // An explicitly declared empty legacy revision is valid.
		}
	case reflect.Slice:
		array, ok := value.([]any)
		if !ok {
			return false
		}
		for _, child := range array {
			if !previewSchemaKeys(child, typ.Elem()) {
				return false
			}
		}
	}
	return true
}

func validatePreviewRequest(request *PreviewRequest) error {
	if request == nil || request.SchemaVersion != 1 || !previewDigest(request.ExpectedSourceDigest, "preview-source-v1-") || !previewDigest(request.ExpectedPolicyRevision, "policy-v1-") || request.Candidate.Grants == nil || request.Candidate.MandatoryHITL == nil || len(request.Cases) == 0 || len(request.Cases) > maxPreviewCases {
		return ErrPreviewInvalid
	}
	if ValidatePreviewOverlaySet(request.Candidate) != nil {
		return ErrPreviewInvalid
	}
	ids := make(map[string]bool, len(request.Cases))
	for _, c := range request.Cases {
		if !previewText(c.ID, true) || ids[c.ID] || !validPreviewInput(c.Input) || !validPreviewRemote(c.BaselineRemote) || !validPreviewRemote(c.CandidateRemote) {
			return ErrPreviewInvalid
		}
		ids[c.ID] = true
	}
	return nil
}

// ValidatePreviewOverlaySet checks only the bounded candidate shape. It does
// not evaluate a policy, access a provider or authorize publication/execution.
func ValidatePreviewOverlaySet(candidate PreviewOverlaySet) error {
	if candidate.Grants == nil || candidate.MandatoryHITL == nil || !validPreviewGrants(candidate.Grants, true) || !validPreviewHITL(candidate.MandatoryHITL, true) {
		return ErrPreviewInvalid
	}
	return nil
}

func validPreviewInput(input PreviewInput) bool {
	if !previewScope(input.TenantID, true) || !previewScope(input.Principal, true) || !previewScope(input.AgentID, true) || !previewScope(input.Connector, false) || !previewScope(input.Tool, false) {
		return false
	}
	switch input.Stage {
	case StageConnectorSession:
		return input.Connector != "" && input.Tool == "" && len(input.Args) == 0
	case StageRunCreate:
		return input.Connector == "" && input.Tool == "" && len(input.Args) == 0
	case StageToolCall:
		if input.Connector == "" || input.Tool == "" || len(input.Args) == 0 || len(input.Args) > maxPreviewArgs || !previewJSONDepth(input.Args) {
			return false
		}
		value, err := jsonvalue.DecodeUnique(input.Args)
		_, object := value.(map[string]any)
		return err == nil && object
	default:
		return false
	}
}

func validPreviewRemote(fixture *PreviewRemoteFixture) bool {
	if fixture == nil {
		return true
	}
	return previewText(fixture.ContractRevision, false) && previewText(fixture.ReasonCode, false) && previewText(fixture.RuleID, false) && (fixture.Effect == EffectAllow || fixture.Effect == EffectDeny || fixture.Effect == EffectPending)
}

func validPreviewGrants(grants []Grant, idsRequired bool) bool {
	if len(grants) > maxPreviewRules {
		return false
	}
	type scope struct{ tenant, agent, connector string }
	ids, scopes := map[string]bool{}, map[scope]bool{}
	for _, grant := range grants {
		key := scope{grant.TenantID, grant.AgentID, grant.Connector}
		if !previewText(grant.ID, idsRequired) || (grant.ID != "" && ids[grant.ID]) || scopes[key] || !previewScope(grant.TenantID, true) || !previewScope(grant.AgentID, true) || !previewScope(grant.Connector, true) {
			return false
		}
		if grant.Tools != nil && (!validPreviewTools(grant.Tools.Allow) || !validPreviewTools(grant.Tools.Deny)) {
			return false
		}
		ids[grant.ID], scopes[key] = true, true
	}
	return true
}

func validPreviewHITL(rules []MandatoryHITLRule, idsRequired bool) bool {
	if len(rules) > maxPreviewRules {
		return false
	}
	type scope struct{ tenant, agent, connector string }
	ids, scopes := map[string]bool{}, map[scope]bool{}
	for _, rule := range rules {
		key := scope{strings.TrimSpace(rule.TenantID), strings.TrimSpace(rule.AgentID), strings.TrimSpace(rule.Connector)}
		if !previewText(rule.ID, idsRequired) || (rule.ID != "" && ids[rule.ID]) || scopes[key] || !previewScope(rule.TenantID, true) || !previewScope(rule.AgentID, false) || !previewScope(rule.Connector, true) || !validPreviewTools(rule.Tools) {
			return false
		}
		ids[rule.ID], scopes[key] = true, true
	}
	return true
}

func validPreviewTools(tools []string) bool {
	if len(tools) > 128 {
		return false
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if !previewScope(tool, true) || seen[tool] {
			return false
		}
		seen[tool] = true
	}
	return true
}

func previewText(value string, required bool) bool {
	return previewScope(value, required) && strings.TrimSpace(value) == value
}

func previewScope(value string, required bool) bool {
	return (!required || value != "") && (value == "" || strings.TrimSpace(value) != "") && len(value) <= 256 && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

func previewDigest(value, prefix string) bool {
	if !strings.HasPrefix(value, prefix) || len(value) != len(prefix)+64 {
		return false
	}
	for _, r := range value[len(prefix):] {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}
