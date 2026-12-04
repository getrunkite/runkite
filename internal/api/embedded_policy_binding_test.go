package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

type embeddedPolicyFixture struct {
	db      *sqlite.SQLiteStore
	raw     *sql.DB
	server  *Server
	engine  *policy.Engine
	handler http.Handler
}

func newEmbeddedPolicyFixture(t *testing.T, auditor policy.Auditor) *embeddedPolicyFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "embedded-policy.db")
	db, err := sqlite.New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	engine := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow, Auditor: auditor,
		MandatoryHITL: []policy.MandatoryHITLRule{{ID: "initial-review", TenantID: "default", AgentID: "agent", Connector: "files", Tools: []string{"write"}}}})
	server := NewServer(db, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetPolicyEngine(engine)
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"fixture-governance": {Name: "requester", TenantID: "default", Permissions: []string{auth.GovernanceDecidePermission}},
		"fixture-admin":      {Name: "administrator", Permissions: []string{"admin"}},
		"fixture-reviewer":   {Name: "reviewer", TenantID: "default", Permissions: []string{auth.GovernanceReadPermission, auth.GovernanceApprovePermission}},
		"fixture-other":      {Name: "other", TenantID: "other", Permissions: []string{auth.GovernanceDecidePermission}},
	})
	server.SetStrictPermissions(true)
	handler := auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{StrictPermissions: true}, server.Handler())
	return &embeddedPolicyFixture{db: db, raw: raw, server: server, engine: engine, handler: handler}
}

func (f *embeddedPolicyFixture) request(t *testing.T, method, path, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}

func (f *embeddedPolicyFixture) hold(t *testing.T) string {
	t.Helper()
	w := f.request(t, http.MethodPost, "/governance/decide", "fixture-governance", `{"agent_id":"agent","connector":"files","tool":"write","run_id":"app-operation","args":{"record":9007199254740993}}`)
	var body governanceDecideResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || body.Effect != policy.EffectPending || body.ActionID == "" {
		t.Fatalf("hold: %d %s", w.Code, w.Body.String())
	}
	return body.ActionID
}

func (f *embeddedPolicyFixture) changed() {
	f.engine.ReplaceMandatoryHITL([]policy.MandatoryHITLRule{{ID: "replacement-review", TenantID: "default", AgentID: "agent", Connector: "files", Tools: []string{"write"}}})
}

func (f *embeddedPolicyFixture) row(t *testing.T, id string) *models.PendingAction {
	t.Helper()
	row, err := f.db.GetPendingAction(tenant.SystemContext(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func (f *embeddedPolicyFixture) assertPoll(t *testing.T, id, status, reason string) {
	t.Helper()
	w := f.request(t, http.MethodGet, "/governance/actions/"+id, "fixture-governance", "")
	var body governanceActionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || body.Status != status || body.ReasonCode != reason {
		t.Fatalf("poll: %d %s", w.Code, w.Body.String())
	}
}

func TestEmbeddedPolicyBindingCapturesDecisionRevisionAndSeparatesNewReview(t *testing.T) {
	f := newEmbeddedPolicyFixture(t, nil)
	id := f.hold(t)
	before := f.row(t, id)
	if before.PolicyRevision != f.engine.Revision() || before.TargetRevision != "" || before.ToolRevision != "" || before.RunIncarnationID != "" {
		t.Fatalf("wrong embedded bindings: %+v", before)
	}
	if again := f.hold(t); again != id {
		t.Fatal("same policy failed to reuse exact pending input", id, again)
	}
	f.changed()
	next := f.hold(t)
	if next == id {
		t.Fatal("different policy reused an earlier approval plan")
	}
	if row := f.row(t, next); row.PolicyRevision != f.engine.Revision() {
		t.Fatal("new review did not capture current decision revision")
	}
	if row := f.row(t, id); row.PolicyRevision != before.PolicyRevision || row.Status != models.PendingStatusPending {
		t.Fatal("old review history changed")
	}
}

func TestEmbeddedPolicyBindingRejectsStalePendingAndApprovedPolling(t *testing.T) {
	for _, approved := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending", true: "approved"}[approved], func(t *testing.T) {
			f := newEmbeddedPolicyFixture(t, nil)
			id := f.hold(t)
			if approved {
				w := f.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
				if w.Code != http.StatusOK {
					t.Fatalf("approve current: %d %s", w.Code, w.Body.String())
				}
			}
			before := f.row(t, id)
			f.changed()
			f.assertPoll(t, id, "rejected", "policy_revision_changed")
			after := f.row(t, id)
			if before.Status != after.Status || before.PolicyRevision != after.PolicyRevision || before.ApprovalCount != after.ApprovalCount {
				t.Fatal("poll rewrote retained approval history")
			}
			w := f.request(t, http.MethodGet, "/governance/actions/"+id, "fixture-other", "")
			if w.Code != http.StatusNotFound {
				t.Fatal("stale status escaped tenant boundary", w.Code)
			}
		})
	}
}

