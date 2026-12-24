package executor

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A cancelled command gets SIGTERM first, so a program that sets up the
// terminal (QEMU -nographic) can put it back (A3-E9,
// docs/developer/a3-minors-b-20261225.md, R4).
func TestCancelSendsSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX signals")
	}
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	script := "trap 'echo got-term; exit 0' TERM; touch " + ready + "; while :; do sleep 0.05; done"
	out, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	e := &ShellExecutor{Stdout: out, Stderr: out}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx, "sh", "-c", script) }()
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		t.Logf("the cancelled command returned %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the command did not stop")
	}
	got, _ := os.ReadFile(out.Name())
	if !strings.Contains(string(got), "got-term") {
		t.Errorf("the command saw no SIGTERM; output %q", got)
	}
}
