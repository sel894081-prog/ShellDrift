//go:build !windows

package probe

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	root := t.TempDir()
	bad, good := filepath.Join(root, "blocked"), filepath.Join(root, "çalışma alanı")
	for _, dir := range []string{bad, good} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for dir, mode := range map[string]os.FileMode{bad: 0600, good: 0700} {
		if err := os.WriteFile(filepath.Join(dir, "demo-node"), nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", good)
	for _, tc := range []struct {
		name, tool, path string
		want             error
	}{
		{"missing", "demo-node", root, exec.ErrNotFound},
		{"denied", "demo-node", bad, os.ErrPermission},
		{"fallback", "demo-node", bad + ":" + good, nil},
		{"relative", "demo-node", "relative:" + good, ErrUnsupported},
		{"current directory", "demo-node", ":" + good, ErrUnsupported},
		{"traversal", "../demo-node", good, ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(tc.tool, tc.path)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if err == nil && got.Path != filepath.Join(good, "demo-node") {
				t.Errorf("unexpected selection %s", got.Path)
			}
		})
	}
}

func TestTwoLinksToOneFile(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.WriteFile(target, nil, 0700); err != nil {
		t.Fatal(err)
	}
	link := func(name string) Measurement {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
		f, err := Resolve(name, root)
		if err != nil {
			t.Fatal(err)
		}
		return Measurement{File: f, Version: "22.4.0"}
	}
	if got := Compare(link("one"), link("two")); got != (Difference{PathChanged: true}) {
		t.Fatalf("expected only a path change, got %+v", got)
	}
}
