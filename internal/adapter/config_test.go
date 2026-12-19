//go:build !windows

package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnsafeAndEditedSettings(t *testing.T) {
	const bin = "/opt/Örnek proje/it's here/shelldrift"
	root := t.TempDir()
	dir := filepath.Join(root, ".claude")
	path := filepath.Join(root, Claude.File)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`[]`, `{"hooks":{"PreToolUse":{}}}`, `{"hooks":null}`, `{"hooks":{}}{}`, `{"a":{"x":0,"x":1}}`, `{"hooks":{"PreToolUse":[{}]}}`, strings.Repeat("[", 100)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Claude.Prepare(root, bin, false); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	if _, err := Claude.Prepare(root, bin, false); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p, err := Claude.Prepare(root, bin, false)
	if err != nil || Apply([]Plan{p}) != nil {
		t.Fatal("install failed")
	}
	if !strings.Contains(Claude.command(bin), `it'\''s here`) {
		t.Fatal("quote")
	}
	q, err := Claude.Prepare(root, bin, false)
	if err != nil || len(q.Changes) != 0 {
		t.Fatal("not idempotent")
	}
	modified := strings.Replace(string(p.after), `"timeout": 2`, `"timeout": 42`, 1)
	if err := os.WriteFile(path, []byte(modified), 0600); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, true} {
		if _, err := Claude.Prepare(root, bin, remove); err != errConflict {
			t.Fatal("accepted edited entry")
		}
	}
}

func TestConcurrentEditRollsBack(t *testing.T) {
	root := t.TempDir()
	a, err := Claude.Prepare(root, "/bin/shelldrift", false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Codex.Prepare(root, "/bin/shelldrift", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Dir(b.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if Apply([]Plan{a, b}) == nil {
		t.Fatal("changed concurrent edit")
	}
	if _, err := os.Stat(a.path); !os.IsNotExist(err) {
		t.Fatal("rollback failed")
	}
	if d, err := os.ReadFile(b.path); err != nil || string(d) != "{}" {
		t.Fatal("lost concurrent edit")
	}
}

func TestEmptySettingsSurvive(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, Claude.File)
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, remove := range []bool{false, true} {
		p, err := Claude.Prepare(root, "/bin/shelldrift", remove)
		if err != nil || Apply([]Plan{p}) != nil {
			t.Fatal("cannot edit empty settings")
		}
	}
	if data, err := os.ReadFile(path); err != nil || strings.TrimSpace(string(data)) != "{}" {
		t.Fatal("original settings file lost")
	}
}
