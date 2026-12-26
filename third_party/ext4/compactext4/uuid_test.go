package compactext4

import (
	"bytes"
	"io"
	"os"
	"testing"
)

// write makes a small empty writable file system and returns its bytes.
func write(t *testing.T, opts ...Option) []byte {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "fs")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := NewWriter(f, append([]Option{DiskSize(16 << 20), Writable}, opts...)...)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// superblock UUID: offset 1024 + 0x68
func uuidOf(b []byte) []byte { return b[1024+0x68 : 1024+0x78] }

func TestWritableUUIDIsRandomByDefault(t *testing.T) {
	if bytes.Equal(uuidOf(write(t)), uuidOf(write(t))) {
		t.Fatal("two writable file systems got the same UUID")
	}
}

func TestUUIDOptionMakesTheImageReproducible(t *testing.T) {
	u := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	a, b := write(t, UUID(u)), write(t, UUID(u))
	if !bytes.Equal(uuidOf(a), u[:]) {
		t.Fatalf("UUID %x, want %x", uuidOf(a), u)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("same inputs and UUID, different images")
	}
}
