package adapter

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/snapshot"
)

func fixture(t *testing.T) string {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("APPDATA", filepath.Join(os.Getenv("HOME"), "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("SHELLDRIFT_DISABLE_HOOKS", "")
	t.Setenv("PATH", dir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile("node", []byte("#!/bin/sh\n: > executed\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return cwd
}

func reference(t *testing.T) {
	t.Helper()
	p, err := snapshot.Discover()
	if err != nil {
		t.Fatal(err)
	}
	s, err := snapshot.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	ref := snapshot.Record{Schema: snapshot.Schema, Scope: p.Scope, Time: time.Now(), Source: "simulation", PID: 1, Required: "node",
		Tools: []probe.Reading{{Name: "node", State: probe.OK, Path: "/opt/homebrew/bin/node", Target: "/opt/homebrew/Cellar/node/26.12.0/bin/node", FileID: probe.ID("fixture"), Version: "26.12.0", Position: 1}}}
	if err := s.Save(ref, false); err != nil {
		t.Fatal(err)
	}
}

func payload(cwd, event, cmd string, response any) string {
	data, _ := json.Marshal(object{"cwd": cwd, "session_id": "SECRET", "hook_event_name": event, "tool_name": "Bash", "tool_input": object{"command": cmd}, "tool_response": response, "error": "Exit code 127\nzsh: command not found: node\nSECRET"})
	return string(data)
}

func run(c Client, input string) string {
	var out bytes.Buffer
	c.Run(strings.NewReader(input), &out)
	return out.String()
}

func TestHookLifecycle(t *testing.T) {
	cwd := fixture(t)
	start := payload(cwd, "SessionStart", "", nil)
	if got := run(Claude, start); !strings.Contains(got, "baseline") || strings.Contains(got, "SECRET") {
		t.Fatal(got)
	}
	if got := run(Claude, start); got != "" {
		t.Fatal("repeat", got)
	}
	if got := run(Codex, start); !strings.Contains(got, "baseline") {
		t.Fatal("other client suppressed")
	}
	reference(t)
	for _, client := range []Client{Claude, Codex} {
		if run(client, start) != "" {
			t.Fatal("ready reference")
		}
		for _, input := range []string{"{", strings.Repeat(" ", 256<<10) + start, payload(cwd, "PreToolUse", "ls", nil), payload(cwd, "PreToolUse", "shelldrift check", nil), payload(cwd, "PreToolUse", "node test && shelldrift check", nil), payload(cwd, "PreToolUse", "node $(pwd)", nil), payload(filepath.Dir(cwd), "PreToolUse", "node", nil), payload(cwd, "PreToolUse", "python", nil)} {
			if got := run(client, input); got != "" {
				t.Fatal("unexpected", got)
			}
		}
		pre := payload(cwd, "PreToolUse", "node SECRET", nil)
		post := payload(cwd, client.Post, "node SECRET", "Process exited with code 127\nnode: command not found\nSECRET")
		for input, want := range map[string]string{pre: "check --tool node", post: "explain node"} {
			got := run(client, input)
			if !json.Valid([]byte(got)) || !strings.Contains(got, want) || strings.Contains(got, "SECRET") || strings.Contains(got, "26.12") || strings.Contains(got, "decision") || strings.Contains(got, "permissionDecision") {
				t.Fatal(got)
			}
			if got := run(client, input); got != "" {
				t.Fatal("duplicate", got)
			}
		}
	}
	if _, err := os.Stat("executed"); !os.IsNotExist(err) {
		t.Fatal("ran a command")
	}
}

func TestCodexResponses(t *testing.T) {
	for _, tc := range []struct {
		response any
		want     string
	}{
		{"zsh:1: command not found: node", "node"},
		{"Process exited with code 0\nnode: command not found", ""},
		{"node: command not found in docs", ""},
		{"zsh: command not found: node-test", ""},
		{"Process exited with code 1\nassertion failed", ""},
		{object{"exit_code": 0, "output": "node: command not found"}, ""},
		{object{"exit_code": 1, "output": "npm ERR! EBADENGINE"}, "node"},
		{object{"metadata": object{"exit_code": 127}, "output": "command not found: python3"}, "python3"},
		{object{"exitCode": 127, "stderr": "pnpm: not found"}, "pnpm"},
		{nil, ""},
	} {
		raw, _ := json.Marshal(tc.response)
		e := event{Response: raw}
		if got := suspect("npm", e.failure(Codex)); got != tc.want {
			t.Fatalf("%v => %q", tc.response, got)
		}
	}
}

func TestDisabledAndConcurrentHooks(t *testing.T) {
	cwd := fixture(t)
	in := payload(cwd, "SessionStart", "", nil)
	t.Setenv("SHELLDRIFT_DISABLE_HOOKS", "1")
	if got := run(Codex, in); got != "" {
		t.Fatal("not disabled")
	}
	t.Setenv("SHELLDRIFT_DISABLE_HOOKS", "")
	var wg sync.WaitGroup
	results := make(chan string, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- run(Codex, in) }()
	}
	wg.Wait()
	close(results)
	count := 0
	for result := range results {
		if result != "" {
			count++
		}
	}
	if count != 1 {
		t.Fatal("wanted a single notification, got", count)
	}
}

func TestFailureFilters(t *testing.T) {
	cwd := fixture(t)
	reference(t)
	for _, tc := range []struct {
		client      Client
		name        string
		detail      string
		interrupted bool
	}{
		{Claude, "PostToolUseFailure", "Exit code 1\nassertion failed", false},
		{Claude, "PostToolUseFailure", "command not found: node", true},
		{Claude, "PostToolUse", "command not found: node", false},
		{Codex, "PostToolUseFailure", "command not found: node", false},
	} {
		data, _ := json.Marshal(object{"hook_event_name": tc.name, "tool_name": "Bash", "cwd": cwd, "tool_input": object{"command": "node test"}, "error": tc.detail, "is_interrupt": tc.interrupted})
		if got := run(tc.client, string(data)); got != "" {
			t.Fatal(got)
		}
	}
}
