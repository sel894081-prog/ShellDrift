//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shelldrift.local/shelldrift/internal/probe"
)

func TestDemo(t *testing.T) {
	root := filepath.Join(t.TempDir(), "geçici klasör")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", root)
	t.Setenv("PATH", "/does-not-exist")
	var out strings.Builder
	if err := demo(&out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	for i, row := range []string{
		"Reference A:B A/demo-node 22.4.0 A REFERENCE",
		"Equal A:B A/demo-node 22.4.0 A MATCH",
		"Reversed B:A B/demo-node 18.2.0 B CHANGED",
		"Restored A:B A/demo-node 22.4.0 A MATCH",
	} {
		if len(lines) <= i+2 || strings.Join(strings.Fields(lines[i+2]), " ") != row {
			t.Fatal(out.String())
		}
	}
	if os.Getenv("PATH") != "/does-not-exist" || strings.Contains(out.String(), root) {
		t.Fatal("PATH changed or temporary path leaked")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatal("workspace not cleaned up", err)
	}
}

func TestIndependentVersionAndFile(t *testing.T) {
	root := t.TempDir()
	// Both files initially report the same version. The first one also
	// acts as a shim: changing the remaining PATH changes its version.
	write := func(id string) string {
		t.Helper()
		dir := filepath.Join(root, id)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		body := `#!/bin/sh
if [ "$1" = "--identity" ]; then
  echo ` + id + `
else
  case "$PATH" in
    *:*/alternate) echo 18.2.0 ;;
    *) echo 22.4.0 ;;
  esac
fi
`
		if err := os.WriteFile(filepath.Join(dir, tool), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	a, b := write("A"), write("B")
	read := func(path, id string) probe.Measurement {
		t.Helper()
		m, got, err := measure(root, path)
		if err != nil || got != id {
			t.Fatal(got, err)
		}
		return m
	}
	ref := read(a, "A")
	if got := probe.Compare(ref, read(b, "B")); got != (probe.Difference{PathChanged: true, FileChanged: true}) {
		t.Fatalf("different files, same version: %+v", got)
	}
	if got := probe.Compare(ref, read(a+":"+filepath.Join(root, "alternate"), "A")); got != (probe.Difference{VersionChanged: true}) {
		t.Fatalf("same shim, different version: %+v", got)
	}
}

func TestRunLimits(t *testing.T) {
	root := t.TempDir()
	t.Setenv("FAKE_SECRET", "not-for-child")
	for _, tc := range []struct {
		name, script string
		want         error
	}{
		{"timeout", "exec /bin/sleep 5", context.DeadlineExceeded},
		{"excessive", "printf '%05000d' 1", errLimit},
		{"empty", ":", errInvalid},
		{"failure", "echo not-for-child >&2; exit 1", errFailed},
		{"environment", `echo "$FAKE_SECRET"`, errInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			timeout := time.Second
			if tc.want == context.DeadlineExceeded {
				timeout = 50 * time.Millisecond
			}
			got, err := run(root, root, timeout, "/bin/sh", "-c", tc.script)
			if got != "" || !errors.Is(err, tc.want) {
				t.Fatalf("output length %d, error %v, want %v", len(got), err, tc.want)
			}
		})
	}
}
