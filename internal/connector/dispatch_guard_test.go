package connector

import (
	"context"
	"errors"
	"testing"
)

func TestDispatchGuardChecksAuthorityWithoutValidatingLegacyResponse(t *testing.T) {
	for _, denied := range []bool{false, true} {
		calls := 0
		trace := NewMCPDispatchGuardTrace(func(context.Context) error {
			calls++
			if denied {
				return errors.New("synthetic authority changed")
			}
			return nil
		})
		err := trace.beforeDispatch(t.Context())
		if (denied && !errors.Is(err, ErrMCPDispatchBlocked)) || (!denied && err != nil) || calls != 1 {
			t.Fatalf("dispatch guard failed: denied=%v calls=%d err=%v", denied, calls, err)
		}
		if err := trace.observe([]byte(`{"legacy":"opaque"}`), []byte(`1`), false); err != nil {
			t.Fatal("dispatch-only guard changed legacy response validation", err)
		}
		if observed := trace.Snapshot(); observed.ResponseObserved || observed.ResponseBytes != nil || observed.DispatchStarted == denied {
			t.Fatalf("dispatch-only guard invented response evidence: %+v", observed)
		}
	}
}
