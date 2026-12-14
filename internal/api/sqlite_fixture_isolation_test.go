package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/models"
	sqlitestore "github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

func TestAPISQLiteFixtureCopiesArePrivateAndIsolated(t *testing.T) {
	ctx := context.Background()
	left, right := newAPISQLiteFixture(t), newAPISQLiteFixture(t)
	if left.path == right.path {
		t.Fatal("fixtures share a database path")
	}
	var lineages []string
	for i, f := range []apiSQLiteFixture{left, right} {
		if err := pristineAPISQLiteSeed(f.store); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(f.path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("fixture permissions=%o", info.Mode().Perm())
		}
		name := []string{"left", "right"}[i]
		if err := f.store.UpsertAgent(ctx, &models.Agent{AgentID: "same-id", Name: name}); err != nil {
			t.Fatal(err)
		}
		if err := f.store.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "same-grant", TenantID: "default", AgentID: "same-id", Connector: name}); err != nil {
			t.Fatal(err)
		}
		snapshot, err := f.store.LoadPolicyOverlaySnapshot(tenant.SystemContext(ctx))
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Head == nil || snapshot.Head.LineageID == "" {
			t.Fatal("first policy mutation lacks a fresh lineage")
		}
		lineages = append(lineages, snapshot.Head.LineageID)
	}
	if lineages[0] == lineages[1] {
		t.Fatal("fixtures share policy identity")
	}
	for i, f := range []apiSQLiteFixture{left, right} {
		agent, err := f.store.GetAgent(ctx, "same-id")
		if err != nil {
			t.Fatal(err)
		}
		if agent.Name != []string{"left", "right"}[i] {
			t.Fatal("agent write leaked between fixtures")
		}
	}
	if err := left.store.DeletePolicyGrant(ctx, "same-grant"); err != nil {
		t.Fatal(err)
	}
	if _, err := right.store.GetPolicyGrant(ctx, "same-grant"); err != nil {
		t.Fatal("left deletion changed right fixture:", err)
	}
	if err := pristineAPISQLiteSeed(newAPISQLiteFixture(t).store); err != nil {
		t.Fatal("seed changed after writes:", err)
	}
}

func TestAPISQLiteFixtureEnforcesForeignKeys(t *testing.T) {
	f := newAPISQLiteFixture(t)
	err := f.store.UpsertAgentSchema(context.Background(), &models.AgentSchema{AgentID: "missing-agent"})
	if err == nil || !strings.Contains(strings.ToUpper(err.Error()), "FOREIGN KEY") {
		t.Fatalf("orphan schema should fail on the actual store connection: %v", err)
	}
}

func TestAPISQLiteSeedRejectsOutstandingWAL(t *testing.T) {
	path := t.TempDir() + "/live.db"
	store, err := sqlitestore.New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := readCheckpointedAPISeed(path); err == nil {
		t.Fatal("accepted a live uncheckpointed seed")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readCheckpointedAPISeed(path); err != nil {
		t.Fatal("closed seed was not checkpointed:", err)
	}
}

func TestAPIColdMemoryStoreStillServesAgents(t *testing.T) {
	store, err := sqlitestore.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertAgent(context.Background(), &models.Agent{AgentID: "cold-memory", Name: "cold-memory"}); err != nil {
		t.Fatal(err)
	}
	server := api.NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	response, err := http.Get(httpServer.URL + "/agents/cold-memory")
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, response, http.StatusOK)
	response.Body.Close()
}

func TestAPISQLiteFixtureParallelCopiesStayIsolated(t *testing.T) {
	const copies = 4
	fixtures := make([]apiSQLiteFixture, copies)
	for i := range fixtures {
		fixtures[i] = newAPISQLiteFixture(t)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	writes := make(chan struct{}, copies)
	results := make(chan error, copies)
	read := make(chan struct{})
	var workers sync.WaitGroup
	for i, fixture := range fixtures {
		workers.Add(1)
		go func() {
			defer workers.Done()
			name := fmt.Sprintf("parallel-%d", i)
			err := fixture.store.UpsertAgent(ctx, &models.Agent{AgentID: "same-parallel-id", Name: name})
			writes <- struct{}{}
			if err != nil {
				results <- err
				return
			}
			select {
			case <-read:
			case <-ctx.Done():
				results <- ctx.Err()
				return
			}
			agent, err := fixture.store.GetAgent(ctx, "same-parallel-id")
			if err == nil && agent.Name != name {
				err = fmt.Errorf("parallel fixture observed another fixture's write")
			}
			results <- err
		}()
	}
	// Goroutines are independent of testing's -parallel admission limit.
	for i := 0; i < copies; i++ {
		select {
		case <-writes:
		case <-ctx.Done():
			cancel()
			workers.Wait()
			t.Fatal("fixture writes did not reach the read barrier:", ctx.Err())
		}
	}
	close(read)
	workers.Wait()
	for i := 0; i < copies; i++ {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}
