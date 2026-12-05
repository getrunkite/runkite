package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

const policyPublicationPath = "/admin-api/policy-publication"

type publicationAPITestStore struct {
	*sqlite.SQLiteStore
	commits           atomic.Int32
	loads             atomic.Int32
	gets              atomic.Int32
	failLoads         atomic.Bool
	failAfterCommit   atomic.Bool
	unknownCommitOnce atomic.Bool
	beforeCommit      func()
	beforeLoad        func()
	receiptOverride   func(*models.PolicyCommitReceipt) *models.PolicyCommitReceipt
	getOverride       func(*models.PolicyPublication) (*models.PolicyPublication, error)
}

func (s *publicationAPITestStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	s.loads.Add(1)
	if s.beforeLoad != nil {
		s.beforeLoad()
	}
	if s.failLoads.Load() {
		return nil, errors.New("synthetic-private-database-endpoint")
	}
	return s.SQLiteStore.LoadPolicyOverlaySnapshot(ctx)
}
func (s *publicationAPITestStore) CommitPolicyOverlaySet(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	s.commits.Add(1)
	if s.beforeCommit != nil {
		s.beforeCommit()
	}
	receipt, err := s.SQLiteStore.CommitPolicyOverlaySet(ctx, request)
	if err != nil {
		return nil, err
	}
	if s.failAfterCommit.Load() {
		s.failLoads.Store(true)
	}
	if s.receiptOverride != nil {
		receipt = s.receiptOverride(receipt)
	}
	if s.unknownCommitOnce.CompareAndSwap(true, false) {
		return nil, state.ErrPolicyCommitUnknown
	}
	return receipt, nil
}
func (s *publicationAPITestStore) GetPolicyPublication(ctx context.Context, id string) (*models.PolicyPublication, error) {
	s.gets.Add(1)
	publication, err := s.SQLiteStore.GetPolicyPublication(ctx, id)
	if err == nil && s.getOverride != nil {
		return s.getOverride(publication)
	}
	return publication, err
}

type publicationAPIFixture struct {
	server  *Server
	store   *publicationAPITestStore
	db      *sqlite.SQLiteStore
	handler http.Handler
	ctx     context.Context
}

