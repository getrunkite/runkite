package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Keep the probe inside the container even when proxy variables are set.
// Never print readiness bodies, which can contain dependency errors.
func runHealthcheck(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.String("port", "", "HTTP port")
	fs.StringVar(port, "p", "", "HTTP port (shorthand)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "Usage: runkite healthcheck [--port PORT] (default $HTTP_PORT or 2026)")
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}
	n, err := strconv.ParseUint(resolvePort(*port, "HTTP_PORT", "2026"), 10, 16)
	if err != nil || n == 0 {
		fmt.Fprintln(stderr, "healthcheck: HTTP port must be between 1 and 65535")
		return 1
	}

	client := http.Client{
		Timeout:   2 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", n))
	if err != nil {
		fmt.Fprintln(stderr, "healthcheck: no response from local readiness endpoint")
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "healthcheck: local readiness endpoint returned HTTP %d\n", resp.StatusCode)
		return 1
	}
	return 0
}
