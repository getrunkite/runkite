package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/evidenceexport"
	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

func evidencePath(kind, id string) string {
	return strings.Replace(investigationPath(kind, id, "acme"), "?", "/export?", 1)
}
func decodeEvidence(t *testing.T, w *httptest.ResponseRecorder) (evidenceexport.Terminal, []map[string]json.RawMessage) {
	t.Helper()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/x-ndjson" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Content-Disposition") != `attachment; filename="runkite-evidence.ndjson"` || w.Header().Get("Content-Length") != strconv.Itoa(w.Body.Len()) {
		t.Fatalf("invalid export response: code=%d headers=%v body=%s", w.Code, w.Header(), w.Body.String())
	}
	body := w.Body.Bytes()
	if len(body) > evidenceexport.MaxBytes || len(body) == 0 || body[len(body)-1] != '\n' {
		t.Fatal("invalid bounded framing")
	}
	lines := bytes.Split(body[:len(body)-1], []byte{'\n'})
	records := make([]map[string]json.RawMessage, 0, len(lines))
	for _, line := range lines {
		var r map[string]json.RawMessage
		if json.Unmarshal(line, &r) != nil {
			t.Fatal("invalid NDJSON record")
		}
		records = append(records, r)
	}
	var terminal evidenceexport.Terminal
	if json.Unmarshal(lines[len(lines)-1], &terminal) != nil || terminal.Type != "completeness" || terminal.HistoryComplete {
		t.Fatal("missing terminal or invented history")
	}
	prefix := body[:len(body)-len(lines[len(lines)-1])-1]
	hash := sha256.Sum256(prefix)
	if terminal.PrefixBytes != len(prefix) || terminal.PrefixSHA256 != hex.EncodeToString(hash[:]) || terminal.RecordsBeforeTerminal != len(lines)-1 {
		t.Fatal("incorrect terminal integrity or counters")
	}
	for _, sentinel := range []string{"synthetic-sensitive", "synthetic-credential", "requester_identity", "mutation_id", "credential_ref", "\"args\":", "\"principal\":", "\"metadata\":"} {
		if bytes.Contains(body, []byte(sentinel)) {
			t.Fatalf("sensitive field leaked: %s", sentinel)
		}
	}
	return terminal, records
}

func TestEvidenceExportSQLiteRetainedEventsReadOnly(t *testing.T) {
	env := newActionAPIEnv(t, "json", "approved")
	pending := env.approve(t)
	called := env.call(t)
	id := called.Header().Get(headerConnectorActionID)
	beforeAction, err := env.store.GetConnectorAction(env.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	beforePending, err := env.store.GetPendingAction(env.ctx, pending)
	if err != nil {
		t.Fatal(err)
	}
	beforeRun, err := env.store.GetRun(env.ctx, "run")
	if err != nil {
		t.Fatal(err)
	}
	beforeEvents, err := env.store.ListConnectorActionEvents(env.ctx, id, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	h := connectorActionAdminHandler(env.s)
	for _, tc := range []struct{ kind, id string }{{investigation.ConnectorActions, id}, {investigation.PendingActions, pending}} {
		w := connectorActionAdminGet(h, evidencePath(tc.kind, tc.id), "fixture-admin")
		terminal, records := decodeEvidence(t, w)
		if !terminal.CollectionComplete || terminal.EventsReturned != 4 || terminal.SourcesDeclared != 1 || terminal.SourcesComplete != 1 {
			t.Fatalf("retained prefix not accounted: %+v body=%s", terminal, w.Body.String())
		}
		if len(records) != 8 {
			t.Fatalf("expected manifest/summary/source/4events/terminal: %d", len(records))
		}
	}
	afterAction, _ := env.store.GetConnectorAction(env.ctx, id)
	afterPending, _ := env.store.GetPendingAction(env.ctx, pending)
	afterRun, _ := env.store.GetRun(env.ctx, "run")
	afterEvents, _ := env.store.ListConnectorActionEvents(env.ctx, id, 0, 100)
	if !reflect.DeepEqual(beforeAction, afterAction) || !reflect.DeepEqual(beforePending, afterPending) || !reflect.DeepEqual(beforeRun, afterRun) || !reflect.DeepEqual(beforeEvents, afterEvents) || env.effects.Load() != 1 {
		t.Fatal("export mutated source rows, outbox semantics or external effects")
	}
}

func TestEvidenceExportAuthorizationInputsAndHead(t *testing.T) {
	env := newActionAPIEnv(t, "json", "policy")
	id := env.call(t).Header().Get(headerConnectorActionID)
	path := evidencePath(investigation.ConnectorActions, id)
	h := connectorActionAdminHandler(env.s)
	for _, key := range []string{"", "wrong", "fixture-reader", "fixture-empty"} {
		w := connectorActionAdminGet(h, path, key)
		if (w.Code != 401 && w.Code != 403) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("export denial failed: %q %d", key, w.Code)
		}
	}
	for _, suffix := range []string{"", "?tenant_id=", "?tenant_id=acme&tenant_id=acme", "?tenant_id=acme&cursor=old", "?tenant_id=acme&offset=0", "?tenant_id=acme&limit=1000", "?tenant_id=other&cursor=old", "?tenant_id=acme&until=2026-12-06T00:00:00Z", "?tenant_id=%zz", "?tenant_id=" + strings.Repeat("a", 1024)} {
		w := connectorActionAdminGet(h, strings.Split(path, "?")[0]+suffix, "fixture-admin")
		if w.Code != 400 {
			t.Fatalf("unsupported query accepted: %s %d", suffix, w.Code)
		}
	}
	if w := connectorActionAdminGet(h, strings.Replace(path, "tenant_id=acme", "tenant_id=other", 1), "fixture-admin"); w.Code != 404 {
		t.Fatalf("foreign tenant exported: %d", w.Code)
	}
	for _, method := range []string{"GET", "HEAD"} {
		r := httptest.NewRequest(method, path, strings.NewReader("forbidden body"))
		r.Header.Set("Authorization", "Bearer fixture-admin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("body accepted: %s %d", method, w.Code)
		}
	}
	r := httptest.NewRequest("HEAD", path, nil)
	r.Header.Set("Authorization", "Bearer fixture-admin")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") == "" {
		t.Fatal("HEAD returned a body or lacked size")
	}
	r = httptest.NewRequest("POST", path, nil)
	r.Header.Set("Authorization", "Bearer fixture-admin")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 405 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("export mutation route accepted")
	}
	r = httptest.NewRequest("GET", path, nil)
	r.SetPathValue("id", id)
	w = httptest.NewRecorder()
	env.s.handleAdminExportAction(w, r)
	if w.Code != 403 {
		t.Fatal("open-mode direct handler exposed export")
	}
}

