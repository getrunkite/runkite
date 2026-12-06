// Package milestone_test qualifies actual installed consumers against one SQL policy contract.
package milestone_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/bridge"
	pb "github.com/getrunkite/runkite/internal/bridge/runnerpb"
	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/postgres"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport"
	redistransport "github.com/getrunkite/runkite/internal/transport/redis"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

const fixtureAdmin = "milestone-local-admin-fixture"
const fixtureClient = "milestone-local-client-fixture"
const fixtureRunner = "milestone-local-runner-fixture"

type configuration struct {
	Python           string         `json:"python"`
	Node             string         `json:"node"`
	TypeScriptCLI    string         `json:"typescript_cli"`
	PythonConfig     string         `json:"python_config"`
	TypeScriptConfig string         `json:"typescript_config"`
	LangflowPython   string         `json:"langflow_python"`
	PostgresDSN      string         `json:"postgres_dsn"`
	RedisURL         string         `json:"redis_url"`
	Output           string         `json:"output"`
	Provenance       map[string]any `json:"provenance"`
}
type command struct {
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
}
type observation struct {
	RunID    string         `json:"run_id"`
	Step     int            `json:"step"`
	Response map[string]any `json:"response"`
}
type control struct {
	commands chan command
	results  chan observation
	next     atomic.Int32
	runID    string
}

