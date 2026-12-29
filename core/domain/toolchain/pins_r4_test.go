package toolchain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NguyenTrongPhuc552003/elmos/core/infra/executor"
)

func bootstrapped(rec *executor.Recorder) bool {
	for _, c := range rec.Calls {
		if strings.HasPrefix(c, "./bootstrap") {
			return true
		}
	}
	return false
}

// R4-2: a crosstool-ng tree off the pin was refused once, then built on the
// next install with only a warning. Now it is refused every time unless
// ELMOS_CTNG_UNPINNED=1 asks for it, and a fresh clone that fails the
// check is removed.
func TestInstallRefusesATreeOffThePin(t *testing.T) {
	for _, tc := range []struct {
		name, head, unpinned string
		built                bool
	}{
		{"existing clone off the pin", "0123456789abcdef0123456789abcdef01234567", "", false},
		{"existing clone off the pin, asked for", "0123456789abcdef0123456789abcdef01234567", "1", true},
		{"existing clone at the pin", ctngCommit, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ELMOS_CTNG_UNPINNED", tc.unpinned)
			rec := executor.NewRecorder()
			m := testManager(t, rec)
			src := filepath.Join(m.Paths().Base, "crosstool-ng-src")
			if err := os.MkdirAll(src, 0o755); err != nil {
				t.Fatal(err)
			}
			rec.Outputs["git -C "+src+" rev-parse HEAD"] = tc.head + "\n"
			err := m.Install(context.Background())
			if bootstrapped(rec) != tc.built {
				t.Fatalf("bootstrap ran %v, want %v (error %v, calls %q)", bootstrapped(rec), tc.built, err, rec.Calls)
			}
			if !tc.built && (err == nil || !strings.Contains(err.Error(), ctngCommit)) {
				t.Fatalf("error %v, want a refusal naming the pin", err)
			}
		})
	}
}

func TestInstallRemovesAFreshCloneOffThePin(t *testing.T) {
	t.Setenv("ELMOS_CTNG_UNPINNED", "")
	rec := executor.NewRecorder()
	m := testManager(t, rec)
	src := filepath.Join(m.Paths().Base, "crosstool-ng-src")
	rec.Outputs["git -C "+src+" rev-parse HEAD"] = "0123456789abcdef0123456789abcdef01234567\n"
	// the recorded clone makes no files: stand in for git
	rec.Outputs["git clone"] = ""
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	m.afterClone = func() { _ = os.MkdirAll(filepath.Join(src, ".git"), 0o755) }
	if err := m.Install(context.Background()); err == nil {
		t.Fatal("a fresh clone off the pin was accepted")
	}
	if bootstrapped(rec) {
		t.Fatal("bootstrap ran on a fresh clone off the pin")
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("the fresh clone is still there (%v): the next install would build it", err)
	}
}

// E5-11: a tree at the pinned commit with local changes or untracked
// files passed the commit check; git status --porcelain must be empty
// too, unless ELMOS_CTNG_UNPINNED=1. Ignored build files (git status does
// not list them) do not count.
func TestInstallRefusesAChangedTreeAtThePin(t *testing.T) {
	for _, tc := range []struct {
		name, status, unpinned string
		statusFails, built     bool
	}{
		{"clean", "", "", false, true},
		{"a changed file", " M scripts/build/cc/gcc.sh\n", "", false, false},
		{"an untracked file", "?? samples/evil/crosstool.config\n", "", false, false},
		{"git status fails", "", "", true, false},
		{"a changed file, asked for", " M scripts/build/cc/gcc.sh\n", "1", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ELMOS_CTNG_UNPINNED", tc.unpinned)
			rec := executor.NewRecorder()
			m := testManager(t, rec)
			src := filepath.Join(m.Paths().Base, "crosstool-ng-src")
			if err := os.MkdirAll(src, 0o755); err != nil {
				t.Fatal(err)
			}
			rec.Outputs["git -C "+src+" rev-parse HEAD"] = ctngCommit + "\n"
			rec.Outputs["git -C "+src+" status --porcelain"] = tc.status
			if tc.statusFails {
				rec.Fail["git -C "+src+" status --porcelain"] = errors.New("not a git repository")
			}
			err := m.Install(context.Background())
			if bootstrapped(rec) != tc.built {
				t.Fatalf("bootstrap ran %v, want %v (error %v, calls %q)", bootstrapped(rec), tc.built, err, rec.Calls)
			}
			if !tc.built && (err == nil || !strings.Contains(err.Error(), "ELMOS_CTNG_UNPINNED")) {
				t.Fatalf("error %v, want a refusal naming ELMOS_CTNG_UNPINNED", err)
			}
			asked := false
			for _, c := range rec.Calls {
				asked = asked || c == "git -C "+src+" status --porcelain"
			}
			if !asked {
				t.Fatalf("git status was not asked: %q", rec.Calls)
			}
		})
	}
}