func publicationAPIProvider() auth.Provider {
	return auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"publication-admin":      {Name: "publication-operator", Permissions: []string{"admin"}},
		"publication-other":      {Name: "another-operator", Permissions: []string{"admin"}},
		"publication-read":       {Name: "reader", Permissions: []string{"read"}},
		"publication-write":      {Name: "writer", Permissions: []string{"write"}},
		"publication-review":     {Name: "reviewer", TenantID: "tenant-a", Permissions: []string{auth.GovernanceReadPermission, auth.GovernanceApprovePermission}},
		"publication-empty":      {Name: "legacy-operator"},
		"publication-unverified": {Permissions: []string{"admin"}},
	})
}
func newPublicationAPIFixture(t *testing.T) *publicationAPIFixture {
	t.Helper()
	db, err := sqlite.New(filepath.Join(t.TempDir(), "publication.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := tenant.SystemContext(t.Context())
	if err := db.Init(ctx); err != nil {
		t.Fatal(err)
	}
	store := &publicationAPITestStore{SQLiteStore: db}
	server := NewServer(store, nil, nil, nil)
	server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
	handler := previewAPIHandler(server, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	return &publicationAPIFixture{server: server, store: store, db: db, handler: handler, ctx: ctx}
}
func publicationAPIRequest(h http.Handler, method, path, key string, body []byte) *httptest.ResponseRecorder {
	return previewAPIRequest(h, method, path, key, body)
}
func publicationAPISource(t *testing.T, f *publicationAPIFixture, path string) policyPublicationSourceResponse {
	t.Helper()
	if path == "" {
		path = policyPublicationPath
	}
	rec := publicationAPIRequest(f.handler, http.MethodGet, path, "publication-admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("publication source: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("publication source was cacheable")
	}
	var source policyPublicationSourceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.SchemaVersion != 1 || source.Source != policyPublicationSource || source.InstanceID == "" || source.SampledAt.IsZero() || source.AuthorizesExecution || source.PreviewSource == nil {
		t.Fatalf("invalid publication source envelope: %+v", source)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["authorizes_execution"]) != "false" || raw["restore_from_publication_id"] == nil {
		t.Fatal("publication source omitted an explicit safety or restore field")
	}
	return source
}
func publicationAPIBody(t *testing.T, source policyPublicationSourceResponse, candidate policy.PreviewOverlaySet) []byte {
	t.Helper()
	preview := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.PreviewSource.SourceDigest, ExpectedPolicyRevision: source.PreviewSource.PolicyRevision, Candidate: candidate,
		Cases: []policy.PreviewCase{{ID: "declared-operation", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture-principal", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{"sequence":9007199254740993}`)}}}}
	request := policyPublicationRequest{SchemaVersion: 1, OperationID: uuid.NewString(), Reason: "publish the reviewed policy pair", Expected: source.Expected, Preview: previewAPIMarshal(t, preview), RestoreFromPublicationID: source.RestoreFromPublicationID}
	return previewAPIMarshal(t, request)
}
func publicationAPICandidate(id, tool string) policy.PreviewOverlaySet {
	grant := policy.Grant{ID: id, TenantID: "tenant-a", AgentID: "agent", Connector: "files"}
	if tool != "" {
		grant.Tools = &policy.ToolFilter{Allow: []string{tool}}
	}
	return policy.PreviewOverlaySet{Grants: []policy.Grant{grant}, MandatoryHITL: []policy.MandatoryHITLRule{}}
}
func publicationAPIResult(t *testing.T, rec *httptest.ResponseRecorder) policyPublicationResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("publication result: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("publication receipt was cacheable")
	}
	var result policyPublicationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || result.Source != policyPublicationSource || result.InstanceID == "" || result.SampledAt.IsZero() || result.AuthorizesExecution || !models.ValidPolicyPublicationID(result.Receipt.OperationID) || !models.ValidPolicyPublicationID(result.Receipt.Head.PublicationID) {
		t.Fatalf("invalid receipt provenance: %+v", result)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["authorizes_execution"]) != "false" || raw["local_application"] == nil {
		t.Fatal("receipt omitted explicit authority/application fields")
	}
	return result
}
func publicationAPIErrorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var failure policyPublicationError
	if err := json.Unmarshal(rec.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rec.Body.String(), "synthetic-private") {
		t.Fatal("publication error leaked raw provider detail")
	}
	return failure.Code
}
func publicationAPISnapshot(t *testing.T, f *publicationAPIFixture) *models.PolicyOverlaySnapshot {
	t.Helper()
	snapshot, err := f.db.LoadPolicyOverlaySnapshot(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestPolicyPublicationSourceIsReadOnlyAndHeadless(t *testing.T) {
	f := newPublicationAPIFixture(t)
	f.server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, Grants: []policy.Grant{{ID: "private-configured-baseline", TenantID: "hidden-tenant", AgentID: "hidden-agent", Connector: "hidden-files"}}}))
	revision := f.server.activePolicyEngine().Revision()
	source := publicationAPISource(t, f, "")
	if source.Expected.Head != nil || source.Expected.RowsFingerprint != "g:0|m:0" || source.RestoreFromPublicationID != nil || len(source.Candidate.Grants) != 0 || len(source.Candidate.MandatoryHITL) != 0 || source.PreviewSource.OverlayAuthority == nil || source.PreviewSource.OverlayAuthority.Mode != "content_only" {
		t.Fatal("headless source invented authority or policy content", source)
	}
	raw := previewAPIMarshal(t, source)
	if strings.Contains(string(raw), "private-configured-baseline") || strings.Contains(string(raw), "hidden-tenant") {
		t.Fatal("publication source exposed private configured layers")
	}
	if head, err := f.db.LoadPolicyPublicationHead(f.ctx); err != nil || head != nil {
		t.Fatal("GET bootstrapped history", head, err)
	}
	page, err := f.db.ListPolicyPublications(f.ctx, state.PolicyPublicationListRequest{})
	if err != nil || len(page.Items) != 0 || f.store.commits.Load() != 0 || f.server.activePolicyEngine().Revision() != revision {
		t.Fatal("GET mutated policy/history", page, err)
	}
	if posture := f.server.securityPostureAt(time.Now(), nil); posture.Overlays.LastAppliedAt != nil {
		t.Fatal("GET applied a SQL snapshot", posture.Overlays)
	}
}

func TestPolicyPublicationFirstCommitAndExactReplayAfterNewerSource(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("first", "read"))
	first := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if first.Receipt.Replayed || first.Receipt.Head.Generation != "1" || first.LocalApplication.State != "receipt_applied" || first.LocalApplication.OverlayAuthority == nil || first.LocalApplication.OverlayAuthority.Head == nil || first.LocalApplication.OverlayAuthority.Head.PublicationID != first.Receipt.Head.PublicationID {
		t.Fatal("first publication did not separate durable/apply identity", first)
	}
	committed, err := f.db.GetPolicyPublication(f.ctx, first.Receipt.Head.PublicationID)
	if err != nil || committed.PublicationBinding == nil || committed.Actor.Identity != "publication-operator" || !committed.Actor.Verified || committed.PublicationBinding.SourceDigest != source.PreviewSource.SourceDigest {
		t.Fatal("commit lost trusted actor or reviewed source", committed, err)
	}
	if err := f.db.UpsertPolicyGrant(f.ctx, &models.PolicyGrant{ID: "later", TenantID: "later-tenant", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	latest := publicationAPISnapshot(t, f)
	replacement := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow})
	if _, _, err := replacement.ApplyPolicyOverlaySnapshot(latest); err != nil {
		t.Fatal(err)
	}
	f.server.SetPolicyEngine(replacement)
	before := publicationAPISnapshot(t, f)
	commits := f.store.commits.Load()
	replayed := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if !replayed.Receipt.Replayed || replayed.Receipt.Head != first.Receipt.Head || replayed.LocalApplication.State == "receipt_applied" || f.store.commits.Load() != commits || !reflect.DeepEqual(before, publicationAPISnapshot(t, f)) {
		t.Fatal("old-source replay wrote or misreported the original receipt", replayed)
	}
	for _, key := range []string{"publication-other", "publication-admin"} {
		request := body
		if key == "publication-admin" {
			request = bytes.Replace(body, []byte("publish the reviewed policy pair"), []byte("different reviewed intent"), 1)
		}
		rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, key, request)
		if rec.Code != http.StatusConflict {
			t.Fatalf("changed actor/input reused operation: %s %d %s", key, rec.Code, rec.Body.String())
		}
	}
	if !reflect.DeepEqual(before, publicationAPISnapshot(t, f)) {
		t.Fatal("rejected replay changed current SQL policy")
	}
}

