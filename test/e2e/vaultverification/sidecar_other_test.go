//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package vaultverification_test

import "os"

// The opted-in provider suite refuses unsupported platforms in TestMain.
func publicSidecarOwnership(os.FileInfo) (bool, bool) { return false, false }
