package credentials

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProviderVerificationConstructorRejectsUntrustedOrMismatchedRegistration(t *testing.T) {
	f := newProviderCheckFixture(t)
	factory := f.binding.Verification.factory
	for _, profile := range []string{"", " leading", "trailing ", "embedded space", "control\n", strings.Repeat("x", 129), "nonascii-é"} {
		if _, err := NewVaultVerification(f.provider, profile, factory); !errors.Is(err, ErrProviderCheckUnavailable) {
			t.Fatalf("invalid profile accepted: %q", profile)
		}
	}
	if _, err := NewVaultVerification(nil, f.profile, factory); !errors.Is(err, ErrProviderCheckUnavailable) {
		t.Fatal("nil provider accepted")
	}
	if _, err := NewVaultVerification(f.provider, f.profile, nil); !errors.Is(err, ErrProviderCheckUnavailable) {
		t.Fatal("nil trusted factory accepted")
	}
	loopback, err := NewVaultProvider(VaultConfig{Address: "http://127.0.0.1:8200", TokenFile: f.file, Mount: "database", Role: "readonly", AllowInsecureLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewVaultVerification(loopback, f.profile, factory); !errors.Is(err, ErrProviderCheckUnavailable) {
		t.Fatal("verification silently inherited the lifecycle insecure exception")
	}
	for _, change := range []string{"different provider pointer", "consumer contract", "TTL contract", "custom provider"} {
		t.Run(change, func(t *testing.T) {
			binding := f.binding
			switch change {
			case "different provider pointer":
				copy := *f.provider
				binding.Provider = &copy
			case "consumer contract":
				binding.ConsumerID = "another-consumer"
			case "TTL contract":
				binding.MaxTTL = 2 * time.Minute
			case "custom provider":
				binding.Provider = healthTrapProvider{}
			}
			if _, err := NewManager(f.store, &Keyring{}, []Binding{binding}, func(context.Context, Owner, string) error { return nil }); !errors.Is(err, ErrUnavailable) {
				t.Fatal("verification registration accepted a different provider contract")
			}
		})
	}
}

func TestProviderVerificationFactoryAndPrivateMaterialFailuresRemainAudited(t *testing.T) {
	for _, failure := range []string{"factory error", "nil client", "nil transport", "nil cleanup", "missing file", "public file", "linked file", "empty file", "header injection"} {
		t.Run(failure, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			original := f.binding.Verification.factory
			switch failure {
			case "factory error":
				f.binding.Verification.factory = func(context.Context) (*http.Client, func(), error) {
					return nil, func() { f.cleanups++ }, errors.New("private destination diagnostics")
				}
			case "nil client":
				f.binding.Verification.factory = func(context.Context) (*http.Client, func(), error) { return nil, func() { f.cleanups++ }, nil }
			case "nil transport":
				f.binding.Verification.factory = func(context.Context) (*http.Client, func(), error) {
					return &http.Client{}, func() { f.cleanups++ }, nil
				}
			case "nil cleanup":
				f.binding.Verification.factory = func(ctx context.Context) (*http.Client, func(), error) {
					client, _, err := original(ctx)
					return client, nil, err
				}
			case "missing file":
				if err := os.Remove(f.file); err != nil {
					t.Fatal(err)
				}
			case "public file":
				if err := os.Chmod(f.file, 0644); err != nil {
					t.Fatal(err)
				}
			case "linked file":
				other := filepath.Join(t.TempDir(), "target")
				if err := os.Rename(f.file, other); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, f.file); err != nil {
					t.Fatal(err)
				}
			case "empty file":
				if err := os.WriteFile(f.file, nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "header injection":
				if err := os.WriteFile(f.file, []byte("synthetic\nheader: injected"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			phases := 0
			receipt, err := f.check(t.Context(), func(context.Context, string, ProviderCheckReceipt) error { phases++; return nil })
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			if phases != 2 || f.calls != 0 || receipt.SelfLookup != "not_checked" || (receipt.ReasonCode != "provider_destination_unavailable" && receipt.ReasonCode != "provider_material_unavailable") {
				t.Fatalf("local failure not recorded safely: %+v phases=%d calls=%d", receipt, phases, f.calls)
			}
		})
	}
}

type providerCheckFailingBody struct{}

func (providerCheckFailingBody) Read([]byte) (int, error) {
	return 0, errors.New("private response diagnostics")
}
func (providerCheckFailingBody) Close() error { return nil }

func TestProviderVerificationRedirectsReadFailuresAndDeadlineAreBounded(t *testing.T) {
	for _, failure := range []string{"redirect", "body read error", "capability oversized", "capability denied", "deadline"} {
		t.Run(failure, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			ctx := t.Context()
			if failure == "deadline" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 30*time.Millisecond)
				defer cancel()
			}
			f.response = func(r *http.Request) (*http.Response, error) {
				if failure == "deadline" {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				if failure == "redirect" {
					return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": []string{"https://another.invalid/collect"}}, Body: io.NopCloser(strings.NewReader("private redirect body"))}, nil
				}
				if failure == "body read error" {
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: providerCheckFailingBody{}}, nil
				}
				if r.Method == http.MethodPost {
					if failure == "capability oversized" {
						return providerCheckResponse(200, strings.Repeat("x", 65537)), nil
					}
					return providerCheckResponse(403, `{"errors":["private capability diagnostics"]}`), nil
				}
				return providerCheckResponse(200, f.responseFor(r)), nil
			}
			receipt, err := f.check(ctx, func(ctx context.Context, phase string, _ ProviderCheckReceipt) error {
				if phase == "result" && ctx.Err() != nil {
					t.Error("bounded result audit inherited expired request")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			wantCalls := 1
			if strings.HasPrefix(failure, "capability") {
				wantCalls = 2
			}
			if f.calls != wantCalls || receipt.Capabilities.Issue != "not_observed" {
				t.Fatalf("check followed, retried or overclaimed: %+v calls=%d", receipt, f.calls)
			}
		})
	}
}

func TestProviderVerificationSelfResponseRejectsAmbiguityAndBoundsExpiry(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	base := `"id":"synthetic-verification-material","type":"service","num_uses":0,`
	for _, tail := range []string{
		`"ttl":-1`, `"ttl":9223372036854775808`, `"ttl":9223372037`, `"ttl":"120"`, `"ttl":null`,
		`"ttl":120,"expire_time":4`, `"ttl":120,"expire_time":"\ud800"`,
	} {
		receipt := &ProviderCheckReceipt{StartedAt: now}
		if providerCheckSelfResponse([]byte(`{"data":{`+base+tail+`}}`), []byte("synthetic-verification-material"), receipt) || receipt.SelfLookup != "malformed" {
			t.Fatalf("malformed TTL/expiry accepted: %s", tail)
		}
	}
	for _, expiry := range []string{`"expire_time":null`, `"expire_time":""`} {
		bound := now.Add(time.Minute)
		receipt := &ProviderCheckReceipt{StartedAt: now, EvidenceExpiresAt: &bound}
		if !providerCheckSelfResponse([]byte(`{"data":{`+base+`"ttl":0,`+expiry+`}}`), []byte("synthetic-verification-material"), receipt) || !receipt.EvidenceExpiresAt.Equal(bound) {
			t.Fatal("zero provider TTL invented an unlimited evidence lifetime")
		}
	}
}
