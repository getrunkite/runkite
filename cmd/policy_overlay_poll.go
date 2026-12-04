package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/tenant"
)

// policyOverlayPollInterval is the retry cadence, not a maximum propagation
// delay. Unavailable storage or a failed application can require later ticks.
const policyOverlayPollInterval = 15 * time.Second

// syncPolicyOverlaysIfChanged retains the prior observation on failure. The
// server serializes the complete load/compare/apply operation with Admin reloads
// and compares against its own currently applied snapshot, not this local marker.
func syncPolicyOverlaysIfChanged(ctx context.Context, apiServer *api.Server, previous string) (string, error) {
	fingerprint, changed, err := apiServer.RefreshPolicyOverlays(tenant.SystemContext(ctx))
	if err != nil {
		return previous, err
	}
	if changed {
		slog.Info("policy: overlays reloaded from poll", "fingerprint", fingerprint)
	}
	return fingerprint, nil
}

// runPolicyOverlayPoll keeps each control-plane replica's in-process overlays
// aligned with SQL. The writing replica also reloads in the Admin handlers.
func runPolicyOverlayPoll(ctx context.Context, apiServer *api.Server) {
	ticker := time.NewTicker(policyOverlayPollInterval)
	defer ticker.Stop()
	runPolicyOverlayPollWithTicks(ctx, apiServer, ticker.C)
}

// The first synchronization applies rows rather than merely seeding a marker.
// A supplied tick channel keeps startup/retry tests independent of wall time.
func runPolicyOverlayPollWithTicks(ctx context.Context, apiServer *api.Server, ticks <-chan time.Time) {
	fingerprint := ""
	for {
		if ctx.Err() != nil {
			return
		}
		next, err := syncPolicyOverlaysIfChanged(ctx, apiServer, fingerprint)
		if err != nil {
			slog.Warn("policy: overlay poll failed", "error", err)
		} else {
			fingerprint = next
		}
		select {
		case <-ctx.Done():
			return
		case _, open := <-ticks:
			if !open {
				return
			}
		}
	}
}
