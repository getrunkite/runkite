package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

type recoveryBootstrapFailure struct{ state.Store }

func (s recoveryBootstrapFailure) UpsertAgent(context.Context, *models.Agent) error {
	return errors.New("synthetic agent write unavailable")
}
func TestCrashRecoveryBootstrapAndStartupValidation(t *testing.T) {
	ctx := context.Background()
	store := newCronTestStore(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "one.json")
	write := func(path, mode string) {
		t.Helper()
		field := ""
		if mode != "" {
			field = `,"crash_recovery":{"a":"` + mode + `"}`
		}
		if err := os.WriteFile(path, []byte(`{"graphs":{"a":"agent.py:graph"}`+field+`}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(p, "reconcile")
	if err := bootstrapAgents(store, p); err != nil {
		t.Fatal(err)
	}
	a, err := store.GetAgent(ctx, "a")
	if err != nil || a.Metadata["crash_recovery"] != "reconcile" {
		t.Fatal(a, err)
	}
	v := a.Version
	if err := bootstrapAgents(store, p); err != nil {
		t.Fatal(err)
	}
	a, _ = store.GetAgent(ctx, "a")
	if a.Version != v {
		t.Fatal("restart changed identical recovery configuration")
	}
	if err := bootstrapAgents(recoveryBootstrapFailure{store}, p); err == nil {
		t.Fatal("startup accepted a failed trusted policy write")
	}
	write(filepath.Join(dir, "two.json"), "")
	if _, _, err := loadPoolRunnerTokens(dir); err == nil {
		t.Fatal("startup accepted conflicting recovery policies")
	}
	write(filepath.Join(dir, "two.json"), "reconcile")
	if _, _, err := loadPoolRunnerTokens(dir); err != nil {
		t.Fatal(err)
	}
	write(p, "typo")
	if _, _, err := loadPoolRunnerTokens(p); err == nil {
		t.Fatal("startup accepted unsupported policy")
	}
	write(p, "")
	if err := bootstrapAgents(store, p); err != nil {
		t.Fatal(err)
	}
	a, _ = store.GetAgent(ctx, "a")
	if _, present := a.Metadata["crash_recovery"]; present {
		t.Fatal("explicit config removal left stale policy metadata")
	}
	for _, unavailable := range []string{filepath.Join(t.TempDir(), "missing.json"), t.TempDir()} {
		if _, _, err := loadPoolRunnerTokens(unavailable); err == nil {
			t.Fatal("startup accepted an unavailable explicit policy config")
		}
		if err := bootstrapAgents(store, unavailable); err == nil {
			t.Fatal("bootstrap accepted an unavailable explicit policy config")
		}
	}
}