func TestEmbeddedPolicyBindingAdminAndReviewRejectStaleBeforeVoting(t *testing.T) {
	for _, surface := range []struct{ path, key string }{{"/admin-api/pending-actions/", "fixture-admin"}, {"/review-api/pending-actions/", "fixture-reviewer"}} {
		t.Run(surface.key, func(t *testing.T) {
			f := newEmbeddedPolicyFixture(t, nil)
			id := f.hold(t)
			f.changed()
			w := f.request(t, http.MethodPost, surface.path+id+"/approve", surface.key, "")
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "policy changed") {
				t.Fatalf("stale approve: %d %s", w.Code, w.Body.String())
			}
			row := f.row(t, id)
			if row.ApprovalCount != 0 || row.Status != models.PendingStatusPending {
				t.Fatal("stale request inserted a vote")
			}
		})
	}
}

func TestEmbeddedPolicyBindingLegacyRowsRejectWithoutRewritingHistory(t *testing.T) {
	for _, revision := range []string{"", "policy-v2-" + strings.Repeat("a", 64)} {
		for _, approved := range []bool{false, true} {
			name := "unbound"
			if revision != "" {
				name = "unsupported"
			}
			if approved {
				name += "-approved"
			}
			t.Run(name, func(t *testing.T) {
				f := newEmbeddedPolicyFixture(t, nil)
				id := f.hold(t)
				if approved {
					w := f.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
					if w.Code != http.StatusOK {
						t.Fatal(w.Code, w.Body.String())
					}
				}
				row := f.row(t, id)
				row.PolicyRevision = revision
				if _, err := f.raw.ExecContext(t.Context(), `UPDATE pending_actions SET policy_revision=?,pending_key=? WHERE id=?`, revision, models.PendingActionKey(row), id); err != nil {
					t.Fatal(err)
				}
				f.assertPoll(t, id, "rejected", "approval_binding_legacy")
				if !approved {
					w := f.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
					if w.Code != http.StatusConflict {
						t.Fatal("legacy vote accepted", w.Code, w.Body.String())
					}
				}
				after := f.row(t, id)
				if after.Status != row.Status || after.PolicyRevision != revision || after.ApprovalCount != row.ApprovalCount {
					t.Fatal("legacy history changed")
				}
			})
		}
	}
}

func TestEmbeddedPolicyBindingDisabledPolicyCannotReportApproved(t *testing.T) {
	f := newEmbeddedPolicyFixture(t, nil)
	id := f.hold(t)
	w := f.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
	if w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body.String())
	}
	f.server.SetPolicyEngine(nil)
	f.assertPoll(t, id, "rejected", "policy_unavailable")
	if row := f.row(t, id); row.Status != models.PendingStatusApproved {
		t.Fatal("disabled engine rewrote retained status")
	}
}

type embeddedPolicyAuditFunc func(context.Context, policy.PolicyInput, policy.PolicyDecision) error

func (f embeddedPolicyAuditFunc) WritePolicyDecision(ctx context.Context, in policy.PolicyInput, dec policy.PolicyDecision) error {
	return f(ctx, in, dec)
}

func TestEmbeddedPolicyBindingRechecksAfterDelayedApprovalDecision(t *testing.T) {
	var fixture *embeddedPolicyFixture
	armed := false
	auditor := embeddedPolicyAuditFunc(func(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
		if armed {
			armed = false
			fixture.changed()
		}
		return nil
	})
	fixture = newEmbeddedPolicyFixture(t, auditor)
	id := fixture.hold(t)
	armed = true
	w := fixture.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
	if w.Code != http.StatusConflict {
		t.Fatalf("policy change during approval accepted: %d %s", w.Code, w.Body.String())
	}
	row := fixture.row(t, id)
	if row.ApprovalCount != 0 || row.Status != models.PendingStatusPending {
		t.Fatal("delayed approval inserted a vote")
	}
}

func TestEmbeddedPolicyBindingNeverRetagsAnOlderDecision(t *testing.T) {
	f := newEmbeddedPolicyFixture(t, nil)
	old := f.engine.Revision()
	f.changed()
	_, digest, args := policy.BindArgs(json.RawMessage(`{"record":9007199254740993}`))
	input := policy.PolicyInput{TenantID: "default", Principal: "requester", AgentID: "agent", RunID: "app-operation", Connector: "files", Tool: "write", Args: args, ArgsMeta: args, ArgsDigest: digest, PolicyRevision: f.engine.Revision()}
	expiry := time.Now().UTC().Add(time.Hour)
	_, err := f.server.persistPendingAction(t.Context(), input, "files", "write", policy.PolicyDecision{Effect: policy.EffectPending, PolicyRevision: old}, &expiry)
	if _, ok := err.(*state.ErrConflict); !ok {
		t.Fatalf("stale captured decision was not rejected: %v", err)
	}
	rows, err := f.db.SearchPendingActions(tenant.SystemContext(t.Context()), &models.PendingActionSearchRequest{RunID: "app-operation"})
	if err != nil || len(rows) != 0 {
		t.Fatal("stale decision created a review", rows, err)
	}
}