func TestPolicyPublicationStaleSourceAndConcurrentReplicaCAS(t *testing.T) {
	t.Run("stale durable source", func(t *testing.T) {
		f := newPublicationAPIFixture(t)
		source := publicationAPISource(t, f, "")
		body := publicationAPIBody(t, source, publicationAPICandidate("stale", "read"))
		if err := f.db.UpsertPolicyGrant(f.ctx, &models.PolicyGrant{ID: "intervening", TenantID: "tenant-b", AgentID: "agent", Connector: "files"}); err != nil {
			t.Fatal(err)
		}
		before := publicationAPISnapshot(t, f)
		rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body)
		if rec.Code != http.StatusConflict || !reflect.DeepEqual(before, publicationAPISnapshot(t, f)) {
			t.Fatal("stale local/SQL source was silently rebased", rec.Code, rec.Body.String())
		}
	})
	t.Run("one of two replicas wins", func(t *testing.T) {
		f := newPublicationAPIFixture(t)
		second := NewServer(f.store, nil, nil, nil)
		second.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
		other := previewAPIHandler(second, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true})
		source := publicationAPISource(t, f, "")
		bodies := [][]byte{publicationAPIBody(t, source, publicationAPICandidate("replica-a", "read")), publicationAPIBody(t, source, publicationAPICandidate("replica-b", "write"))}
		gate := make(chan struct{})
		var arrived atomic.Int32
		f.store.beforeCommit = func() {
			if arrived.Add(1) == 2 {
				close(gate)
			}
			select {
			case <-gate:
			case <-t.Context().Done():
			case <-time.After(3 * time.Second):
				t.Error("both replicas did not reach the CAS barrier")
			}
		}
		handlers := []http.Handler{f.handler, other}
		results := make([]*httptest.ResponseRecorder, 2)
		var wg sync.WaitGroup
		for i := range handlers {
			wg.Go(func() {
				results[i] = publicationAPIRequest(handlers[i], http.MethodPost, policyPublicationPath, "publication-admin", bodies[i])
			})
		}
		wg.Wait()
		winners, conflicts := 0, 0
		for _, rec := range results {
			switch rec.Code {
			case http.StatusOK:
				winners++
			case http.StatusConflict:
				conflicts++
			default:
				t.Fatalf("unexpected CAS response %d %s", rec.Code, rec.Body.String())
			}
		}
		if winners != 1 || conflicts != 1 || publicationAPISnapshot(t, f).Head.Generation != 1 {
			t.Fatal("concurrent publications did not have one durable winner", winners, conflicts)
		}
	})
}

func TestPolicyPublicationCommittedReceiptSurvivesReloadFailure(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	before := f.server.activePolicyEngine().Revision()
	f.store.failAfterCommit.Store(true)
	body := publicationAPIBody(t, source, publicationAPICandidate("durable", "read"))
	result := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if result.Receipt.Replayed || result.LocalApplication.State != "pending" || f.server.activePolicyEngine().Revision() != before || publicationAPISnapshot(t, f).Head.PublicationID != result.Receipt.Head.PublicationID {
		t.Fatal("reload failure hid a committed write or fabricated apply", result)
	}
}

