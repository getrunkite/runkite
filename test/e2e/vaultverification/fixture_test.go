package vaultverification_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/getrunkite/runkite/internal/credentials"
)

type fixtureTLS struct {
	directory, host, caFile, certificate, key string
	pool                                      *x509.CertPool
}

var suiteTLS fixtureTLS

func TestMain(m *testing.M) {
	if os.Getenv("RUNKITE_TEST_VAULT_PROVIDER") != "1" {
		os.Exit(m.Run())
	}
	if runtime.GOOS != "linux" {
		fmt.Fprintln(os.Stderr, "live Vault provider qualification requires the isolated Linux runner")
		os.Exit(1)
	}
	host := os.Getenv("RUNKITE_VAULT_TEST_HOST")
	if host == "" {
		host = "vault-qualification"
	}
	if host != "vault-qualification" {
		fmt.Fprintln(os.Stderr, "live Vault qualification requires its owned network alias")
		os.Exit(1)
	}
	var err error
	suiteTLS, err = makeFixtureTLS(host)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not create private qualification TLS material")
		os.Exit(1)
	}
	// The production factory uses ordinary system trust. Set the isolated Linux
	// process trust source before its first x509.SystemCertPool initialization.
	if os.Setenv("SSL_CERT_FILE", suiteTLS.caFile) != nil || os.Setenv("SSL_CERT_DIR", filepath.Join(suiteTLS.directory, "empty-ca")) != nil {
		_ = os.RemoveAll(suiteTLS.directory)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(suiteTLS.directory)
	os.Exit(code)
}

func makeFixtureTLS(host string) (fixtureTLS, error) {
	directory, err := os.MkdirTemp("", "runkite-vault-verification-")
	if err != nil {
		return fixtureTLS{}, err
	}
	failed := true
	defer func() {
		if failed {
			_ = os.RemoveAll(directory)
		}
	}()
	if err := os.Mkdir(filepath.Join(directory, "empty-ca"), 0700); err != nil {
		return fixtureTLS{}, err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fixtureTLS{}, err
	}
	now := time.Now().UTC()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Runkite disposable qualification CA"}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(2 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return fixtureTLS{}, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fixtureTLS{}, err
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(2 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return fixtureTLS{}, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		return fixtureTLS{}, err
	}
	defer clear(keyDER)
	f := fixtureTLS{directory: directory, host: host, caFile: filepath.Join(directory, "ca.pem"), certificate: filepath.Join(directory, "vault.pem"), key: filepath.Join(directory, "vault.key"), pool: x509.NewCertPool()}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	defer clear(keyPEM)
	for path, data := range map[string][]byte{f.caFile: caPEM, f.certificate: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), f.key: keyPEM} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			return fixtureTLS{}, err
		}
	}
	if !f.pool.AppendCertsFromPEM(caPEM) {
		return fixtureTLS{}, fmt.Errorf("invalid fixture CA")
	}
	failed = false
	return f, nil
}

type vaultFixture struct {
	address  string
	port     int
	ip       netip.Addr
	root     string
	client   *http.Client
	auditLog string
	version  string
	mu       sync.Mutex
	secrets  []string
	evidence *qualificationEvidence
}

func startVault(t *testing.T) *vaultFixture {
	return startVaultTLS(t, suiteTLS)
}

