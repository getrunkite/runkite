package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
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
	"github.com/google/uuid"
)

type historyReadTrap struct {
	state.Store
	page    *models.PolicyPublicationPage
	detail  *models.PolicyPublication
	err     error
	calls   int
	request state.PolicyPublicationListRequest
}

var _ state.PolicyLedgerStore = (*historyReadTrap)(nil)

func (f *historyReadTrap) LoadPolicyPublicationHead(context.Context) (*models.PolicyPublicationHead, error) {
	panic("unexpected separate head read")
}
func (f *historyReadTrap) LoadPolicyPublicationState(context.Context) (*models.PolicyPublicationState, error) {
	panic("unexpected separate state read")
}
func (f *historyReadTrap) CommitPolicyOverlaySet(context.Context, state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	panic("history read attempted commit")
}
func (f *historyReadTrap) FindPolicyCommitReceipt(context.Context, state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	panic("history read attempted operation reconciliation")
}
func (f *historyReadTrap) ReconcilePolicyOverlaySet(context.Context, state.PolicyReconcileRequest) (*models.PolicyCommitReceipt, error) {
	panic("history read attempted reconcile")
}
func (f *historyReadTrap) GetPolicyPublication(ctx context.Context, _ string) (*models.PolicyPublication, error) {
	if !tenant.IsSystem(ctx) {
		panic("history was not system scoped")
	}
	f.calls++
	return f.detail, f.err
}
func (f *historyReadTrap) ListPolicyPublications(ctx context.Context, r state.PolicyPublicationListRequest) (*models.PolicyPublicationPage, error) {
	if !tenant.IsSystem(ctx) {
		panic("history was not system scoped")
	}
	f.calls++
	f.request = r
	return f.page, f.err
}

func historyTestHead() models.PolicyPublicationHead {
	return models.PolicyPublicationHead{LineageID: uuid.NewString(), Generation: 9007199254740993, PublicationID: uuid.NewString(), ContentDigest: "policy-content-v1-" + strings.Repeat("a", 64), RowsFingerprint: "g:0|m:0", CommittedAt: time.Now().UTC().Truncate(time.Microsecond)}
}
func historyTestSummary(h models.PolicyPublicationHead) models.PolicyPublicationSummary {
	return models.PolicyPublicationSummary{Head: h, Kind: "bootstrap", Actor: models.PolicyPublicationActor{Source: "internal_unknown"}}
}
func historyHandler(store state.Store, strict bool) http.Handler {
	server := NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetStrictPermissions(strict)
	server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"history-long":   {Name: strings.Repeat("a", 256), Permissions: []string{"admin"}},
		"history-admin":  {Name: "observed-operator", Permissions: []string{"admin"}},
		"history-read":   {Name: "reader", Permissions: []string{"read"}},
		"history-write":  {Name: "writer", Permissions: []string{"write"}},
		"history-review": {Name: "reviewer", TenantID: "default", Permissions: []string{auth.GovernanceReadPermission, auth.GovernanceApprovePermission}},
	})
	return auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{StrictPermissions: strict}, server.Handler())
}
func historyRequest(handler http.Handler, method, path, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestPolicyHistoryOnlyAdminReadsAndNoHistoryMutation(t *testing.T) {
	trap := &historyReadTrap{page: &models.PolicyPublicationPage{}}
	handler := historyHandler(trap, true)
	for _, key := range []string{"", "history-read", "history-write", "history-review"} {
		w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history", key, "")
		if w.Code != 401 && w.Code != 403 {
			t.Fatal(key, w.Code, w.Body.String())
		}
	}
	if trap.calls != 0 {
		t.Fatal("denied request read global policy history")
	}
	w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	var result policyHistoryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || result.State != "uninitialized" || result.Head != nil || result.AuthorizesExecution || result.RuntimeAuthorityBound || result.Page.Entries == nil || len(result.Page.Entries) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	reads := trap.calls
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		w := historyRequest(handler, method, "/admin-api/policy-history", "history-admin", `{}`)
		if w.Code != 405 {
			t.Fatal("history mutation route exposed", method, w.Code)
		}
	}
	for _, path := range []string{"/review-api/policy-history", "/policy-history"} {
		w := historyRequest(handler, http.MethodGet, path, "history-review", "")
		if w.Code != 404 && w.Code != 403 {
			t.Fatal(path, w.Code)
		}
	}
	if trap.calls != reads {
		t.Fatal("another surface read history")
	}
}

