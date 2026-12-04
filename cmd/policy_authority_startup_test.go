package main

import (
	"context"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

type fixedPolicyAuthoritySnapshot struct {
	state.Store
	snapshot *models.PolicyOverlaySnapshot
}

func (s *fixedPolicyAuthoritySnapshot) LoadPolicyOverlaySnapshot(context.Context) (*models.PolicyOverlaySnapshot, error) {
	return s.snapshot, nil
}

func TestInitPolicyPreservesSQLAuthorityBeforeServing(t *testing.T) {
	db := newPolicySnapshotStore(t)
	ctx := tenant.SystemContext(t.Context())
	path := writeLangGraphJSON(t, t.TempDir(), `{"graphs":{"echo":"graph.py:graph"},"policy":{"audit":false}}`)
	legacy, _, err := initPolicy(path, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.OverlayAuthority().Mode != "content_only" || legacy.OverlayAuthority().Head != nil {
		t.Fatal("startup invented SQL authority")
	}
	if head, err := db.LoadPolicyPublicationHead(ctx); err != nil || head != nil {
		t.Fatal("startup read bootstrapped history", head, err)
	}
	addPolicySnapshotReview(t, db)
	observed, err := db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := initPolicy(path, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := initPolicy(path, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := first.OverlayAuthority()
	if a.Mode != "sql_publication" || a.Head == nil || a.Head.PublicationID != observed.Head.PublicationID || a.Head.Generation != "1" || first.Revision() == legacy.Revision() || first.Revision() != second.Revision() {
		t.Fatal("startup dropped or randomized durable authority", a)
	}
	// A paired read with recorded metadata but changed rows must stop startup.
	observed.MandatoryHITLRules = nil
	bad, _, err := initPolicy(path, &fixedPolicyAuthoritySnapshot{Store: db, snapshot: observed}, nil)
	if err == nil || bad != nil {
		t.Fatal("drifted initialized snapshot was served", bad, err)
	}
}

func TestSyncPolicyRejectsLateOlderInitializedPublication(t *testing.T) {
	db := newPolicySnapshotStore(t)
	addPolicySnapshotReview(t, db)
	ctx := tenant.SystemContext(t.Context())
	older, err := db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	server, engine := newPolicySnapshotServer(db)
	if err := db.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "later", TenantID: "later", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	marker, err := syncPolicyOverlaysIfChanged(ctx, server, "")
	if err != nil {
		t.Fatal(err)
	}
	revision := engine.Revision()
	if err := server.ApplyPolicyOverlaySnapshot(older); err == nil {
		t.Fatal("late older initialized publication was applied")
	}
	if engine.Revision() != revision {
		t.Fatal("rejected late source mutated active policy")
	}
	if next, err := syncPolicyOverlaysIfChanged(ctx, server, marker); err != nil || next != marker || engine.Revision() != revision {
		t.Fatal("recheck of current source failed", next, err)
	}
}