func startVaultTLS(t *testing.T, fixture fixtureTLS) *vaultFixture {
	t.Helper()
	if os.Getenv("RUNKITE_TEST_VAULT_PROVIDER") != "1" {
		t.Skip("set RUNKITE_TEST_VAULT_PROVIDER=1 in the isolated Linux runner")
	}
	if fixture.directory == "" {
		t.Fatal("qualification TLS setup unavailable")
	}
	ip := ownedAliasIP(t, fixture.host)
	path, err := exec.LookPath("vault")
	if err != nil {
		t.Fatal("official Vault binary is required in the isolated runner")
	}
	output, err := exec.CommandContext(t.Context(), path, "version").Output()
	if err != nil {
		t.Fatal("could not read qualification Vault version")
	}
	expected := os.Getenv("RUNKITE_VAULT_EXPECTED_VERSION")
	if expected == "" {
		expected = "2.2.2"
	}
	fields := strings.Fields(string(output))
	if len(fields) < 2 || fields[0] != "Vault" || fields[1] != "v"+expected {
		t.Fatal("qualification Vault version does not match the pinned runner contract")
	}
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal("could not reserve fixture listener")
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	directory := t.TempDir()
	config := fmt.Sprintf("disable_mlock = true\nui = false\napi_addr = %q\nstorage \"inmem\" {}\nlistener \"tcp\" {\n address = %q\n cluster_address = \"127.0.0.1:0\"\n tls_cert_file = %q\n tls_key_file = %q\n}\n", fmt.Sprintf("https://%s:%d", fixture.host, port), fmt.Sprintf("0.0.0.0:%d", port), fixture.certificate, fixture.key)
	configPath := filepath.Join(directory, "vault.hcl")
	if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
		t.Fatal("could not write private fixture configuration")
	}
	logFile, err := os.OpenFile(filepath.Join(directory, "vault-private.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		t.Fatal("could not create private fixture log")
	}
	command := exec.Command(path, "server", "-config="+configPath)
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + directory, "TZ=UTC"}
	command.Stdout, command.Stderr = logFile, logFile
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal("could not start owned Vault process")
	}
	done := make(chan struct{})
	go func() { _ = command.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = command.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = command.Process.Kill()
			<-done
		}
		_ = logFile.Close()
	})
	f := &vaultFixture{address: fmt.Sprintf("https://%s:%d", fixture.host, port), port: port, ip: ip, auditLog: filepath.Join(directory, "vault-audit-private.json"), version: expected, client: &http.Client{Transport: &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{RootCAs: fixture.pool}, DisableKeepAlives: true}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	deadline := time.Now().Add(15 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		status, _, err := f.request(t.Context(), http.MethodGet, "sys/health", "", nil)
		if err == nil && status == http.StatusNotImplemented {
			ready = true
			break
		}
		select {
		case <-done:
			t.Fatal("owned Vault process exited before initialization")
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatal("owned Vault TLS listener did not become ready")
	}
	initialized := f.call(t, http.MethodPost, "sys/init", "", map[string]any{"secret_shares": 1, "secret_threshold": 1}, http.StatusOK)
	root, ok := initialized["root_token"].(string)
	keys, keysOK := initialized["keys_base64"].([]any)
	if !ok || root == "" || !keysOK || len(keys) != 1 {
		t.Fatal("owned Vault initialization returned no usable material")
	}
	key, keyOK := keys[0].(string)
	if !keyOK || key == "" {
		t.Fatal("owned Vault initialization returned no unseal share")
	}
	f.root = root
	f.remember(root, key)
	unsealed := f.call(t, http.MethodPost, "sys/unseal", "", map[string]any{"key": key}, http.StatusOK)
	if sealed, ok := unsealed["sealed"].(bool); !ok || sealed {
		t.Fatal("owned Vault did not unseal")
	}
	f.call(t, http.MethodPost, "sys/audit/qualification", root, map[string]any{"type": "file", "options": map[string]string{"file_path": f.auditLog, "mode": "0600"}}, http.StatusNoContent)
	t.Cleanup(func() { f.client.CloseIdleConnections(); f.mu.Lock(); f.root = ""; f.secrets = nil; f.mu.Unlock() })
	return f
}

func ownedAliasIP(t *testing.T, host string) netip.Addr {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addresses) != 1 {
		t.Fatal("qualification alias must resolve to one owned container address")
	}
	ip := addresses[0].Unmap()
	if !ip.Is4() || !ip.IsPrivate() || ip.IsLoopback() {
		t.Fatal("qualification alias must resolve to a private container IPv4 address")
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal("could not inspect owned container interfaces")
	}
	for _, address := range interfaces {
		prefix, err := netip.ParsePrefix(address.String())
		if err == nil && prefix.Addr().Unmap() == ip {
			return ip
		}
	}
	t.Fatal("qualification alias does not identify this container")
	return netip.Addr{}
}

func (f *vaultFixture) remember(values ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets = append(f.secrets, values...)
}

func (f *vaultFixture) request(ctx context.Context, method, path, token string, payload any) (int, map[string]any, error) {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("fixture payload unavailable")
		}
		defer clear(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.address+"/v1/"+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("fixture request unavailable")
	}
	if token != "" {
		req.Header.Set("X-Vault-Token", token)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := f.client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("fixture transport unavailable")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return response.StatusCode, nil, fmt.Errorf("fixture response unavailable")
	}
	defer clear(raw)
	var value map[string]any
	if len(raw) > 0 && json.Unmarshal(raw, &value) != nil {
		return response.StatusCode, nil, fmt.Errorf("fixture response invalid")
	}
	return response.StatusCode, value, nil
}

