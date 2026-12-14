package api_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	sqlitestore "github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
)

// One pristine, fully migrated seed per test process. String storage prevents
// a fixture from mutating shared bytes. No live database or connection is shared.
var apiSQLiteSeed = sync.OnceValues(buildAPISQLiteSeed)

type apiSQLiteFixture struct {
	store *sqlitestore.SQLiteStore
	path  string
}

func buildAPISQLiteSeed() (string, error) {
	directory, err := os.MkdirTemp("", "runkite-api-seed-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(directory)
	path := filepath.Join(directory, "seed.db")
	store, err := sqlitestore.New(path)
	if err != nil {
		return "", err
	}
	if err := store.Init(context.Background()); err != nil {
		return "", errors.Join(err, store.Close())
	}
	if err := pristineAPISQLiteSeed(store); err != nil {
		return "", errors.Join(err, store.Close())
	}
	if err := store.Close(); err != nil {
		return "", err
	}
	return readCheckpointedAPISeed(path)
}

func pristineAPISQLiteSeed(store *sqlitestore.SQLiteStore) error {
	ctx := tenant.SystemContext(context.Background())
	agents, err := store.CountAgents(ctx)
	if err != nil {
		return err
	}
	threads, err := store.SearchThreads(ctx, &models.ThreadSearchRequest{Limit: 1})
	if err != nil {
		return err
	}
	runs, err := store.SearchRuns(ctx, &models.RunSearchRequest{Limit: 1})
	if err != nil {
		return err
	}
	policy, err := store.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		return err
	}
	if agents != 0 || len(threads) != 0 || len(runs) != 0 ||
		policy.Head != nil || len(policy.Grants) != 0 || len(policy.MandatoryHITLRules) != 0 {
		return fmt.Errorf("API SQLite seed contains application state or policy identity")
	}
	return nil
}

func readCheckpointedAPISeed(path string) (string, error) {
	wal, err := os.Stat(path + "-wal")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err == nil && wal.Size() != 0 {
		return "", fmt.Errorf("API SQLite seed has an uncheckpointed WAL")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", fmt.Errorf("API SQLite seed is empty")
	}
	return string(data), nil
}

func newAPISQLiteFixture(t testing.TB) apiSQLiteFixture {
	t.Helper()
	seed, err := apiSQLiteSeed()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "state.db")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := io.WriteString(file, seed)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	store, err := sqlitestore.New(path)
	if err != nil {
		t.Fatal(err)
	}
	// Registered after TempDir: close the actual store before removing its files.
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	// Exercise production upgrade/idempotency checks on every private copy.
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return apiSQLiteFixture{store: store, path: path}
}
