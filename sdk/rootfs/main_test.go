package main

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"
)

func TestPinnedRequiresADigest(t *testing.T) {
	d := "sha256:" + strings.Repeat("d", 64)
	for ref, ok := range map[string]bool{
		"alpine:3.25.1@" + d:            true,
		"docker.io/library/alpine@" + d: true,
		"alpine:3":                      false,
		"alpine:3.25.1":                 false,
		"alpine@sha256:abc":             false,
	} {
		if _, err := pinned(ref); (err == nil) != ok {
			t.Errorf("pinned(%q) error %v, want ok=%v", ref, err, ok)
		}
	}
	if got, _ := pinned("alpine:3.25.1@" + d); got != d {
		t.Errorf("digest %q, want %q", got, d)
	}
}

func tarWith(files map[string]string) *bytes.Reader {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	return bytes.NewReader(buf.Bytes())
}

func TestReleaseReadsAlpineRelease(t *testing.T) {
	rel, pretty, err := release(tarWith(map[string]string{
		"etc/alpine-release": "3.25.1\n",
		"etc/os-release":     "NAME=\"Alpine Linux\"\nPRETTY_NAME=\"Alpine Linux v3.25\"\n",
	}))
	if err != nil || rel != "3.25.1" || pretty != "Alpine Linux v3.25" {
		t.Fatalf("release %q %q %v", rel, pretty, err)
	}
	if _, _, err := release(tarWith(map[string]string{"etc/hostname": "x"})); err == nil {
		t.Fatal("an image without /etc/alpine-release was accepted")
	}
}

// Alpine's /etc/os-release is a symlink to ../usr/lib/os-release
func TestReleaseFollowsTheOSReleaseLink(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "etc/os-release", Typeflag: tar.TypeSymlink, Linkname: "../usr/lib/os-release"})
	body := "PRETTY_NAME=\"Alpine Linux v3.25\"\n"
	_ = tw.WriteHeader(&tar.Header{Name: "usr/lib/os-release", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(body))
	_ = tw.WriteHeader(&tar.Header{Name: "etc/alpine-release", Mode: 0o644, Size: 7, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("3.25.1\n"))
	_ = tw.Close()
	rel, pretty, err := release(bytes.NewReader(buf.Bytes()))
	if err != nil || rel != "3.25.1" || pretty != "Alpine Linux v3.25" {
		t.Fatalf("release %q %q %v", rel, pretty, err)
	}
}