func (f *vaultFixture) call(t *testing.T, method, path, token string, payload any, status int) map[string]any {
	t.Helper()
	actual, value, err := f.request(t.Context(), method, path, token, payload)
	if err != nil || actual != status {
		t.Fatalf("owned Vault fixture operation failed: expected HTTP %d, observed %d", status, actual)
	}
	return value
}

const inspectionPolicy = `path "auth/token/lookup-self" { capabilities = ["read"] }
path "sys/capabilities-self" { capabilities = ["update"] }
`

func (f *vaultFixture) token(t *testing.T, policy string, uses int, ttl string) string {
	t.Helper()
	name := "qualification-" + uuid.NewString()
	f.call(t, http.MethodPost, "sys/policies/acl/"+name, f.root, map[string]any{"policy": policy}, http.StatusNoContent)
	created := f.call(t, http.MethodPost, "auth/token/create", f.root, map[string]any{"policies": []string{name}, "no_default_policy": true, "type": "service", "num_uses": uses, "ttl": ttl, "explicit_max_ttl": ttl}, http.StatusOK)
	auth, ok := created["auth"].(map[string]any)
	if !ok {
		t.Fatal("owned Vault did not return the synthetic token")
	}
	token, ok := auth["client_token"].(string)
	if !ok || token == "" {
		t.Fatal("owned Vault did not return the synthetic token")
	}
	f.remember(token)
	return token
}

func (f *vaultFixture) auditOffset(t *testing.T) int64 {
	t.Helper()
	info, err := os.Stat(f.auditLog)
	if err != nil {
		t.Fatal("owned Vault audit file unavailable")
	}
	return info.Size()
}

func (f *vaultFixture) auditCounts(t *testing.T, token string, offset int64) map[string]int {
	matched, _ := f.auditEvidence(t, token, offset)
	return matched
}