func (c *control) serve(w http.ResponseWriter, r *http.Request) {
	var in observation
	if r.Method != "POST" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil || in.RunID != c.runID {
		http.Error(w, "invalid fixture request", 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/next":
		if in.Step != int(c.next.Add(1))-1 {
			http.Error(w, "nonsequential fixture step", http.StatusConflict)
			return
		}
		select {
		case cmd := <-c.commands:
			_ = json.NewEncoder(w).Encode(cmd)
		case <-r.Context().Done():
		}
	case "/result":
		select {
		case c.results <- in:
			_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		case <-r.Context().Done():
		}
	default:
		http.NotFound(w, r)
	}
}

type processLog struct {
	sync.Mutex
	value []byte
}

func (l *processLog) Write(p []byte) (int, error) {
	l.Lock()
	defer l.Unlock()
	l.value = append(l.value, p...)
	if len(l.value) > 16000 {
		l.value = l.value[len(l.value)-16000:]
	}
	return len(p), nil
}
func (l *processLog) String() string { l.Lock(); defer l.Unlock(); return string(l.value) }

type process struct {
	command *exec.Cmd
	done    chan error
	log     *processLog
	stopped bool
}

func launch(t *testing.T, executable string, args []string, directory string, extra map[string]string) *process {
	t.Helper()
	p := &process{command: exec.Command(executable, args...), done: make(chan error, 1), log: &processLog{}}
	p.command.Dir = directory
	// An allowlist avoids inheriting ambient cloud, npm, database or model credentials.
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "SYSTEMROOT"} {
		if value, ok := os.LookupEnv(key); ok {
			p.command.Env = append(p.command.Env, key+"="+value)
		}
	}
	for key, value := range extra {
		p.command.Env = append(p.command.Env, key+"="+value)
	}
	p.command.Stdout, p.command.Stderr = p.log, p.log
	if err := p.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.done <- p.command.Wait() }()
	t.Cleanup(func() { p.stop(t, false) })
	return p
}
func (p *process) stop(t *testing.T, kill bool) {
	t.Helper()
	if p.stopped {
		return
	}
	p.stopped = true
	if kill {
		_ = p.command.Process.Kill()
	} else {
		_ = p.command.Process.Signal(os.Interrupt)
	}
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		_ = p.command.Process.Kill()
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			t.Error("owned worker did not exit")
		}
	}
}
func (p *process) wait(t *testing.T) {
	t.Helper()
	select {
	case err := <-p.done:
		p.stopped = true
		if err != nil {
			t.Fatalf("native caller failed: %v\n%s", err, p.log)
		}
	case <-time.After(35 * time.Second):
		t.Fatalf("native caller did not finish: %s", p.log)
	}
}
func require(t *testing.T, ok bool, message string) {
	t.Helper()
	if !ok {
		t.Fatal(message)
	}
}
func decode[T any](t *testing.T, value any) T {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result T
	if err = json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func waitFor(t *testing.T, description string, operation func() bool) {
	t.Helper()
	for deadline := time.Now().Add(25 * time.Second); time.Now().Before(deadline); {
		if operation() {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("timed out: " + description)
}
func request(t *testing.T, base, method, path, key string, body any, want int) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != want {
		t.Fatalf("%s %s: status%d want%d body%s", method, path, response.StatusCode, want, data)
	}
	if len(data) == 0 {
		return nil
	}
	var out map[string]any
	if err = json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func publish(t *testing.T, base string, tools []string, review bool) string {
	t.Helper()
	source := request(t, base, "GET", "/admin-api/policy-publication", fixtureAdmin, nil, 200)
	previewSource := source["preview_source"].(map[string]any)
	grants := []policy.Grant{}
	if tools != nil {
		grants = append(grants, policy.Grant{ID: "milestone-grant", TenantID: "default", AgentID: "milestone_agent", Connector: "fixture", Tools: &policy.ToolFilter{Allow: tools}})
	}
	rules := []policy.MandatoryHITLRule{}
	if review {
		rules = append(rules, policy.MandatoryHITLRule{ID: "milestone-review", TenantID: "default", AgentID: "milestone_agent", Connector: "fixture", Tools: []string{"write"}})
	}
	sort.Strings(tools)
	preview := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: previewSource["source_digest"].(string), ExpectedPolicyRevision: previewSource["policy_revision"].(string), Candidate: policy.PreviewOverlaySet{Grants: grants, MandatoryHITL: rules}, Cases: []policy.PreviewCase{{ID: "write", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "default", Principal: "milestone-caller", AgentID: "milestone_agent", Connector: "fixture", Tool: "write", Args: json.RawMessage(`{"case":"milestone"}`)}}}}
	result := request(t, base, "POST", "/admin-api/policy-publication", fixtureAdmin, map[string]any{"schema_version": 1, "operation_id": uuid.NewString(), "reason": "qualify an exact installed-consumer policy transition", "expected": source["expected"], "preview": preview, "restore_from_publication_id": nil}, 200)
	app := result["local_application"].(map[string]any)
	require(t, app["state"] == "receipt_applied", "publication was not applied to the consuming HTTP process")
	return app["policy_revision"].(string)
}

type fixtureTarget struct {
	server     *httptest.Server
	mu         sync.Mutex
	credential string
	effects    int
	rotations  int
	held       chan struct{}
	release    chan struct{}
}

func newTarget(t *testing.T) *fixtureTarget {
	target := &fixtureTarget{credential: "synthetic-milestone-before", held: make(chan struct{}, 1), release: make(chan struct{})}
	target.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target.mu.Lock()
		valid := r.Header.Get("Authorization") == "Bearer "+target.credential
		target.mu.Unlock()
		if !valid {
			http.Error(w, "fixture authentication rejected", http.StatusUnauthorized)
			return
		}
		var rpc struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&rpc) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		var result any = map[string]any{}
		switch rpc.Method {
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "write", "inputSchema": map[string]any{"type": "object"}}, map[string]any{"name": "hold", "inputSchema": map[string]any{"type": "object"}}}}
		case "tools/call":
			if rpc.Params.Name != "write" && rpc.Params.Name != "hold" {
				http.Error(w, "invalid tool", 400)
				return
			}
			target.mu.Lock()
			target.effects++
			if target.credential == "synthetic-milestone-after" {
				target.rotations++
			}
			target.mu.Unlock()
			if rpc.Params.Name == "hold" {
				target.held <- struct{}{}
				select {
				case <-target.release:
				case <-r.Context().Done():
				}
				return
			}
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "synthetic milestone effect observed"}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rpc.ID, "result": result})
	}))
	t.Cleanup(target.server.Close)
	t.Cleanup(func() { close(target.release) })
	return target
}
func (f *fixtureTarget) registry() *connector.Registry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": {Auth: connector.AuthConfig{Type: "bearer", BearerToken: f.credential}, MCP: &connector.MCPConfig{URL: f.server.URL}}})
}
func (f *fixtureTarget) count() int { f.mu.Lock(); defer f.mu.Unlock(); return f.effects }
func (f *fixtureTarget) rotate() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.credential = "synthetic-milestone-after"
}

