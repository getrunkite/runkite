package vaultverification_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublicSidecarPrivateModeAndProcessOwnership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sanitized.json")
	data := []byte("{\"status\":\"pass\"}\n")
	if writePublicSidecar(path, data) != nil {
		t.Fatal("owned private sidecar could not be written")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("public sidecar did not retain its private mode")
	}
	if known, owned := publicSidecarOwnership(info); known && !owned {
		t.Fatal("public sidecar is not owned by the current process UID")
	}
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != string(data) {
		t.Fatal("the current UID cannot read its complete sanitized sidecar")
	}
	if writePublicSidecar(path, []byte("replacement")) == nil {
		t.Fatal("sidecar silently replaced a previous result")
	}
	actual, err = os.ReadFile(path)
	if err != nil || string(actual) != string(data) {
		t.Fatal("refusing replacement altered the previous sidecar")
	}
}

func TestPublicSidecarDoesNotFollowExistingLink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "owned-target")
	link := filepath.Join(directory, "sanitized.json")
	if os.WriteFile(target, []byte("unchanged-owned-target"), 0600) != nil {
		t.Fatal("could not create synthetic target")
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlink fixture unavailable on this platform")
	}
	if writePublicSidecar(link, []byte("replacement")) == nil {
		t.Fatal("public sidecar followed an existing link")
	}
	actual, err := os.ReadFile(target)
	if err != nil || string(actual) != "unchanged-owned-target" {
		t.Fatal("sidecar changed its link target")
	}
}
