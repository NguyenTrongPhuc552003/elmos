package demo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// release serves files under /<repo>/releases/download/<tag>/ and counts requests.
func release(t *testing.T, files map[string][]byte, sums string) (*httptest.Server, *int) {
	t.Helper()
	n := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*n++
		name := filepath.Base(r.URL.Path)
		if name == "SHA256SUMS" {
			fmt.Fprint(w, sums)
			return
		}
		b, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, n
}

func TestReleaseVerifiesAndCaches(t *testing.T) {
	files := map[string][]byte{"Image.gz": []byte("kernel"), "rootfs.ext4.gz": []byte("rootfs")}
	sums := sum(files["Image.gz"]) + "  Image.gz\n" + sum(files["rootfs.ext4.gz"]) + "  rootfs.ext4.gz\n"
	srv, n := release(t, files, sums)
	f := &Fetcher{Client: srv.Client(), CacheDir: t.TempDir(), Base: srv.URL}

	dir, err := f.Release(context.Background(), "elmos", "demo-x", sum([]byte(sums)))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "Image.gz")); string(b) != "kernel" {
		t.Fatalf("Image.gz = %q", b)
	}
	first := *n
	if _, err := f.Release(context.Background(), "elmos", "demo-x", sum([]byte(sums))); err != nil {
		t.Fatal(err)
	}
	if *n != first+1 { // only SHA256SUMS again
		t.Fatalf("second run made %d requests, want 1", *n-first)
	}
}

func TestReleaseFallsBackToMirror(t *testing.T) {
	files := map[string][]byte{"Image.gz": []byte("kernel")}
	sums := sum(files["Image.gz"]) + "  Image.gz\n"
	srv, _ := release(t, files, sums)
	missing := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(missing.Close)
	f := &Fetcher{Client: srv.Client(), CacheDir: t.TempDir(), Base: missing.URL, Mirrors: []string{srv.URL}}
	dir, err := f.Release(context.Background(), "elmos", "demo-x", sum([]byte(sums)))
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "Image.gz")); string(b) != "kernel" {
		t.Fatalf("Image.gz = %q", b)
	}
}

func TestReleaseRejectsWrongHash(t *testing.T) {
	files := map[string][]byte{"Image.gz": []byte("tampered")}
	sums := sum([]byte("kernel")) + "  Image.gz\n"
	srv, _ := release(t, files, sums)
	f := &Fetcher{Client: srv.Client(), CacheDir: t.TempDir(), Base: srv.URL}
	_, err := f.Release(context.Background(), "elmos", "demo-x", sum([]byte(sums)))
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("err = %v, want a hash mismatch", err)
	}
	if _, statErr := os.Stat(filepath.Join(f.CacheDir, "elmos", "demo-x", "Image.gz")); !os.IsNotExist(statErr) {
		t.Fatal("tampered file kept in the cache")
	}
}

// D1 of docs/developer/demo-pins-20261221.md: a SHA256SUMS that is not
// the pinned one is refused before any other file is fetched.
func TestReleaseRefusesUnpinnedSums(t *testing.T) {
	files := map[string][]byte{"Image.gz": []byte("other kernel")}
	sums := sum(files["Image.gz"]) + "  Image.gz\n"
	srv, n := release(t, files, sums)
	f := &Fetcher{Client: srv.Client(), CacheDir: t.TempDir(), Base: srv.URL}
	pin := sum([]byte("the list this binary was built for"))
	_, err := f.Release(context.Background(), "elmos", "demo-x", pin)
	if err == nil || !strings.Contains(err.Error(), pin) {
		t.Fatalf("err = %v, want a refusal naming the pin", err)
	}
	if *n != 1 {
		t.Fatalf("%d requests, want only SHA256SUMS", *n)
	}
	if _, statErr := os.Stat(filepath.Join(f.CacheDir, "elmos", "demo-x", "SHA256SUMS")); !os.IsNotExist(statErr) {
		t.Fatal("unpinned SHA256SUMS kept in the cache")
	}
}

