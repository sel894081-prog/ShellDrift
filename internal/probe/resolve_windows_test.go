package probe

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsSearch(t *testing.T) {
	base := t.TempDir()
	a, b := filepath.Join(base, "İlk dizin"), filepath.Join(base, "Other")
	for _, dir := range []string{a, b} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{filepath.Join(a, "NODE.CMD"), filepath.Join(a, "node.exe"), filepath.Join(b, "node.exe")} {
		if err := os.WriteFile(file, []byte("@echo SECRET > executed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ path, ext, want string }{
		{a + ";" + b, ".cmd;.EXE", filepath.Join(a, "node.cmd")},
		{a + ";" + b, ".EXE;.CMD", filepath.Join(a, "node.exe")},
		{"\"" + b + "\";" + a, ".CMD;.EXE", filepath.Join(b, "node.exe")},
		{strings.ToLower(a[:1]) + a[1:], ".EXE", filepath.Join(a, "node.exe")},
	} {
		t.Setenv("Path", tc.path)
		t.Setenv("PATHEXT", tc.ext)
		f, err := Resolve("node", os.Getenv("PATH"))
		if err != nil || !strings.EqualFold(f.Path, tc.want) {
			t.Fatal(f, err)
		}
		got := Inspect("node", os.Getenv("PATH"), base, base)
		if got.State != Untrusted || !got.Valid() || strings.Contains(got.Path, base) {
			t.Fatalf("%+v", got)
		}
	}
	for _, bad := range []string{".", `C:relative`, `\\server\share`, a + `\..\Other`} {
		if _, err := Resolve("node", bad); !errors.Is(err, ErrUnsupported) {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat("executed"); !os.IsNotExist(err) {
		t.Fatal("ran fixture")
	}
}