func TestPolicyPublicationUnknownCommitReconcilesExactBody(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("uncertain", "read"))
	f.store.unknownCommitOnce.Store(true)
	rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body)
	if rec.Code != http.StatusServiceUnavailable || publicationAPIErrorCode(t, rec) != "publication_commit_unknown" || strings.Contains(strings.ToLower(rec.Body.String()), "no changes") {
		t.Fatal("unknown outcome claimed rollback or lost exact retry guidance", rec.Code, rec.Body.String())
	}
	committed := publicationAPISnapshot(t, f)
	if committed.Head == nil {
		t.Fatal("fault fixture did not actually commit")
	}
	result := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if !result.Receipt.Replayed || result.Receipt.Head.PublicationID != committed.Head.PublicationID || !reflect.DeepEqual(committed, publicationAPISnapshot(t, f)) {
		t.Fatal("same-body reconciliation republished uncertain operation", result)
	}
}

func TestPolicyPublicationRestorePublishesFreshIdentity(t *testing.T) {
	f := newPublicationAPIFixture(t)
	firstSource := publicationAPISource(t, f, "")
	first := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, firstSource, publicationAPICandidate("version-a", "read"))))
	firstRevision := f.server.activePolicyEngine().Revision()
	nextSource := publicationAPISource(t, f, "")
	second := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, nextSource, publicationAPICandidate("version-b", "write"))))
	restore := publicationAPISource(t, f, policyPublicationPath+"?restore_from_publication_id="+first.Receipt.Head.PublicationID)
	if restore.Expected.Head == nil || restore.Expected.Head.PublicationID != second.Receipt.Head.PublicationID || restore.RestoreFromPublicationID == nil || *restore.RestoreFromPublicationID != first.Receipt.Head.PublicationID || !reflect.DeepEqual(restore.Candidate, publicationAPICandidate("version-a", "read")) {
		t.Fatal("restore seed did not use historical After against current head", restore)
	}
	wrongCandidate := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, restore, publicationAPICandidate("version-b", "write")))
	if wrongCandidate.Code != http.StatusConflict || publicationAPISnapshot(t, f).Head.PublicationID != second.Receipt.Head.PublicationID {
		t.Fatal("restore source ID was accepted for different content", wrongCandidate.Code, wrongCandidate.Body.String())
	}
	body := publicationAPIBody(t, restore, restore.Candidate)
	third := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if third.Receipt.Head.Generation != "3" || third.Receipt.Head.PublicationID == first.Receipt.Head.PublicationID || third.Receipt.Head.PublicationID == second.Receipt.Head.PublicationID || third.Receipt.Head.ContentDigest != first.Receipt.Head.ContentDigest || third.Receipt.RestoreFromPublicationID == nil || *third.Receipt.RestoreFromPublicationID != first.Receipt.Head.PublicationID || f.server.activePolicyEngine().Revision() == firstRevision {
		t.Fatal("rollback revived an old publication or approval namespace", third)
	}
	record, err := f.db.GetPolicyPublication(f.ctx, third.Receipt.Head.PublicationID)
	if err != nil || record.ParentPublicationID != second.Receipt.Head.PublicationID || record.PublicationBinding == nil || record.PublicationBinding.RestorePublicationID != first.Receipt.Head.PublicationID {
		t.Fatal("restore provenance was not durable structured metadata", record, err)
	}
	history := publicationAPIRequest(f.handler, http.MethodGet, "/admin-api/policy-history/"+third.Receipt.Head.PublicationID, "publication-admin", nil)
	var detail struct {
		Entry struct {
			RestoreFromPublicationID *string `json:"restore_from_publication_id"`
		}
	}
	if err := json.Unmarshal(history.Body.Bytes(), &detail); err != nil || history.Code != 200 || detail.Entry.RestoreFromPublicationID == nil || *detail.Entry.RestoreFromPublicationID != first.Receipt.Head.PublicationID {
		t.Fatal("history lost structured restore source", history.Code, history.Body.String(), err)
	}
	// Receipt recovery must precede the fresh-restore archive gate.
	gets := f.store.gets.Load()
	f.store.getOverride = func(*models.PolicyPublication) (*models.PolicyPublication, error) {
		return nil, &state.ErrNotFound{Resource: "policy_publication", ID: first.Receipt.Head.PublicationID}
	}
	replayed := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if !replayed.Receipt.Replayed || replayed.Receipt.Head != third.Receipt.Head || f.store.gets.Load() != gets {
		t.Fatal("restored receipt recovery required the historical source again", replayed)
	}
}