func TestControlPlaneMilestone(t *testing.T) {
	path := os.Getenv("RUNKITE_MILESTONE_CONFIG")
	if path == "" {
		t.Skip("run scripts/qualify-control-plane-milestone.py with owned disposable services")
	}
	require(t, filepath.IsAbs(path), "absolute qualification config required")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg configuration
	if err = json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{cfg.PostgresDSN, cfg.RedisURL} {
		parsed, err := url.Parse(address)
		require(t, err == nil && parsed.Hostname() == "127.0.0.1", "dedicated loopback fixture services required")
	}
	var receipts []map[string]any
	for _, consumer := range []string{"python", "typescript", "langflow"} {
		t.Run(consumer, func(t *testing.T) { receipts = append(receipts, qualifyConsumer(t, cfg, consumer)) })
	}
	if t.Failed() {
		return
	}
	receipt := map[string]any{"schema_version": 1, "passed": true, "backend": "Postgres + Redis", "consumers": receipts, "provenance": cfg.Provenance, "scope": "single HTTP process, real installed consumers, synthetic connector and no external model"}
	file, err := os.OpenFile(cfg.Output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err = json.NewEncoder(file).Encode(receipt); err != nil {
		t.Fatal(err)
	}
}

func qualifyConsumer(t *testing.T, cfg configuration, consumer string) map[string]any {
	t.Helper()
	ctx := tenant.ScopedContext(context.Background(), "default")
	store, err := postgres.New(ctx, cfg.PostgresDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.Init(ctx); err != nil {
		t.Fatal(err)
	}
	options, err := goredis.ParseURL(cfg.RedisURL)
	if err != nil {
		t.Fatal(err)
	}
	redis := goredis.NewClient(options)
	t.Cleanup(func() { _ = redis.Close() })
	if err = redis.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	queue, broker, cancels := redistransport.NewQueue(redis), redistransport.NewBroker(redis), redistransport.NewCancelBus(redis)
	plane := api.NewServer(store, queue, broker, cancels)
	plane.SetStrictPermissions(true)
	engine := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny, AuditRequired: true, ActionEvidence: true, Auditor: policy.NewStoreAuditor(store)})
	plane.SetPolicyEngine(engine)
	if err = plane.ReloadPolicyOverlays(ctx); err != nil {
		t.Fatal(err)
	}
	target := newTarget(t)
	plane.SetConnectorRegistry(target.registry())
	plane.SetConnectorSessionStore(connector.NewRedisConnectorSessionStore(redis, 0))
	kind := "python-langgraph"
	if consumer == "typescript" {
		kind = "typescript-ai-sdk"
	}
	if err = store.UpsertAgent(ctx, &models.Agent{AgentID: "milestone_agent", Name: "milestone_agent", Metadata: map[string]interface{}{"runner_kind": kind, "crash_recovery": models.CrashRecoveryReconcile}}); err != nil {
		t.Fatal(err)
	}
	// Restrict runner tenant and keep Admin, specialist caller and worker authority distinct.
	t.Setenv("RUNNER_TOKEN_PYTHON_LANGGRAPH", fixtureRunner)
	t.Setenv("RUNNER_TENANTS_PYTHON_LANGGRAPH", "default")
	t.Setenv("RUNNER_TOKEN_TYPESCRIPT_AI_SDK", fixtureRunner)
	t.Setenv("RUNNER_TENANTS_TYPESCRIPT_AI_SDK", "default")
	tokens := auth.LoadRunnerTokensFromEnv()
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{fixtureAdmin: {Name: "milestone-operator", Permissions: []string{"admin"}}, fixtureClient: {Name: "milestone-caller", TenantID: "default", Permissions: []string{"read", "write"}}})
	server := httptest.NewServer(auth.MiddlewareWithOpts(provider, nil, tokens, auth.MiddlewareOpts{StrictPermissions: true, Inflight: queue}, plane.Handler()))
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	request(t, server.URL, "GET", "/admin-api/policy-publication", fixtureClient, nil, http.StatusForbidden)
	revision := publish(t, server.URL, nil, false)
	rpc := bridge.NewServer(queue, broker, cancels, nil)
	rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var dispatches atomic.Int32
	unary := bridge.UnaryAuthInterceptor(tokens)
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, in any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		return unary(ctx, in, info, func(ctx context.Context, in any) (any, error) {
			out, err := handler(ctx, in)
			if result, ok := out.(*pb.GetJobResponse); ok && err == nil && result.HasJob {
				dispatches.Add(1)
			}
			return out, err
		})
	}), grpc.StreamInterceptor(bridge.StreamAuthInterceptor(tokens)))
	pb.RegisterRunnerServiceServer(grpcServer, rpc)
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)
	runID := "milestone-" + consumer + "-" + uuid.NewString()
	control := &control{runID: runID, commands: make(chan command), results: make(chan observation, 1)}
	t.Cleanup(func() {
		// A failing native-call assertion must still settle only its owned run
		// before httptest waits for the live MCP handler to finish.
		run, err := store.GetRun(ctx, runID)
		if err == nil && !state.TerminalRunStatus(run.Status) {
			_, _ = plane.CompleteRun(ctx, &state.RunCompletion{TrustedSystem: true, CancelCurrentAttempt: true, RunID: runID, ExpectedIncarnationID: run.IncarnationID, Generation: state.MetadataGeneration(run.Metadata, state.AttemptGenerationKey), Status: models.RunStatusInterrupted})
		}
	})
	controller := httptest.NewServer(http.HandlerFunc(control.serve))
	t.Cleanup(func() { controller.CloseClientConnections(); controller.Close() })
	workerEnv := map[string]string{"RUNNER_TOKEN": fixtureRunner, "RUNKITE_HTTP_URL": server.URL, "RUNKITE_MILESTONE_CONTROL": controller.URL, "PYTHONDONTWRITEBYTECODE": "1", "PYTHONNOUSERSITE": "1"}
	executable := cfg.Python
	args := []string{"-m", "runkite_runner", "--config", cfg.PythonConfig, "--grpc-address", listener.Addr().String(), "--http-address", server.URL}
	directory := filepath.Dir(cfg.PythonConfig)
	if consumer == "typescript" {
		executable = cfg.Node
		args = []string{cfg.TypeScriptCLI, "--framework", "ai-sdk", "--config", cfg.TypeScriptConfig, "--grpc-address", listener.Addr().String(), "--http-address", server.URL}
		directory = filepath.Dir(cfg.TypeScriptConfig)
	}
	startWorker := func() *process {
		owned := launch(t, executable, args, directory, workerEnv)
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("owned %s worker log: %s", consumer, owned.log)
			}
		})
		return owned
	}
	if err := store.UpsertAgentSchema(ctx, &models.AgentSchema{AgentID: "milestone_agent"}); err != nil {
		t.Fatal(err)
	}
	worker := startWorker()
	waitFor(t, "installed worker schema registration: "+consumer, func() bool {
		schema, err := store.GetAgentSchema(ctx, "milestone_agent")
		return err == nil && ((consumer == "typescript" && strings.Contains(worker.log.String(), "Worker ready.")) || (consumer != "typescript" && schema.InputSchema != nil))
	})
	var caller *process
	var nativeReceipt string
	if consumer == "langflow" {
		stateDir := t.TempDir()
		nativeReceipt = filepath.Join(stateDir, "native.json")
		script, err := filepath.Abs("langflow_client.py")
		if err != nil {
			t.Fatal(err)
		}
		caller = launch(t, cfg.LangflowPython, []string{"-B", script}, stateDir, map[string]string{"RUNKITE_MILESTONE_URL": server.URL, "RUNKITE_MILESTONE_KEY": fixtureClient, "RUNKITE_MILESTONE_OPERATION_ID": runID, "RUNKITE_MILESTONE_RECEIPT": nativeReceipt, "LANGFLOW_CONFIG_DIR": stateDir, "LANGFLOW_KNOWLEDGE_BASES_DIR": filepath.Join(stateDir, "knowledge"), "LANGFLOW_DO_NOT_TRACK": "true", "LANGFLOW_LOG_LEVEL": "ERROR", "LANGFLOW_SSRF_ALLOWED_HOSTS": "127.0.0.1", "PYTHONDONTWRITEBYTECODE": "1", "PYTHONNOUSERSITE": "1"})
	} else {
		thread := request(t, server.URL, "POST", "/threads", fixtureClient, map[string]any{}, 200)
		request(t, server.URL, "POST", fmt.Sprintf("/threads/%s/runs", thread["thread_id"]), fixtureClient, map[string]any{"agent_id": "milestone_agent", "run_id": runID, "input": map[string]any{"messages": []any{map[string]any{"role": "user", "content": "qualify the managed connector contract"}}}}, 200)
	}
	step := 0
	call := func(tool string) map[string]any {
		t.Helper()
		select {
		case control.commands <- command{Tool: tool, Arguments: map[string]any{"case": "milestone"}}:
		case <-time.After(30 * time.Second):
			t.Fatalf("worker did not request phase%d: %s", step, worker.log)
		}
		select {
		case result := <-control.results:
			require(t, result.RunID == runID && result.Step == step, "observation escaped run or step")
			step++
			return result.Response
		case <-time.After(20 * time.Second):
			t.Fatalf("worker did not report phase%d: %s", step, worker.log)
		}
		return nil
	}
	denied := call("write")
	denial, _ := denied["transport_error"].(string)
	require(t, strings.Contains(denial, "HTTP 403") && strings.Contains(denial, policy.ReasonPolicyDefaultDeny) && target.count() == 0, "connector denial was not an observed policy refusal before upstream delivery")
	nextRevision := publish(t, server.URL, []string{"write", "hold"}, false)
	require(t, nextRevision != revision, "changed SQL policy retained revision")
	allowed := call("write")
	require(t, allowed["result"] != nil && target.count() == 1, "changed policy was not enforced by installed helper")
	publish(t, server.URL, []string{"write", "hold"}, true)
	pending := call("write")
	require(t, reason(pending) == policy.ReasonMandatoryHITL && target.count() == 1, "mandatory approval reached upstream")
	rows, err := store.SearchPendingActions(ctx, &models.PendingActionSearchRequest{RunID: runID, Limit: 100})
	if err != nil || len(rows) != 1 {
		t.Fatal("pending action missing", err)
	}
	approval := rows[0]
	request(t, server.URL, "POST", "/admin-api/pending-actions/"+approval.ID+"/approve", fixtureAdmin, map[string]any{}, 200)
	// Change the reviewed policy while retaining the exact operation, arguments and generation.
	publish(t, server.URL, []string{"write", "hold", "read"}, true)
	stale := call("write")
	require(t, reason(stale) == policy.ReasonMandatoryHITL && target.count() == 1, "stale approval authorized an external effect")
	old, err := store.GetPendingAction(ctx, approval.ID)
	require(t, err == nil && old.Status == models.PendingStatusApproved, "stale approval was consumed or changed")
	freshPending, err := store.SearchPendingActions(ctx, &models.PendingActionSearchRequest{RunID: runID, Limit: 100})
	require(t, err == nil && len(freshPending) == 2, "changed policy did not produce a separate pending operation")
	publish(t, server.URL, []string{"write", "hold"}, false)
	beforeRotation := call("write")
	require(t, beforeRotation["result"] != nil && target.count() == 2, "pre-rotation credential failed")
	target.rotate()
	plane.SetConnectorRegistry(target.registry())
	rotated := call("write")
	require(t, rotated["result"] != nil && target.count() == 3, "rotated credential did not reach exact fixture endpoint")
	// The upstream has accepted the effect, but intentionally never returns a response.
	select {
	case control.commands <- command{Tool: "hold", Arguments: map[string]any{"case": "milestone"}}:
	case <-time.After(10 * time.Second):
		t.Fatal("hold not requested")
	}
	select {
	case <-target.held:
	case <-time.After(15 * time.Second):
		t.Fatalf("hold not accepted: %s", worker.log)
	}
	run, err := store.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	generation := state.MetadataGeneration(run.Metadata, state.AttemptGenerationKey)
	require(t, generation > 0 && dispatches.Load() == 1 && target.count() == 4, "worker ownership or effect count unexpected")
	worker.stop(t, true)
	incarnation := run.IncarnationID
	if err = queue.Nack(transport.TrustedQueueContext(ctx), runID, incarnation, generation); err != nil {
		t.Fatal(err)
	}
	replacement := startWorker()
	waitFor(t, "conservative replacement recovery", func() bool {
		current, err := store.GetRun(ctx, runID)
		return err == nil && current.Status == models.RunStatusError
	})
	replacement.stop(t, false)
	terminal, err := store.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	recovery := decode[map[string]any](t, terminal.Metadata[state.CrashRecoveryKey])
	require(t, recovery["outcome"] == "unknown" && recovery["disposition"] == "reconciliation_required", "uncertain action was reported as known")
	require(t, dispatches.Load() == 1 && target.count() == 4 && control.next.Load() == 7, "replacement re-executed uncertain work")
	var nativeEvidence map[string]any
	if caller != nil {
		caller.wait(t)
		data, err := os.ReadFile(nativeReceipt)
		if err != nil {
			t.Fatal(err)
		}
		native := decode[map[string]any](t, json.RawMessage(data))
		require(t, native["passed"] == true && native["operation_id"] == runID && native["agent_id"] == "milestone_agent", "native Langflow receipt missing or bound to another operation")
		nativeEvidence = native
		require(t, dispatches.Load() == 1 && target.count() == 4, "Langflow reconnect redispatched uncertain operation")
	}
	// Assert durable connector evidence rather than infer effect accounting from logs.
	actions, err := store.SearchConnectorActions(ctx, &models.ConnectorActionSearchRequest{RunID: runID, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	require(t, len(actions) == 6, "durable connector history incomplete")
	unknown := 0
	for _, action := range actions {
		require(t, action.RunIncarnationID == incarnation && action.Generation == generation && action.AgentID == "milestone_agent", "connector evidence escaped the actual managed attempt")
		if action.Tool == "hold" {
			require(t, action.State == models.ConnectorActionOutcomeUnknown, "held action was reported as a known response")
			unknown++
		}
	}
	require(t, unknown == 1, "uncertain action was not retained exactly once")
	return map[string]any{"consumer": consumer, "passed": true, "run_id": runID, "cases": []string{"denied_connector", "changed_policy", "stale_approval", "rotated_credential", "uncertain_worker_outcome"}, "external_effects": target.count(), "runner_assignments": dispatches.Load(), "connector_actions": len(actions), "generation": generation, "recovery_outcome": recovery["outcome"], "native_langflow": caller != nil, "native_evidence": nativeEvidence}
}
func reason(response map[string]any) string {
	failure, _ := response["error"].(map[string]any)
	data, _ := failure["data"].(map[string]any)
	value, _ := data["reason_code"].(string)
	return value
}
