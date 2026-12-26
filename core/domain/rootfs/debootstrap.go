// Package rootfs provides rootfs creation functionality for elmos.
// This file contains type definitions for the rootfs package.
package rootfs

import (
	"fmt"
	"os"
	"strings"
)

// Root file system engines.
const (
	// EngineOCI builds the rootfs from a container image (default).
	EngineOCI = "oci"
	// EngineDebootstrap builds the rootfs with debootstrap (needs sudo).
	EngineDebootstrap = "debootstrap"
	// DefaultOCIImage is the image the OCI engine uses by default. Alpine's
	// busybox provides insmod and ip, which the guest /init and the module
	// sync script need; debian:stable-slim ships neither (audit E15).
	DefaultOCIImage = "alpine:3"
)

// CreateOptions contains options for creating a rootfs.
type CreateOptions struct {
	Size   string // Disk image size, e.g., "5G"
	Engine string // EngineOCI (default) or EngineDebootstrap
	Image  string // OCI image reference for EngineOCI
	// NoCheckGPG lets the debootstrap engine run without a Debian keyring,
	// installing packages it has not verified (A3-E5)
	NoCheckGPG bool
	// SourceDateEpoch, when above zero, makes the OCI engine reproducible
	// (SDK-R1): /init gets this time (seconds since 1970, UTC) and the file
	// system a UUID derived from the image reference and this time, so the
	// same pinned image gives the same disk image. Zero keeps the current
	// time and a random UUID.
	SourceDateEpoch int64
}

// debianKeyrings are the usual places of Debian's archive keyring: the
// debian-archive-keyring package on Debian and Ubuntu.
var debianKeyrings = []string{
	"/usr/share/keyrings/debian-archive-keyring.gpg",
}

// debootstrapVerify is debootstrap's signature option: --keyring=PATH with
// a keyring (ELMOS_DEBIAN_KEYRING, when set, is the only one tried), or
// --no-check-gpg when the user asked for it; otherwise an error that says
// how to get one. The mirror is plain HTTP, so without a keyring nothing
// checks what is installed (A3-E5, docs/developer/a3-minors-b-20261225.md).
func debootstrapVerify(noCheckGPG bool) (string, error) {
	candidates := debianKeyrings
	if k := os.Getenv("ELMOS_DEBIAN_KEYRING"); k != "" {
		candidates = []string{k}
	}
	for _, k := range candidates {
		if fi, err := os.Stat(k); err == nil && fi.Mode().IsRegular() {
			return "--keyring=" + k, nil
		}
	}
	if noCheckGPG {
		return "--no-check-gpg", nil
	}
	return "", fmt.Errorf("debootstrap needs Debian's archive keyring to check packages: "+
		"set ELMOS_DEBIAN_KEYRING to debian-archive-keyring.gpg (from the debian-archive-keyring package; tried %s), "+
		"or pass --no-check-gpg to install unverified packages", strings.Join(candidates, ", "))
}
