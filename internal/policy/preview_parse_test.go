package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func previewRequestJSON(t *testing.T) string {
	t.Helper()
	_, request := previewRequest(t, New(Config{ForceEnable: true}), PreviewOverlaySet{}, previewToolCase("read", "read", `{}`))
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestParsePreviewRequestRejectsAmbiguousOrUnsupportedJSON(t *testing.T) {
	valid := previewRequestJSON(t)
	bad := map[string]string{
		"empty":                 "",
		"array":                 `[]`,
		"null":                  `null`,
		"version":               strings.Replace(valid, `"schema_version":1`, `"schema_version":2`, 1),
		"duplicate":             strings.Replace(valid, `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1),
		"escaped duplicate":     strings.Replace(valid, `"schema_version":1`, `"schema_version":1,"schema_\u0076ersion":1`, 1),
		"case alias":            strings.Replace(valid, `"candidate":`, `"Candidate":`, 1),
		"Unicode folding alias": strings.Replace(valid, `"cases":`, `"caſes":`, 1),
		"unknown field":         strings.Replace(valid, `"schema_version":1`, `"schema_version":1,"publish":true`, 1),
		"trailing document":     valid + `{}`,
		"invalid surrogate":     strings.Replace(valid, `"args":{}`, `"args":{"secret":"\ud800"}`, 1),
		"argument duplicate":    strings.Replace(valid, `"args":{}`, `"args":{"x":1,"\u0078":2}`, 1),
		"null candidate":        strings.Replace(valid, `"candidate":{"grants":[],"mandatory_hitl":[]}`, `"candidate":null`, 1),
		"missing grants":        strings.Replace(valid, `"grants":[],`, ``, 1),
		"null grants":           strings.Replace(valid, `"grants":[]`, `"grants":null`, 1),
		"missing mandatory":     strings.Replace(valid, `,"mandatory_hitl":[]`, ``, 1),
		"null mandatory":        strings.Replace(valid, `"mandatory_hitl":[]`, `"mandatory_hitl":null`, 1),
		"null cases":            strings.Replace(valid, `"cases":[`, `"cases":null,"ignored":[`, 1),
		"null input":            strings.Replace(valid, `"input":{`, `"input":null,"ignored":{`, 1),
		"array args":            strings.Replace(valid, `"args":{}`, `"args":[]`, 1),
		"null args":             strings.Replace(valid, `"args":{}`, `"args":null`, 1),
		"unknown input":         strings.Replace(valid, `"principal":"operator"`, `"principal":"operator","claims":{}`, 1),
		"missing principal":     strings.Replace(valid, `"principal":"operator",`, ``, 1),
		"blank identity":        strings.Replace(valid, `"tenant_id":"a"`, `"tenant_id":"   "`, 1),
		"control identity":      strings.Replace(valid, `"tenant_id":"a"`, `"tenant_id":"a\nb"`, 1),
		"long identity":         strings.Replace(valid, `"tenant_id":"a"`, `"tenant_id":"`+strings.Repeat("x", 257)+`"`, 1),
		"unknown stage":         strings.Replace(valid, `"stage":"tool.call"`, `"stage":"tools/delete"`, 1),
		"tool fields on run":    strings.Replace(valid, `"stage":"tool.call"`, `"stage":"run.create"`, 1),
		"wrong digest":          strings.Replace(valid, `"expected_source_digest":"preview-source-v1-`, `"expected_source_digest":"different-`, 1),
		"padded case id":        strings.Replace(valid, `"id":"read"`, `"id":" read "`, 1),
		"too deep":              strings.Replace(valid, `"args":{}`, `"args":{"nested":`+strings.Repeat("[", maxPreviewDepth)+`0`+strings.Repeat("]", maxPreviewDepth)+`}`, 1),
		"argument size":         strings.Replace(valid, `"args":{}`, `"args":{"text":"`+strings.Repeat("x", maxPreviewArgs)+`"}`, 1),
		"body size":             strings.Repeat(" ", MaxPreviewBytes) + valid,
		"invalid UTF8":          valid[:10] + string([]byte{0xff}) + valid[10:],
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := ParsePreviewRequest([]byte(raw)); !errors.Is(err, ErrPreviewInvalid) {
				t.Fatalf("ambiguous/unsupported preview accepted: %v", err)
			}
		})
	}
}

func TestParsePreviewRequestPreservesLiteralIdentityNumbersAndBusinessKeys(t *testing.T) {
	raw := previewRequestJSON(t)
	raw = strings.Replace(raw, `"tenant_id":"a"`, `"tenant_id":" a "`, 1)
	raw = strings.Replace(raw, `"args":{}`, `"args":{"Tenant_ID":"literal","amount":9007199254740993,"missing":null,"text":"${NOT_AN_ENV_LOOKUP}"}`, 1)
	request, err := ParsePreviewRequest([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if request.Cases[0].Input.TenantID != " a " || !strings.Contains(string(request.Cases[0].Input.Args), "9007199254740993") || !strings.Contains(string(request.Cases[0].Input.Args), "${NOT_AN_ENV_LOOKUP}") {
		t.Fatalf("fixture identity/value bytes were rewritten: %+v", request.Cases[0].Input)
	}
}

func TestParsePreviewRequestRequiresExplicitLegacyRemoteRevision(t *testing.T) {
	valid := strings.Replace(previewRequestJSON(t), `"id":"read","input":`, `"id":"read","baseline_remote":{"contract_revision":"","effect":"allow"},"input":`, 1)
	if _, err := ParsePreviewRequest([]byte(valid)); err != nil {
		t.Fatalf("explicit legacy empty revision rejected: %v", err)
	}
	for _, raw := range []string{
		strings.Replace(valid, `"contract_revision":"",`, ``, 1),
		strings.Replace(valid, `"contract_revision":""`, `"contract_revision":null`, 1),
		strings.Replace(valid, `"effect":"allow"`, `"effect":"unknown"`, 1),
		strings.Replace(valid, `"contract_revision":""`, `"Contract_Revision":""`, 1),
	} {
		if _, err := ParsePreviewRequest([]byte(raw)); !errors.Is(err, ErrPreviewInvalid) {
			t.Errorf("missing/ambiguous remote contract accepted: %v", err)
		}
	}
}

func TestPreviewRejectsDuplicateRowsFiltersAndBoundViolations(t *testing.T) {
	_, valid := previewRequest(t, New(Config{ForceEnable: true}), PreviewOverlaySet{}, previewToolCase("read", "read", `{}`))
	tests := map[string]func(*PreviewRequest){
		"duplicate cases": func(r *PreviewRequest) { r.Cases = append(r.Cases, r.Cases[0]) },
		"duplicate grant IDs": func(r *PreviewRequest) {
			r.Candidate.Grants = []Grant{previewGrant("same", "read"), {ID: "same", TenantID: "b", AgentID: "worker", Connector: "bank"}}
		},
		"duplicate grant scope": func(r *PreviewRequest) {
			r.Candidate.Grants = []Grant{previewGrant("one", "read"), previewGrant("two", "write")}
		},
		"missing grant ID":      func(r *PreviewRequest) { r.Candidate.Grants = []Grant{previewGrant("", "read")} },
		"duplicate tool filter": func(r *PreviewRequest) { r.Candidate.Grants = []Grant{previewGrant("one", "read", "read")} },
		"duplicate HITL IDs": func(r *PreviewRequest) {
			r.Candidate.MandatoryHITL = []MandatoryHITLRule{{ID: "same", TenantID: "a", Connector: "bank"}, {ID: "same", TenantID: "b", Connector: "bank"}}
		},
		"duplicate trimmed HITL scope": func(r *PreviewRequest) {
			r.Candidate.MandatoryHITL = []MandatoryHITLRule{{ID: "one", TenantID: "a", Connector: "bank"}, {ID: "two", TenantID: " a ", Connector: "bank"}}
		},
		"too many cases":     func(r *PreviewRequest) { r.Cases = make([]PreviewCase, maxPreviewCases+1) },
		"too many grants":    func(r *PreviewRequest) { r.Candidate.Grants = make([]Grant, maxPreviewRules+1) },
		"too many HITL rows": func(r *PreviewRequest) { r.Candidate.MandatoryHITL = make([]MandatoryHITLRule, maxPreviewRules+1) },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(valid)
			var request PreviewRequest
			if err := json.Unmarshal(raw, &request); err != nil {
				t.Fatal(err)
			}
			mutate(&request)
			raw, _ = json.Marshal(&request)
			if _, err := ParsePreviewRequest(raw); !errors.Is(err, ErrPreviewInvalid) {
				t.Fatalf("invalid candidate/cases accepted: %v", err)
			}
		})
	}
	grants := make([]Grant, maxPreviewRules+1)
	for i := range grants {
		grants[i] = Grant{ID: fmt.Sprint(i), TenantID: fmt.Sprint(i), AgentID: "worker", Connector: "bank"}
	}
	engine := New(Config{Grants: grants})
	revision := engine.Revision()
	if _, err := engine.CapturePreviewSource(); !errors.Is(err, ErrPreviewUnavailable) || engine.Revision() != revision {
		t.Fatalf("oversized source was truncated or changed: %v", err)
	}
}