// D3: the pins compiled in are SHA-256 digests.
func TestPinnedSumsAreSHA256(t *testing.T) {
	for name, p := range map[string]string{"LinuxSums": LinuxSums, "HavenSums": HavenSums} {
		if b, err := hex.DecodeString(p); err != nil || len(b) != sha256.Size {
			t.Errorf("%s = %q is not a SHA-256", name, p)
		}
	}
}

func TestReleaseRejectsUnsafeNames(t *testing.T) {
	sums := sum([]byte("x")) + "  ../escape\n"
	srv, _ := release(t, nil, sums)
	f := &Fetcher{Client: srv.Client(), CacheDir: t.TempDir(), Base: srv.URL}
	if _, err := f.Release(context.Background(), "elmos", "demo-x", sum([]byte(sums))); err == nil {
		t.Fatal("path traversal in SHA256SUMS accepted")
	}
}

func TestUntarRefusesEscape(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	zw.Close()
	dir := t.TempDir()
	src := filepath.Join(dir, "a.tar.gz")
	os.WriteFile(src, buf.Bytes(), 0o644)
	if err := Untar(src, filepath.Join(dir, "out")); err == nil {
		t.Fatal("archive escaping its directory accepted")
	}
}

func TestLinuxArgsUseShippedDTB(t *testing.T) {
	dir := t.TempDir()
	if strings.Contains(strings.Join(LinuxArgs(dir), " "), "-dtb") {
		t.Fatal("-dtb without a shipped device tree")
	}
	os.WriteFile(filepath.Join(dir, "virt-kdal.dtb"), []byte("x"), 0o644)
	if !strings.Contains(strings.Join(LinuxArgs(dir), " "), "-dtb "+filepath.Join(dir, "virt-kdal.dtb")) {
		t.Fatal("shipped device tree not used")
	}
}

func TestLinuxArgsKeepCacheClean(t *testing.T) {
	c := filepath.Join(string(os.PathSeparator), "c")
	args := strings.Join(linuxArgs(c, "linux"), " ")
	for _, want := range []string{"-kernel " + filepath.Join(c, "Image"),
		"file=" + filepath.Join(c, "rootfs.ext4") + ",format=raw", "-snapshot",
		"path=" + filepath.Join(c, "modules"), "readonly=on", "mount_tag=modules_mount"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args lack %q: %s", want, args)
		}
	}
}

// QEMU's Windows builds have no virtio-9p: the demo boots without the
// modules share there instead of failing at -fsdev (docs/developer/first-boot.md, F3).
func TestLinuxArgsWithoutNinePOnWindows(t *testing.T) {
	args := strings.Join(linuxArgs(t.TempDir(), "windows"), " ")
	if strings.Contains(args, "-fsdev") || strings.Contains(args, "virtio-9p") {
		t.Fatalf("9p on Windows: %s", args)
	}
	if !strings.Contains(args, "-kernel") || !strings.Contains(args, "-snapshot") {
		t.Fatalf("boot arguments lost: %s", args)
	}
	if ModulesShared("windows") || !ModulesShared("darwin") || !ModulesShared("linux") {
		t.Fatal("ModulesShared per host")
	}
}

// A comma in the cache path is doubled inside QEMU's option strings; a
// space stays as it is (P1 of docs/developer/paths-20261219.md).
func TestLinuxArgsEscapeCommas(t *testing.T) {
	c := filepath.Join(string(os.PathSeparator), "w", "a,b c")
	esc := filepath.Join(string(os.PathSeparator), "w", "a,,b c")
	args := linuxArgs(c, "linux")
	joined := strings.Join(args, "\n")
	for _, want := range []string{"file=" + filepath.Join(esc, "rootfs.ext4") + ",format=raw",
		"path=" + filepath.Join(esc, "modules") + ",security_model=none"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args lack %q:\n%s", want, joined)
		}
	}
	if !strings.Contains(joined, "-kernel\n"+filepath.Join(c, "Image")) {
		t.Fatalf("-kernel is its own argument and keeps the path as it is:\n%s", joined)
	}
}