func TestPolicyHistoryGenerationAndAnchoredCursorStayExact(t *testing.T) {
	head := historyTestHead()
	before := head.Generation - 1
	trap := &historyReadTrap{page: &models.PolicyPublicationPage{State: models.PolicyPublicationState{Head: &head}, LineageID: head.LineageID, UpperGeneration: head.Generation, Items: []models.PolicyPublicationSummary{historyTestSummary(head)}, HasMore: true, NextBeforeGeneration: &before}}
	handler := historyHandler(trap, true)
	w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history?limit=1", "history-admin", "")
	var result policyHistoryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || result.Head == nil || result.Head.Generation != "9007199254740993" || result.Page.UpperGeneration == nil || *result.Page.UpperGeneration != "9007199254740993" || result.Page.NextCursor == nil {
		t.Fatal(w.Code, w.Body.String())
	}
	next := historyRequest(handler, http.MethodGet, "/admin-api/policy-history?cursor="+*result.Page.NextCursor, "history-admin", "")
	if next.Code != 200 || trap.request.UpperGeneration == nil || *trap.request.UpperGeneration != head.Generation || trap.request.BeforeGeneration == nil || *trap.request.BeforeGeneration != before || trap.request.LineageID != head.LineageID {
		t.Fatal("cursor lost exact generation", next.Code, trap.request)
	}
}

func TestPolicyHistoryRejectsUnsupportedQueriesBeforeStorage(t *testing.T) {
	trap := &historyReadTrap{page: &models.PolicyPublicationPage{}}
	handler := historyHandler(trap, true)
	for _, query := range []string{"cursor=%zz", "cursor=bad;limit=1", "limit=0", "limit=101", "limit=-1", "limit=wrong", "limit=1&limit=2", "tenant_id=other", "cursor=wrong", "cursor=" + strings.Repeat("a", 2049)} {
		w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history?"+query, "history-admin", "")
		if w.Code != 400 {
			t.Fatal(query, w.Code, w.Body.String())
		}
	}
	for _, query := range []string{"unexpected=%zz", "a=1;b=2", "cursor="} {
		w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history/"+uuid.NewString()+"?"+query, "history-admin", "")
		if w.Code != 400 {
			t.Fatal(query, w.Code, w.Body.String())
		}
	}
	if trap.calls != 0 {
		t.Fatal("invalid query reached global SQL")
	}
}

func TestPolicyHistoryCursorValidation(t *testing.T) {
	id := uuid.NewString()
	valid := encodePolicyHistoryCursor(id, 9223372036854775807, 9007199254740993)
	got, err := decodePolicyHistoryCursor(valid)
	if err != nil || got.Upper != "9223372036854775807" || got.Before != "9007199254740993" {
		t.Fatal(got, err)
	}
	for _, raw := range []string{
		`{"v":1,"v":1,"lineage_id":"` + id + `","upper":"2","before":"1"}`,
		`{"v":1,"lineage_id":"` + id + `","upper":"01","before":"0"}`,
		`{"v":1,"lineage_id":"` + id + `","upper":"9223372036854775808","before":"0"}`,
		`{"v":1,"lineage_id":"` + id + `","upper":"1","before":"2"}`,
		`{"v":2,"lineage_id":"` + id + `","upper":"2","before":"1"}`,
		`{"v":1,"Lineage_id":"` + id + `","upper":"2","before":"1"}`,
	} {
		if _, err := decodePolicyHistoryCursor("policy-history-v1-" + base64.RawURLEncoding.EncodeToString([]byte(raw))); err == nil {
			t.Fatal("invalid cursor accepted", raw)
		}
	}
}

