//go:build !windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"shelldrift.local/shelldrift/internal/adapter"
)

func manage(t *testing.T, want string, args ...string) automationReport {
	t.Helper()
	var out strings.Builder
	code := cli(append(args, "--json"), &out)
	var r automationReport
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil || r.Result != want || r.Exit != code || strings.Contains(out.String(), "SECRET") {
		t.Fatalf("bad result: %s", out.String())
	}
	return r
}

func TestAutomationLifecycle(t *testing.T) {
	dir := playpen(t)
	t.Setenv("PATH", dir)
	t.Setenv("SHELLDRIFT_DISABLE_HOOKS", "")
	invoke(t, 2, "REFERENCE_MISSING", "status")
	manage(t, "PREVIEW", "install", "all")
	if _, err := os.Stat(".claude"); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	for _, folder := range []string{".claude", ".codex"} {
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	claude, codex := adapter.Claude.File, adapter.Codex.File
	other := `{"disableAllHooks":true,"env":{"KEEP":"SECRET"},"x":123456789123456789,"hooks":{"PreToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"keep"}]}]}}`
	write(claude, other)
	write(".codex/config.toml", "[features]\nhooks = false\n")
	write("AGENTS.md", "other")
	write("CLAUDE.md", "other")
	write(codex, `{"hooks":{},"hooks":{}}`)
	manage(t, "AUTOMATION_UNAVAILABLE", "install", "all", "--apply")
	if read(claude) != other {
		t.Fatal("partial edit")
	}
	if err := os.Remove(codex); err != nil {
		t.Fatal(err)
	}
	manage(t, "APPLIED", "install", "all", "--apply")
	first := read(claude)
	if !strings.Contains(first, "123456789123456789") || strings.Count(first, "--shelldrift-v1") != 3 {
		t.Fatal("settings changed")
	}
	manage(t, "UNCHANGED", "install", "all", "--apply")
	r := manage(t, "LOCAL_STATUS", "doctor")
	for _, c := range r.Clients {
		if c.Available || !c.Disabled || c.State != "CONFIGURED" {
			t.Fatalf("bad status %+v", c)
		}
	}
	manage(t, "PREVIEW", "uninstall", "claude")
	if read(claude) != first {
		t.Fatal("changed during preview")
	}
	manage(t, "APPLIED", "uninstall", "claude", "--apply")
	var before, after map[string]any
	if json.Unmarshal([]byte(other), &before) != nil || json.Unmarshal([]byte(read(claude)), &after) != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("other settings changed")
	}
	if !strings.Contains(read(codex), "PostToolUse") {
		t.Fatal("removed wrong hook")
	}
	manage(t, "APPLIED", "uninstall", "all", "--apply")
	manage(t, "UNCHANGED", "uninstall", "all", "--apply")
	if _, err := os.Stat(codex); !os.IsNotExist(err) {
		t.Fatal("generated hooks remained")
	}
	if read("AGENTS.md") != "other" || read("CLAUDE.md") != "other" {
		t.Fatal("instructions overwritten")
	}
	invoke(t, 2, "REFERENCE_MISSING", "check")
	for _, args := range [][]string{{"install"}, {"doctor", "--apply"}, {"uninstall", "unknown"}, {"install", "all", "--apply", "--apply"}} {
		manage(t, "AUTOMATION_UNAVAILABLE", args...)
	}
	if err := os.Mkdir("sub", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	manage(t, "AUTOMATION_UNAVAILABLE", "install", "all", "--apply")
}