func TestPolicyPublicationRejectsUnavailableRestoreContentWithoutWrites(t *testing.T) {
	for _, kind := range []string{"metadata_only", "invalid_legacy"} {
		t.Run(kind, func(t *testing.T) {
			f := newPublicationAPIFixture(t)
			row := &models.PolicyGrant{ID: "archived", TenantID: "legacy-tenant", AgentID: "agent", Connector: "files"}
			if kind == "metadata_only" {
				row.Tools = &models.PolicyToolFilter{Allow: []string{strings.Repeat("x", models.MaxPolicyArchiveBytes+1)}}
			} else {
				row.ID = ""
			}
			if err := f.db.UpsertPolicyGrant(f.ctx, row); err != nil {
				t.Fatal(err)
			}
			historical, err := f.db.LoadPolicyPublicationHead(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.db.DeletePolicyGrant(f.ctx, row.ID); err != nil {
				t.Fatal(err)
			}
			if err := f.server.ReloadPolicyOverlays(f.ctx); err != nil {
				t.Fatal(err)
			}
			before := publicationAPISnapshot(t, f)
			get := publicationAPIRequest(f.handler, http.MethodGet, policyPublicationPath+"?restore_from_publication_id="+historical.PublicationID, "publication-admin", nil)
			if get.Code != http.StatusUnprocessableEntity {
				t.Fatalf("unsupported restore source %s: %d %s", kind, get.Code, get.Body.String())
			}
			source := publicationAPISource(t, f, "")
			source.RestoreFromPublicationID = &historical.PublicationID
			post := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, source, source.Candidate))
			if post.Code != http.StatusUnprocessableEntity || f.store.commits.Load() != 0 || !reflect.DeepEqual(before, publicationAPISnapshot(t, f)) {
				t.Fatal("unavailable history was replaced with empty policy or written", post.Code, post.Body.String())
			}
		})
	}
}

func TestPolicyPublicationRequiresExplicitVerifiedAdmin(t *testing.T) {
	for _, key := range []string{"publication-read", "publication-write", "publication-review", "publication-empty", "publication-unverified"} {
		t.Run(key, func(t *testing.T) {
			f := newPublicationAPIFixture(t)
			// The new gate remains strict even on a legacy compatibility deployment.
			f.handler = previewAPIHandler(f.server, publicationAPIProvider(), nil, auth.MiddlewareOpts{})
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				rec := publicationAPIRequest(f.handler, method, policyPublicationPath, key, []byte(`{}`))
				if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "source_digest") {
					t.Fatal("unverified/limited caller received publication access", method, rec.Code, rec.Body.String())
				}
			}
			if f.store.loads.Load() != 0 || f.store.commits.Load() != 0 {
				t.Fatal("denied caller reached global policy storage")
			}
		})
	}
	for _, strict := range []bool{false, true} {
		f := newPublicationAPIFixture(t)
		h := previewAPIHandler(f.server, nil, nil, auth.MiddlewareOpts{StrictPermissions: strict})
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := publicationAPIRequest(h, method, policyPublicationPath, "", []byte(`{}`))
			if rec.Code != 401 && rec.Code != 403 {
				t.Fatal("open deployment exposed publication", strict, method, rec.Code)
			}
		}
		if f.store.loads.Load() != 0 || f.store.commits.Load() != 0 {
			t.Fatal("open caller reached global policy storage")
		}
	}
}

func TestPolicyPublicationCookieCSRFAndReviewIsolation(t *testing.T) {
	f := newPublicationAPIFixture(t)
	admins := auth.NewAdminSessionStore(0)
	admin, err := admins.Create(&auth.AuthResult{Identity: "publication-operator", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	reviews := auth.NewReviewSessionStore(0)
	review, err := reviews.CreateReview(&auth.AuthResult{Identity: "reviewer", TenantID: "tenant-a", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	h := previewAPIHandler(f.server, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: admins, ReviewSessions: reviews})
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("cookie", "read"))
	request := func(handler http.Handler, method, name, id, csrf string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, policyPublicationPath, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: name, Value: id})
		if csrf != "" {
			r.Header.Set(auth.HeaderCSRF, csrf)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	if rec := request(h, http.MethodGet, auth.CookieAdminSession, admin.ID, ""); rec.Code != 200 {
		t.Fatal("Admin cookie source denied", rec.Code, rec.Body.String())
	}
	if rec := request(h, http.MethodPost, auth.CookieAdminSession, admin.ID, ""); rec.Code != 403 || f.store.commits.Load() != 0 {
		t.Fatal("publication accepted missing CSRF", rec.Code, rec.Body.String())
	}
	publicationAPIResult(t, request(h, http.MethodPost, auth.CookieAdminSession, admin.ID, admin.CSRF))
	wrongPurpose := previewAPIHandler(f.server, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: reviews, ReviewSessions: reviews})
	for _, name := range []string{auth.CookieAdminSession, auth.CookieReviewSession} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := request(wrongPurpose, method, name, review.ID, review.CSRF)
			if rec.Code != 401 {
				t.Fatal("Review session gained publication rights", method, name, rec.Code, rec.Body.String())
			}
		}
	}
	for _, path := range []string{"/review-api/policy-publication", "/internal/policy-publication", "/policy-publication"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := publicationAPIRequest(f.handler, method, path, "publication-admin", body)
			if rec.Code == 200 || strings.Contains(rec.Body.String(), "source_digest") {
				t.Fatal("another surface exposed publication", method, path, rec.Code)
			}
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rec := publicationAPIRequest(f.handler, method, policyPublicationPath, "publication-admin", body); rec.Code != 405 {
			t.Fatal("unregistered publication method", method, rec.Code)
		}
	}
}