func TestEvidenceExportReviewNeverAcquiresDownloadPermission(t *testing.T) {
	f := newReviewFixture(t)
	for _, key := range []string{"read-a", "approve-a", "admin-a"} {
		path := "/review-api/operation-investigations/connector-actions/" + f.actions["a"][0] + "/export"
		w := reviewRequest(f.handler, "GET", path, key, "", nil, "")
		if w.Code != 403 {
			t.Fatalf("review exported: key=%s code=%d", key, w.Code)
		}
	}
}

func TestEvidenceExportAppCorrelationNeverBorrowsManagedHistory(t *testing.T) {
	env, store, id := investigationReadFixture(t)
	expiry := time.Now().Add(time.Hour)
	store.pending.ExpiresAt = &expiry
	store.pending.Generation = 0
	store.pending.RunIncarnationID = ""
	store.pending.TargetRevision = ""
	store.pending.ToolRevision = ""
	w := connectorActionAdminGet(connectorActionAdminHandler(env.s), evidencePath(investigation.PendingActions, id), "fixture-admin")
	terminal, _ := decodeEvidence(t, w)
	if !terminal.CollectionComplete || terminal.SourcesDeclared != 0 || terminal.EventsReturned != 0 || store.runReads != 0 || store.searches != 0 {
		t.Fatalf("app namespace borrowed managed events: %+v", terminal)
	}
}

type evidenceFaultStore struct {
	alias *models.ConnectorAction
	*actionFailureStore
	t                    *testing.T
	mode                 string
	getCalls, eventCalls int
	hook                 func()
}

