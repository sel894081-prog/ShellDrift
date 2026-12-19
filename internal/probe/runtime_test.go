//go:build !windows

package probe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVersionQuery(t *testing.T) {
	t.Setenv("NODE_OPTIONS", "SECRET")
	for _, test := range []struct {
		name, script, version string
		state                 State
	}{
		{"node", `test -z "$NODE_OPTIONS" && echo v22.1.0`, "22.1.0", OK},
		{"python3", "echo Python 3.13.1", "3.13.1", OK},
		{"python", "echo v22.0.0", "", Invalid},
		{"python3", "echo Python 3.13.1; echo SECRET", "", Invalid},
		{"node", "echo SECRET >&2; exit 1", "", Failed},
		{"node", "printf '%0200d' 1", "", Invalid},
		{"node", "exec /bin/sleep 4", "", Timeout},
	} {
		timeout := time.Second
		if test.state == Timeout {
			timeout = 40 * time.Millisecond
		}
		v, state := query(test.name, "/bin/sh", []string{"-c", test.script}, timeout)
		if v != test.version || state != test.state {
			t.Fatalf("version %q, state %s, want %s", v, state, test.state)
		}
	}
}

func TestUntrustedNeverExecutes(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "SECRET")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "executed")
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte("#!/bin/sh\necho SECRET > '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/bin/sh", filepath.Join(dir, "python")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIRTUAL_ENV", "SECRET")
	for _, name := range []string{"node", "python"} {
		r := Inspect(name, dir, root, root)
		if r.State != Untrusted || !r.Valid() || strings.Contains(r.Path+r.Target, "SECRET") || r.VirtualEnv != (name == "python") {
			t.Fatalf("%+v", r)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("untrusted file was executed")
	}
	if r := Inspect("python3", dir, root, root); r.State != Missing || !r.Valid() {
		t.Fatal(r)
	}
	if r := Inspect("node", ".:"+dir, root, root); r.State != Unsupported || !r.Valid() {
		t.Fatal(r)
	}
}

func TestCorepackNotInvoked(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "node_modules", "corepack", "dist")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "pnpm.js")
	marker := filepath.Join(base, "executed")
	if err := os.WriteFile(target, []byte("#!/bin/sh\n: > '"+marker+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(base, "pnpm")); err != nil {
		t.Fatal(err)
	}
	got := Inspect("pnpm", base, t.TempDir(), base)
	if got.State != Corepack || got.Version != "" || !got.Valid() {
		t.Fatal(got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("dispatcher ran")
	}
}