func TestPolicyPublicationRejectsMalformedInputBeforeStorage(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	valid := publicationAPIBody(t, source, publicationAPICandidate("canonical", "read"))
	loads, commits := f.store.loads.Load(), f.store.commits.Load()
	bad := map[string][]byte{
		"unknown actor":                append(append([]byte(nil), valid[:len(valid)-1]...), []byte(`,"actor":"forged"}`)...),
		"duplicate outer key":          bytes.Replace(valid, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1),
		"case aliased schema key":      bytes.Replace(valid, []byte(`"schema_version":1`), []byte(`"Schema_Version":1`), 1),
		"missing restore marker":       bytes.Replace(valid, []byte(`,"restore_from_publication_id":null`), nil, 1),
		"unpaired reason surrogate":    bytes.Replace(valid, []byte(`"reason":"publish the reviewed policy pair"`), []byte(`"reason":"\ud800"`), 1),
		"unpaired candidate surrogate": bytes.Replace(valid, []byte(`"id":"canonical"`), []byte(`"id":"\udfff"`), 1),
		"unpaired argument surrogate":  bytes.Replace(valid, []byte(`"sequence":9007199254740993`), []byte(`"sequence":"\ud800"`), 1),
		"invalid utf8":                 bytes.Replace(valid, []byte("canonical"), []byte{'x', 0xff}, 1),
		"deep arguments":               bytes.Replace(valid, []byte(`9007199254740993`), []byte(strings.Repeat("[", 40)+"1"+strings.Repeat("]", 40)), 1),
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body)
			if rec.Code != 422 {
				t.Fatalf("malformed publication accepted: %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	if f.store.loads.Load() != loads || f.store.commits.Load() != commits {
		t.Fatal("malformed body reached SQL source or writer")
	}
	oversize := bytes.Repeat([]byte("x"), policy.MaxPreviewBytes+1)
	if rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", oversize); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatal("oversize publication not bounded", rec.Code)
	}
	wrongType := httptest.NewRequest(http.MethodPost, policyPublicationPath, bytes.NewReader(valid))
	wrongType.Header.Set("Authorization", "Bearer publication-admin")
	wrongType.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, wrongType)
	if rec.Code != 415 {
		t.Fatal("publication accepted unsupported media type", rec.Code)
	}
}

func TestPolicyPublicationCandidateCanonicalizationAndBounds(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	for name, candidate := range map[string]policy.PreviewOverlaySet{
		"empty grant filter":    {Grants: []policy.Grant{{ID: "empty-tools", TenantID: "tenant-a", AgentID: "agent", Connector: "files", Tools: &policy.ToolFilter{}}}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		"out of byte order":     {Grants: []policy.Grant{{ID: "b", TenantID: "tenant-a", AgentID: "agent-b", Connector: "files"}, {ID: "a", TenantID: "tenant-a", AgentID: "agent-a", Connector: "files"}}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		"SQL identity too long": publicationAPICandidate(strings.Repeat("i", 256), "read"),
	} {
		t.Run(name, func(t *testing.T) {
			body := publicationAPIBody(t, source, candidate)
			if _, _, _, err := parsePolicyPublication(body); err == nil {
				t.Fatal("noncanonical/unpublishable candidate accepted")
			}
			rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body)
			if rec.Code != 422 {
				t.Fatal("bad candidate reached publication", rec.Code, rec.Body.String())
			}
		})
	}
	valid := publicationAPIBody(t, source, publicationAPICandidate(strings.Repeat("i", 255), strings.Repeat("t", 256)))
	if _, _, _, err := parsePolicyPublication(valid); err != nil {
		t.Fatal("valid byte-boundary candidate rejected", err)
	}
	var request policyPublicationRequest
	if err := json.Unmarshal(valid, &request); err != nil {
		t.Fatal(err)
	}
	request.Reason = strings.Repeat("r", 1025)
	if _, _, _, err := parsePolicyPublication(previewAPIMarshal(t, request)); err == nil {
		t.Fatal("oversize reason accepted")
	}
	if f.store.commits.Load() != 0 {
		t.Fatal("invalid/parse-only cases wrote policy")
	}
}

func TestPolicyPublicationCompleteIntentKeepsArgumentNumbersExact(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("intent", "read"))
	_, _, first, err := parsePolicyPublication(body)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(body, []byte("9007199254740993"), []byte("9007199254740992"), 1)
	_, _, second, err := parsePolicyPublication(changed)
	if err != nil {
		t.Fatal(err)
	}
	if first.PublicationBinding.IntentDigest == second.PublicationBinding.IntentDigest {
		t.Fatal("complete publication intent rounded fixture arguments")
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "  "); err != nil {
		t.Fatal(err)
	}
	_, _, same, err := parsePolicyPublication(pretty.Bytes())
	if err != nil || same.PublicationBinding.IntentDigest != first.PublicationBinding.IntentDigest {
		t.Fatal("insignificant JSON whitespace changed replay identity", err)
	}
}

