package probe

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPackageManifest(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "bin", "pnpm.cjs")
	if err := os.WriteFile(entry, []byte("NEVER EXECUTE"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body string
		want State
	}{
		{`{"name":"pnpm","version":"9.2.1","bin":{"pnpm":"bin/pnpm.cjs"}}`, OK},
		{`{"name":"other","version":"9.2.1","bin":{"pnpm":"bin/pnpm.cjs"}}`, Invalid},
		{`{"name":"pnpm","version":"SECRET","bin":{"pnpm":"bin/pnpm.cjs"}}`, Invalid},
		{`{"name":"pnpm","version":"9.2.1","bin":{"pnpm":"bin/other"}}`, Invalid},
	} {
		if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		v, state := readPackage("pnpm", entry, t.TempDir())
		if state != tc.want || state == OK && v != "9.2.1" || state != OK && v != "" {
			t.Fatalf("%q: %s", v, state)
		}
	}
	if _, s := readPackage("pnpm", entry, root); s != Untrusted {
		t.Fatal(s)
	}
	if _, s := packageVersion("pnpm", "/opt/homebrew/bin/pnpm", "/opt/homebrew/lib/node_modules/corepack/dist/pnpm.js", root); s != Corepack {
		t.Fatal(s)
	}
}

func TestNoProjectExecutables(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"pnpm", "npm", "git"} {
		file := name
		if runtime.GOOS == "windows" {
			file += ".cmd"
			t.Setenv("PATHEXT", ".EXE;.CMD")
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("#!/bin/sh\nexit 9\n"), 0700); err != nil {
			t.Fatal(err)
		}
		got := Inspect(name, dir, dir, dir)
		if !got.Valid() || got.State != Untrusted || got.Manifest || got.VirtualEnv {
			t.Fatal(got)
		}
	}
}