func TestPolicyHistoryDetailIsExplicitBoundedHistoricalContent(t *testing.T) {
	head := historyTestHead()
	summary := historyTestSummary(head)
	content := models.PolicyOverlayContent{Grants: []models.PolicyGrantContent{{ID: "", TenantID: "legacy tenant", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []models.PolicyHITLContent{}}
	trap := &historyReadTrap{detail: &models.PolicyPublication{PolicyPublicationSummary: summary, After: &models.PolicyOverlayArchive{Content: &content}}}
	handler := historyHandler(trap, true)
	w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history/"+head.PublicationID, "history-admin", "")
	var result policyHistoryDetailResponse
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || result.Before != nil || result.After == nil || len(result.After.Grants) != 1 || result.After.Grants[0].ID != "" || result.AuthorizesExecution || result.RuntimeAuthorityBound {
		t.Fatal(w.Code, w.Body.String())
	}
	trap.detail.SnapshotMetadataOnly = true
	trap.detail.SnapshotReason = "size_limit"
	w = historyRequest(handler, http.MethodGet, "/admin-api/policy-history/"+head.PublicationID, "history-admin", "")
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Before != nil || result.After != nil || result.Entry.SnapshotState != "metadata_only" {
		t.Fatal("oversize content leaked", w.Body.String())
	}
}

func TestPolicyHistoryErrorsAreSafeAndNeverMeanEmptyHistory(t *testing.T) {
	trap := &historyReadTrap{err: errors.New("private-database-host synthetic-secret-detail")}
	handler := historyHandler(trap, true)
	w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if w.Code != 503 || strings.Contains(w.Body.String(), "private-database-host") || strings.Contains(w.Body.String(), "secret-detail") {
		t.Fatal(w.Code, w.Body.String())
	}
	trap.err = &state.ErrConflict{Resource: "policy_history", Reason: "lineage changed"}
	if w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", ""); w.Code != 409 {
		t.Fatal(w.Code)
	}
	trap.err = &state.ErrNotFound{Resource: "policy_history"}
	if w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history/"+uuid.NewString(), "history-admin", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
}

func TestPolicyHistoryActualAdminCRUDCapturesObservedActorAndReadsDoNotBootstrap(t *testing.T) {
	db, err := sqlite.New("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	handler := historyHandler(db, true)
	ctx := tenant.SystemContext(t.Context())
	head, err := db.LoadPolicyPublicationHead(ctx)
	if err != nil || head != nil {
		t.Fatal("migration invented a publication", head, err)
	}
	w := historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"uninitialized"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	head, err = db.LoadPolicyPublicationHead(ctx)
	if err != nil || head != nil {
		t.Fatal("GET initialized history", head, err)
	}
	// Direct legacy mutation has no API actor and must remain unattributed.
	if err := db.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "history-first", TenantID: "default", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	w = historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	var page policyHistoryResponse
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || page.Head == nil || len(page.Page.Entries) != 2 || page.Page.Entries[0].Actor.Provenance != "unknown" {
		t.Fatal(w.Code, w.Body.String())
	}
	if generation, err := strconv.ParseInt(page.Head.Generation, 10, 64); err != nil || generation != 1 {
		t.Fatal("wrong storage generation", page.Head.Generation)
	}

	// A submitted actor object is ignored in favor of the authenticated principal.
	w = historyRequest(handler, http.MethodPost, "/admin-api/policy-grants", "history-admin", `{"id":"history-second","tenant_id":"default","agent_id":"agent","connector":"files-two","actor":{"identity":"forged","verified":true}}`)
	if w.Code != http.StatusCreated {
		t.Fatal(w.Code, w.Body.String())
	}
	w = historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(page.Page.Entries) != 3 || page.Page.Entries[0].Kind != "grant_upsert" {
		t.Fatal(w.Code, w.Body.String())
	}
	actor := page.Page.Entries[0].Actor
	if actor.Provenance != "authenticated" || actor.Identity == nil || *actor.Identity != "observed-operator" || actor.AuthMode == nil || *actor.AuthMode != "verified_principal" {
		t.Fatal("forged or missing observed actor", actor)
	}
	if page.Page.Entries[1].Actor.Provenance != "unknown" || page.Page.Entries[2].Actor.Provenance != "unknown" {
		t.Fatal("invented legacy authors")
	}

	w = historyRequest(handler, http.MethodPost, "/admin-api/policy-grants", "history-long", `{"id":"history-third","tenant_id":"default","agent_id":"agent","connector":"files-three"}`)
	if w.Code != http.StatusCreated {
		t.Fatal("valid long authenticated identity regressed", w.Code, w.Body.String())
	}
	w = historyRequest(handler, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(page.Page.Entries) != 4 || page.Page.Entries[0].Actor.Identity == nil || *page.Page.Entries[0].Actor.Identity != strings.Repeat("a", 256) {
		t.Fatal("actor was lost or truncated", w.Code, w.Body.String())
	}
}

func TestPolicyHistoryCookiePurposeBoundary(t *testing.T) {
	trap := &historyReadTrap{page: &models.PolicyPublicationPage{}}
	server := NewServer(trap, nil, nil, nil)
	server.SetStrictPermissions(true)
	sessions := auth.NewAdminSessionStore(0)
	session, err := sessions.Create(&auth.AuthResult{Identity: "admin", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := auth.MiddlewareWithOpts(nil, nil, nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: sessions}, server.Handler())
	r := httptest.NewRequest(http.MethodGet, "/admin-api/policy-history", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieAdminSession, Value: session.ID})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 200 || trap.calls != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	// A valid Admin cookie is purpose-bound and cannot add a Review API surface.
	r = httptest.NewRequest(http.MethodGet, "/review-api/policy-history", nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieAdminSession, Value: session.ID})
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code == 200 || trap.calls != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestPolicyHistoryUnsupportedAndOversizeReadsFailExplicitly(t *testing.T) {
	unsupported := historyHandler(&previewNoIOStore{}, true)
	w := historyRequest(unsupported, http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if w.Code != 501 {
		t.Fatal(w.Code, w.Body.String())
	}
	head := historyTestHead()
	summary := historyTestSummary(head)
	summary.Reason = strings.Repeat("x", 2<<20)
	trap := &historyReadTrap{page: &models.PolicyPublicationPage{State: models.PolicyPublicationState{Head: &head}, LineageID: head.LineageID, UpperGeneration: head.Generation, Items: []models.PolicyPublicationSummary{summary}}}
	w = historyRequest(historyHandler(trap, true), http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	if w.Code != 503 || w.Body.Len() > 1024 {
		t.Fatal(w.Code, w.Body.Len())
	}
}
