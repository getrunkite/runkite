package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func healthcheckServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Port()
}

func TestHealthcheckLocalReadiness(t *testing.T) {
	port := healthcheckServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.RequestURI != "/readyz" || !strings.HasPrefix(r.Host, "127.0.0.1:") {
			t.Error("expected GET /readyz on loopback")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	t.Setenv("HTTP_PORT", port)
	var output bytes.Buffer
	if code := runHealthcheck(nil, &output); code != 0 || output.Len() != 0 {
		t.Fatalf("HTTP_PORT probe returned %d, %q", code, output.String())
	}
	t.Setenv("HTTP_PORT", "invalid")
	if code := runHealthcheck([]string{"--port", port}, &output); code != 0 || output.Len() != 0 {
		t.Fatalf("port override returned %d, %q", code, output.String())
	}
}

func TestHealthcheckRejectsFailureAndRedirect(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusFound, http.StatusNoContent} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			port := healthcheckServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/readyz" {
					t.Error("followed redirect")
					return
				}
				w.Header().Set("Location", "/elsewhere")
				w.WriteHeader(status)
				_, _ = w.Write([]byte("private dependency details"))
			})
			var output bytes.Buffer
			code := runHealthcheck([]string{"-p", port}, &output)
			if code != 1 || !strings.Contains(output.String(), "HTTP") || strings.Contains(output.String(), "private") {
				t.Fatalf("unexpected failure response %d, %q", code, output.String())
			}
		})
	}
}

func TestHealthcheckTimesOut(t *testing.T) {
	port := healthcheckServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("probe did not cancel slow request")
		}
	})
	var output bytes.Buffer
	if code := runHealthcheck([]string{"--port", port}, &output); code != 1 || output.Len() == 0 {
		t.Fatalf("slow response returned %d, %q", code, output.String())
	}
}

func TestHealthcheckUsage(t *testing.T) {
	t.Setenv("HTTP_PORT", "private.invalid")
	for _, args := range [][]string{nil, {"--port", "0"}, {"--port", "65536"}, {"--port", "2026@private.invalid"}, {"private"}, {"--private"}} {
		var output bytes.Buffer
		if code := runHealthcheck(args, &output); code != 1 || output.Len() == 0 || strings.Contains(output.String(), "private") {
			t.Errorf("invalid arguments returned %d, %q", code, output.String())
		}
	}
	var help bytes.Buffer
	if code := runHealthcheck([]string{"--help"}, &help); code != 0 || !strings.Contains(help.String(), "--port") {
		t.Errorf("help returned %d, %q", code, help.String())
	}
}