func (f *vaultFixture) auditEvidence(t *testing.T, token string, offset int64) (map[string]int, map[string]int) {
	t.Helper()
	// Close the exclusive checker window before the harness makes its root-
	// authenticated audit-hash control request. Rejected tokens may have no
	// resolved token identity to hash in their Vault audit entry.
	end := f.auditOffset(t)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
	defer cancel()
	status, result, err := f.request(ctx, http.MethodPost, "sys/audit-hash/qualification", f.root, map[string]string{"input": token})
	if err != nil || status != http.StatusOK {
		t.Fatal("owned Vault audit hash request unavailable")
	}
	data, ok := result["data"].(map[string]any)
	if !ok {
		t.Fatal("owned Vault audit hash unavailable")
	}
	hash, ok := data["hash"].(string)
	if !ok || !strings.HasPrefix(hash, "hmac-sha256:") {
		t.Fatal("owned Vault audit hash invalid")
	}
	file, err := os.Open(f.auditLog)
	if err != nil {
		t.Fatal("owned Vault audit evidence unavailable")
	}
	defer file.Close()
	counts := map[string]int{}
	window := map[string]int{}
	if end < offset || end-offset > 8<<20 {
		t.Fatal("owned Vault audit window exceeds qualification bounds")
	}
	scanner := bufio.NewScanner(io.NewSectionReader(file, offset, end-offset))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		var entry struct {
			Type string `json:"type"`
			Auth struct {
				ClientToken string `json:"client_token"`
			} `json:"auth"`
			Request struct {
				ClientToken string `json:"client_token"`
				Operation   string `json:"operation"`
				Path        string `json:"path"`
			} `json:"request"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) != nil {
			t.Fatal("owned Vault audit record invalid")
		}
		if entry.Type != "request" {
			continue
		}
		name := operationName(entry.Request.Operation, entry.Request.Path)
		window[name]++
		if entry.Auth.ClientToken == hash || entry.Request.ClientToken == hash {
			counts[name]++
		}
	}
	if scanner.Err() != nil {
		t.Fatal("owned Vault audit evidence could not be read")
	}
	return counts, window
}

func operationName(method, path string) string {
	switch {
	case (method == http.MethodGet || method == "read") && path == "auth/token/lookup-self":
		return "self_lookup"
	case (method == http.MethodPost || method == "update") && path == "sys/capabilities-self":
		return "capabilities_self"
	case strings.Contains(path, "/creds/"):
		return "credential_issuance"
	case path == "sys/leases/lookup":
		return "lease_lookup"
	case path == "sys/leases/renew":
		return "lease_renew"
	case path == "sys/leases/revoke":
		return "lease_revoke"
	default:
		return "unexpected"
	}
}

type callObserver struct {
	mu           sync.Mutex
	next         http.RoundTripper
	counts       map[string]int
	token        string
	sameSnapshot bool
	afterFirst   func()
}

func (o *callObserver) RoundTrip(request *http.Request) (*http.Response, error) {
	name := operationName(request.Method, strings.TrimPrefix(request.URL.Path, "/v1/"))
	o.mu.Lock()
	o.counts[name]++
	if request.Header.Get("X-Vault-Token") != o.token {
		o.sameSnapshot = false
	}
	first := o.counts["self_lookup"] == 1 && name == "self_lookup"
	o.mu.Unlock()
	response, err := o.next.RoundTrip(request)
	if first && err == nil && o.afterFirst != nil {
		o.afterFirst()
	}
	return response, err
}

func (o *callObserver) snapshot() (map[string]int, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	counts := map[string]int{}
	for k, v := range o.counts {
		counts[k] = v
	}
	return counts, o.sameSnapshot
}

type caseEvidence struct {
	Name                      string                            `json:"name"`
	Status                    string                            `json:"status"`
	Receipt                   *credentials.ProviderCheckReceipt `json:"receipt,omitempty"`
	TransportCalls            map[string]int                    `json:"transport_calls"`
	VaultRequests             map[string]int                    `json:"vault_requests"`
	VaultAuditCorrelation     string                            `json:"vault_audit_correlation"`
	LifecycleUnchanged        bool                              `json:"lifecycle_unchanged"`
	CapturedSnapshotUnchanged bool                              `json:"captured_snapshot_unchanged"`
	Notes                     []string                          `json:"notes,omitempty"`
}

type qualificationEvidence struct {
	SchemaVersion int             `json:"schema_version"`
	Status        string          `json:"status"`
	StartedAt     time.Time       `json:"started_at"`
	CompletedAt   time.Time       `json:"completed_at"`
	VaultVersion  string          `json:"vault_version"`
	GoVersion     string          `json:"go_version"`
	GOOS          string          `json:"goos"`
	GOARCH        string          `json:"goarch"`
	ProcessUID    int             `json:"process_uid"`
	ProcessGID    int             `json:"process_gid"`
	Topology      string          `json:"topology"`
	NonClaims     []string        `json:"non_claims"`
	Cases         []*caseEvidence `json:"cases"`
}

func (f *vaultFixture) writeEvidence(t *testing.T, evidence *qualificationEvidence) {
	f.writeEvidenceFile(t, evidence, "vault-provider-qualification.json")
}

func (f *vaultFixture) writeEvidenceFile(t *testing.T, evidence *qualificationEvidence, filename string) {
	t.Helper()
	evidence.GoVersion, evidence.GOOS, evidence.GOARCH = runtime.Version(), runtime.GOOS, runtime.GOARCH
	evidence.ProcessUID, evidence.ProcessGID = os.Getuid(), os.Getgid()
	directory := os.Getenv("RUNKITE_VAULT_EVIDENCE_DIR")
	if directory == "" {
		return
	}
	raw, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Error("could not encode sanitized qualification evidence")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, secret := range f.secrets {
		if len(secret) > 6 && bytes.Contains(raw, []byte(secret)) {
			t.Error("qualification evidence redaction failed")
			return
		}
	}
	if os.MkdirAll(directory, 0700) != nil || writePublicSidecar(filepath.Join(directory, filename), append(raw, '\n')) != nil {
		t.Error("could not persist sanitized qualification evidence")
	}
}

// Public means sanitized, not world readable. The host artifact collector must
// run as this same UID. Never replace an existing file or follow a planted link.
func writePublicSidecar(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("sanitized sidecar creation unavailable")
	}
	complete := false
	defer func() {
		_ = file.Close()
		if !complete {
			_ = os.Remove(path)
		}
	}()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return fmt.Errorf("sanitized sidecar private mode not established")
	}
	if known, owned := publicSidecarOwnership(info); known && !owned {
		return fmt.Errorf("sanitized sidecar process ownership not established")
	}
	if n, err := file.Write(data); err != nil || n != len(data) {
		return fmt.Errorf("sanitized sidecar write unavailable")
	}
	if file.Close() != nil {
		return fmt.Errorf("sanitized sidecar completion unavailable")
	}
	complete = true
	return nil
}