func TestPolicyPublicationReplicaCommitBetweenMissAndSourceReconciles(t *testing.T) {
	f := newPublicationAPIFixture(t)
	second := NewServer(f.store, nil, nil, nil)
	second.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
	other := previewAPIHandler(second, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("same-operation", "read"))
	var armed atomic.Bool
	armed.Store(true)
	var firstReceipt policyPublicationResponse
	f.store.beforeLoad = func() {
		if !armed.CompareAndSwap(true, false) {
			return
		}
		firstReceipt = publicationAPIResult(t, publicationAPIRequest(other, http.MethodPost, policyPublicationPath, "publication-admin", body))
	}
	result := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
	if !result.Receipt.Replayed || result.Receipt.Head != firstReceipt.Receipt.Head || f.store.commits.Load() != 1 || publicationAPISnapshot(t, f).Head.Generation != 1 {
		t.Fatal("same-operation source race was not reconciled without another write", result)
	}
}

func TestPolicyPublicationChecksCompleteExpectedHeadAndQuery(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, source, publicationAPICandidate("initial", "read"))))
	for _, field := range []string{"commit_time", "content_digest", "generation"} {
		t.Run(field, func(t *testing.T) {
			source := publicationAPISource(t, f, "")
			head := *source.Expected.Head
			source.Expected.Head = &head
			switch field {
			case "commit_time":
				head.CommittedAt = head.CommittedAt.Add(time.Second)
			case "content_digest":
				head.ContentDigest = "policy-content-v1-" + strings.Repeat("f", 64)
			case "generation":
				head.Generation = "9007199254740993"
			}
			before := publicationAPISnapshot(t, f)
			rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, source, publicationAPICandidate("candidate", "write")))
			if rec.Code != http.StatusConflict || !reflect.DeepEqual(before, publicationAPISnapshot(t, f)) {
				t.Fatal("forged/stale complete expected head reached CAS", field, rec.Code, rec.Body.String())
			}
		})
	}
	loads := f.store.loads.Load()
	for _, query := range []string{"tenant_id=another", "restore_from_publication_id=", "restore_from_publication_id=" + uuid.NewString() + "&restore_from_publication_id=" + uuid.NewString(), "restore_from_publication_id=not-an-id", "restore_from_publication_id=%zz"} {
		rec := publicationAPIRequest(f.handler, http.MethodGet, policyPublicationPath+"?"+query, "publication-admin", nil)
		if rec.Code != 422 {
			t.Fatal("invalid publication-source query accepted", query, rec.Code, rec.Body.String())
		}
	}
	if f.store.loads.Load() != loads {
		t.Fatal("invalid query reached global SQL source")
	}
}

func TestPolicyPublicationAcceptsWellFormedUnicodeAndLiteralEscapes(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("emoji-😀", "read"))
	var request policyPublicationRequest
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	var preview policy.PreviewRequest
	if err := json.Unmarshal(request.Preview, &preview); err != nil {
		t.Fatal(err)
	}
	preview.Cases[0].Input.Args = json.RawMessage(`{"literal":"\\ud800","valid_pair":"\ud83d\ude00"}`)
	request.Preview = previewAPIMarshal(t, preview)
	if _, _, _, err := parsePolicyPublication(previewAPIMarshal(t, request)); err != nil {
		t.Fatal("valid Unicode pair or escaped literal was treated as an unpaired surrogate", err)
	}
}