func (s *evidenceFaultStore) GetConnectorAction(ctx context.Context, id string) (*models.ConnectorAction, error) {
	s.t.Helper()
	if tenant.IsSystem(ctx) || tenant.FromContext(ctx) != "acme" {
		s.t.Fatal("export source widened tenant")
	}
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 5*time.Second {
		s.t.Fatal("unbounded export source read")
	}
	s.getCalls++
	if s.mode == "alias" && s.alias != nil {
		return s.alias, nil
	}
	row, err := s.actionFailureStore.GetConnectorAction(ctx, id)
	if s.mode == "alias" && err == nil {
		s.alias = row
	}
	if err == nil && s.getCalls > 1 && s.mode == "before_thread" {
		row.ThreadID = "replacement-before-list"
	}
	if err == nil && s.getCalls > 1 && s.mode == "before_created" {
		row.RunCreatedAt = row.RunCreatedAt.Add(time.Hour)
	}
	if err == nil && s.eventCalls > 0 && s.mode == "replaced" {
		row.RunIncarnationID = "foreign-replacement"
		row.ThreadID = "foreign-thread"
	}
	return row, err
}
func (s *evidenceFaultStore) ListConnectorActionEvents(ctx context.Context, id string, after int64, limit int) ([]*models.ConnectorActionEvent, error) {
	s.t.Helper()
	if tenant.IsSystem(ctx) || tenant.FromContext(ctx) != "acme" || after != 0 || limit < 1 || limit > 201 {
		s.t.Fatal("unbounded or unscoped event read")
	}
	s.eventCalls++
	if s.mode == "alias" && s.alias != nil {
		s.alias.ThreadID = "replacement-thread"
	}
	if s.hook != nil {
		s.hook()
	}
	if s.mode == "unavailable" {
		return nil, errors.New("synthetic-sensitive-storage-detail")
	}
	if s.mode == "disconnect" {
		return nil, context.Canceled
	}
	events, err := s.actionFailureStore.ListConnectorActionEvents(ctx, id, after, limit)
	if s.mode == "gap" && len(events) > 1 {
		events = events[1:]
	}
	if s.mode == "foreign" && len(events) > 0 {
		events[0].TenantID = "foreign"
		events[0].ActionID = "foreign-action"
		events[0].DispatchID = "foreign-sensitive-dispatch"
	}
	if s.mode == "future" && len(events) > 0 {
		events[0].ObservedAt = time.Now().Add(time.Hour)
	}
	if s.mode == "ties" && len(events) > 0 {
		for i := range events {
			events[i].ObservedAt = events[0].ObservedAt
		}
	}
	return events, err
}
func TestEvidenceExportChangedPrunedMissingAndGappedSources(t *testing.T) {
	for _, mode := range []string{"replaced", "before_thread", "before_created", "alias", "pruned", "unavailable", "disconnect", "gap", "foreign", "future", "ties"} {
		t.Run(mode, func(t *testing.T) {
			env := newActionAPIEnv(t, "json", "policy")
			id := env.call(t).Header().Get(headerConnectorActionID)
			store := &evidenceFaultStore{actionFailureStore: env.store, t: t, mode: mode}
			if mode == "pruned" {
				store.hook = func() {
					if _, err := env.store.PruneConnectorActions(env.ctx, time.Now().Add(time.Hour), 10); err != nil {
						t.Fatal(err)
					}
				}
			}
			env.s.store = store
			w := connectorActionAdminGet(connectorActionAdminHandler(env.s), evidencePath(investigation.ConnectorActions, id), "fixture-admin")
			terminal, _ := decodeEvidence(t, w)
			if mode == "ties" {
				if !terminal.CollectionComplete || terminal.EventsReturned != 4 {
					t.Fatal("equal timestamps broke sequence ordering")
				}
				return
			}
			if terminal.CollectionComplete {
				t.Fatalf("incomplete source called complete: mode=%s body=%s", mode, w.Body.String())
			}
			if (mode == "replaced" || mode == "before_thread" || mode == "before_created" || mode == "alias" || mode == "pruned" || mode == "unavailable" || mode == "disconnect") && terminal.EventsReturned != 0 {
				t.Fatal("unsafe source events escaped before terminal")
			}
			if strings.Contains(w.Body.String(), "foreign-sensitive-dispatch") {
				t.Fatal("foreign source metadata leaked")
			}
		})
	}
}

func TestEvidenceExportExpiredSessionAndCancelledRequest(t *testing.T) {
	env := newActionAPIEnv(t, "json", "policy")
	id := env.call(t).Header().Get(headerConnectorActionID)
	sessions := auth.NewAdminSessionStore(time.Nanosecond)
	session, err := sessions.Create(&auth.AuthResult{Identity: "operator", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"session-fixture": {Name: "operator", Permissions: []string{"admin"}}})
	h := auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: sessions}, env.s.Handler())
	r := httptest.NewRequest("GET", evidencePath(investigation.ConnectorActions, id), nil)
	r.AddCookie(&http.Cookie{Name: auth.CookieAdminSession, Value: session.ID})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 && w.Code != 403 {
		t.Fatalf("expired session obtained a new export: %d", w.Code)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r = httptest.NewRequest("GET", evidencePath(investigation.ConnectorActions, id), nil).WithContext(ctx)
	r.Header.Set("Authorization", "Bearer fixture-admin")
	w = httptest.NewRecorder()
	connectorActionAdminHandler(env.s).ServeHTTP(w, r)
	if w.Code == 200 || strings.Contains(w.Body.String(), `"type":"completeness"`) {
		t.Fatal("cancelled collection returned a complete attachment")
	}
}

type disconnectedEvidenceWriter struct {
	header http.Header
	code   int
	body   []byte
}

func (w *disconnectedEvidenceWriter) Header() http.Header  { return w.header }
func (w *disconnectedEvidenceWriter) WriteHeader(code int) { w.code = code }
func (w *disconnectedEvidenceWriter) Write(b []byte) (int, error) {
	n := len(b) / 2
	w.body = append(w.body, b[:n]...)
	return n, io.ErrClosedPipe
}
func TestEvidenceExportDisconnectedResponseHasNoValidTerminal(t *testing.T) {
	env := newActionAPIEnv(t, "json", "policy")
	id := env.call(t).Header().Get(headerConnectorActionID)
	r := httptest.NewRequest("GET", evidencePath(investigation.ConnectorActions, id), nil)
	r.Header.Set("Authorization", "Bearer fixture-admin")
	w := &disconnectedEvidenceWriter{header: make(http.Header)}
	connectorActionAdminHandler(env.s).ServeHTTP(w, r)
	if w.code != 200 || strings.Contains(string(w.body), `"type":"completeness"`) || strconv.Itoa(len(w.body)) == w.header.Get("Content-Length") {
		t.Fatal("disconnected output appeared complete")
	}
	if env.effects.Load() != 1 {
		t.Fatal("disconnect caused an execution retry")
	}
}