func TestPolicyPublicationUnavailableEngineAndBackend(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	body := publicationAPIBody(t, source, publicationAPICandidate("candidate", "read"))
	f.server.SetPolicyEngine(nil)
	loads := f.store.loads.Load()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := publicationAPIRequest(f.handler, method, policyPublicationPath, "publication-admin", body)
		if rec.Code != 409 || publicationAPIErrorCode(t, rec) != "publication_source_unavailable" {
			t.Fatal("disabled engine admitted publication", method, rec.Code, rec.Body.String())
		}
	}
	if f.store.loads.Load() != loads || f.store.commits.Load() != 0 || publicationAPISnapshot(t, f).Head != nil {
		t.Fatal("disabled engine initialized or read policy rows")
	}
	server := NewServer(&previewNoIOStore{}, nil, nil, nil)
	server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
	handler := previewAPIHandler(server, publicationAPIProvider(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := publicationAPIRequest(handler, method, policyPublicationPath, "publication-admin", body)
		if rec.Code != 501 {
			t.Fatal("unsupported backend accepted publication", method, rec.Code, rec.Body.String())
		}
	}
}

func TestPolicyPublicationMismatchedCommitReceiptRemainsUnknown(t *testing.T) {
	for _, field := range []string{"lineage", "generation", "content", "reused_publication_id"} {
		t.Run(field, func(t *testing.T) {
			f := newPublicationAPIFixture(t)
			initial := publicationAPISource(t, f, "")
			publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", publicationAPIBody(t, initial, publicationAPICandidate("initial", "read"))))
			source := publicationAPISource(t, f, "")
			body := publicationAPIBody(t, source, publicationAPICandidate("next", "write"))
			f.store.receiptOverride = func(receipt *models.PolicyCommitReceipt) *models.PolicyCommitReceipt {
				copy := *receipt
				switch field {
				case "lineage":
					copy.Head.LineageID = uuid.NewString()
				case "generation":
					copy.Head.Generation += 5
				case "content":
					copy.Head.ContentDigest = "policy-content-v1-" + strings.Repeat("f", 64)
				case "reused_publication_id":
					copy.Head.PublicationID = source.Expected.Head.PublicationID
				}
				return &copy
			}
			rec := publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body)
			if rec.Code != http.StatusServiceUnavailable || publicationAPIErrorCode(t, rec) != "publication_commit_unknown" {
				t.Fatal("mismatched adapter receipt was claimed committed", field, rec.Code, rec.Body.String())
			}
			real := publicationAPISnapshot(t, f)
			if real.Head == nil || real.Head.Generation != 2 {
				t.Fatal("fault fixture did not commit the actual next publication")
			}
			commits := f.store.commits.Load()
			recovered := publicationAPIResult(t, publicationAPIRequest(f.handler, http.MethodPost, policyPublicationPath, "publication-admin", body))
			if !recovered.Receipt.Replayed || recovered.Receipt.Head.PublicationID != real.Head.PublicationID || f.store.commits.Load() != commits {
				t.Fatal("matching original receipt could not reconcile adapter mismatch", recovered)
			}
		})
	}
}

func TestPolicyPublicationPreviewAndStoredCandidateDigestsAgree(t *testing.T) {
	f := newPublicationAPIFixture(t)
	source := publicationAPISource(t, f, "")
	cases := []policy.PreviewOverlaySet{
		{Grants: []policy.Grant{}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		publicationAPICandidate("plain", ""),
		{Grants: []policy.Grant{{ID: "tools", TenantID: "tenant-a", AgentID: "agent", Connector: "files", Tools: &policy.ToolFilter{Allow: []string{" write ", "read"}, Deny: []string{"delete"}}}}, MandatoryHITL: []policy.MandatoryHITLRule{{ID: "review", TenantID: "tenant-a", Connector: "files", Tools: []string{}}}},
		{Grants: []policy.Grant{{ID: "BMP", TenantID: "\ue000", AgentID: "agent", Connector: "files"}, {ID: "supplementary", TenantID: "𐀀", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []policy.MandatoryHITLRule{{ID: "a", TenantID: "tenant-a", AgentID: "agent", Connector: "files", Tools: []string{"write", "read"}}, {ID: "b", TenantID: "tenant-b", Connector: "files"}}},
	}
	engineSource, err := f.server.activePolicyEngine().CapturePreviewSource()
	if err != nil {
		t.Fatal(err)
	}
	for index, candidate := range cases {
		_, preview, commit, err := parsePolicyPublication(publicationAPIBody(t, source, candidate))
		if err != nil {
			t.Fatalf("accepted canonical candidate %d rejected: %v", index, err)
		}
		report, err := engineSource.Preview(t.Context(), preview)
		if err != nil {
			t.Fatal(err)
		}
		digest, err := models.PolicyOverlayContentDigest(commit.Candidate)
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimPrefix(report.CandidateOverlayDigest, "preview-overlays-v1-") != strings.TrimPrefix(digest, "policy-content-v1-") {
			t.Fatal("reviewed overlay digest cannot correlate to persisted canonical content", index, report.CandidateOverlayDigest, digest)
		}
	}
}
