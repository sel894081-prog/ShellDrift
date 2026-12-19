package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"shelldrift.local/shelldrift/internal/compare"
	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/snapshot"
)

func playpen(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("APPDATA", filepath.Join(os.Getenv("HOME"), "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	parent := t.TempDir()
	dir := filepath.Join(parent, "Türkçe SECRET")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_TOKEN", "SECRET")
	t.Setenv("VIRTUAL_ENV", "SECRET")
	return dir
}

func invoke(t *testing.T, code int, result string, args ...string) report {
	t.Helper()
	var out strings.Builder
	got := cli(append(args, "--json"), &out)
	var r report
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatal(err, out.String())
	}
	if strings.Contains(out.String(), "SECRET") || strings.Contains(out.String(), "\x1b") || strings.Contains(out.String(), os.Getenv("HOME")) {
		t.Fatal("sensitive output")
	}
	if code != got || r.Exit != got || r.Result != result {
		t.Fatalf("expected %s (%d), got %s", result, code, out.String())
	}
	return r
}

func TestCLIWithoutRuntime(t *testing.T) {
	dir := playpen(t)
	t.Setenv("PATH", dir)
	invoke(t, 2, "REFERENCE_MISSING", "check")
	invoke(t, 2, "REFERENCE_INCOMPLETE", "baseline", "--tool", "node")
	invoke(t, 2, "REFERENCE_MISSING", "status")
	for _, args := range [][]string{
		{"baseline", "--refresh", "--remove"}, {"status", "--source", "terminal"},
		{"baseline", "--remove", "--tool", "node"}, {"check", "--tool", "SECRET"},
		{"explain", "../SECRET"}, {"check", "--source", "SECRET"}, {"check", "--strict", "--strict"},
	} {
		invoke(t, 2, "INVALID_ARGUMENT", args...)
	}

	// Seed a known observation. This test does not depend on local installations.
	p, err := snapshot.Discover()
	if err != nil {
		t.Fatal(err)
	}
	s, err := snapshot.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	ref := snapshot.Record{Schema: snapshot.Schema, Scope: p.Scope, PID: 1, Source: "terminal", Time: time.Now().UTC(), Required: "node",
		Tools: []probe.Reading{{Name: "node", State: probe.OK, Path: "/opt/homebrew/bin/node", Target: "/opt/homebrew/Cellar/node/22.4.0/bin/node", FileID: probe.ID("test"), Position: 1, Version: "22.4.0"}}}
	if err := s.Save(ref, false); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "REFERENCE_EXISTS", "baseline")
	invoke(t, 0, "REFERENCE_READY", "status")
	diff := invoke(t, 0, "DIFFERENCES", "check")
	if strings.Join(diff.Unknowns, ",") != "shell_aliases,shell_functions" {
		t.Fatalf("missing shell limitations: %v", diff.Unknowns)
	}
	var text strings.Builder
	if cli([]string{"check"}, &text) != 0 || !strings.Contains(text.String(), "Shell aliases and functions are unknown") {
		t.Fatal(text.String())
	}
	invoke(t, 1, "DIFFERENCES", "check", "--strict")
	invoke(t, 2, "TOOL_NOT_MEASURED", "explain", "python3")
	invoke(t, 2, "REFERENCE_INCOMPLETE", "baseline", "--refresh")
	now, err := s.Read()
	if err != nil || !now.Time.Equal(ref.Time) {
		t.Fatal("reference modified")
	}
	file := "node"
	if runtime.GOOS == "windows" {
		file += ".cmd"
		t.Setenv("PATHEXT", ".EXE;.CMD")
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\necho SECRET > executed"), 0700); err != nil {
		t.Fatal(err)
	}
	r := invoke(t, 2, "INCOMPLETE", "explain", "node", "--strict")
	if r.Rows[0].Current.State != probe.Untrusted {
		t.Fatal("expected path-only measurement")
	}
	var b strings.Builder
	if cli([]string{"check"}, &b) != 2 || strings.Contains(b.String(), "SECRET") || !strings.Contains(b.String(), "PROBE_UNAVAILABLE") {
		t.Fatal(b.String())
	}
	if _, err := os.Stat("executed"); !os.IsNotExist(err) {
		t.Fatal("project executable ran")
	}
	if err := os.Mkdir("sub", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("sub"); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "PROJECT_MISMATCH", "check")
	invoke(t, 2, "PROJECT_MISMATCH", "baseline", "--remove")
	if err := os.Mkdir(".git", 0700); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "REFERENCE_MISSING", "status")
	if err := os.Chdir(".."); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".nvmrc", []byte("SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "REFERENCE_STALE", "check")
	invoke(t, 0, "REFERENCE_REMOVED", "baseline", "--remove")
	invoke(t, 2, "REFERENCE_MISSING", "status")
}

func TestCLIHomebrew(t *testing.T) {
	dir := playpen(t)
	if probe.Inspect("node", "/opt/homebrew/bin", dir, os.Getenv("HOME")).State != probe.OK {
		t.Skip("requires trusted Homebrew Node on macOS")
	}
	t.Setenv("PATH", "/opt/homebrew/bin")
	t.Setenv("NODE_OPTIONS", "--require=SECRET")
	r := invoke(t, 0, "REFERENCE_SAVED", "baseline", "--source", "simulation", "--tool", "node")
	if r.Current.Source != "simulation" || r.Current.Required != "node" {
		t.Fatal(r.Current)
	}
	invoke(t, 0, "MATCH", "check", "--strict")
	invoke(t, 0, "MATCH", "explain", "node")
	if probe.Inspect("node", "/opt/homebrew/opt/node@20/bin", dir, os.Getenv("HOME")).State == probe.OK {
		t.Setenv("PATH", "/opt/homebrew/opt/node@20/bin:/opt/homebrew/bin")
		r = invoke(t, 0, "DIFFERENCES", "check", "--strict")
		if !strings.Contains(r.Rows[0].Findings[0].PossibleCause, "precedes") {
			t.Fatal(r.Rows[0].Findings)
		}
	}
	t.Setenv("PATH", "/opt/homebrew/bin")
	invoke(t, 0, "MATCH", "check")
	invoke(t, 0, "REFERENCE_SAVED", "baseline", "--refresh")
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(base, "ShellDrift", "references-v1", "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(err, files)
	}
	data, err := os.ReadFile(files[0])
	if err != nil || strings.Contains(string(data), "SECRET") || strings.Contains(string(data), dir) {
		t.Fatal("invalid storage")
	}
	if err := os.WriteFile(files[0], []byte("SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "REFERENCE_INVALID", "check")
	invoke(t, 0, "REFERENCE_REMOVED", "baseline", "--remove")
}

func TestIncompleteTakesPriority(t *testing.T) {
	a := probe.Reading{Name: "node", State: probe.OK, Version: "22.0.0"}
	b := probe.Reading{Name: "node", State: probe.Missing}
	c := probe.Reading{Name: "python", State: probe.Timeout}
	for _, order := range [][]compare.Row{
		{compare.Inspect(&a, &b, 0, true), compare.Inspect(nil, &c, 0, false)},
		{compare.Inspect(nil, &c, 0, false), compare.Inspect(&a, &b, 0, true)},
	} {
		var r report
		for _, row := range order {
			r.add(row, true)
		}
		if r.Exit != 2 || r.Result != "INCOMPLETE" {
			t.Fatal(r)
		}
	}
}

func TestProjectCheck(t *testing.T) {
	dir := playpen(t)
	const paths = "/opt/homebrew/bin"
	const node20 = "/opt/homebrew/opt/node@20/bin"
	for _, p := range []string{paths, node20} {
		if probe.Inspect("node", p, dir, os.Getenv("HOME")).State != probe.OK {
			t.Skip("requires Homebrew Node and Node 20")
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", paths)
	write("package.json", `{"engines":{"node":">=22","npm":"^11"},"scripts":{"install":"echo SECRET"}}`)
	invoke(t, 0, "REFERENCE_SAVED", "baseline")
	invoke(t, 0, "MATCH", "check", "--strict")
	t.Setenv("PATH", node20+":"+paths)
	check := invoke(t, 1, "DIFFERENCES", "check", "--strict")
	if len(check.Rows) != 3 || check.Rows[0].CurrentFit != "FAIL" || check.Rows[2].CurrentFit != "FAIL" || !check.Rows[2].Current.Manifest {
		t.Fatal(check.Rows)
	}
	invoke(t, 0, "DIFFERENCES", "explain", "node")
	t.Setenv("PATH", paths)
	invoke(t, 0, "MATCH", "check", "--strict")
	write(".nvmrc", "20")
	invoke(t, 2, "REFERENCE_STALE", "check")
	invoke(t, 0, "REFERENCE_SAVED", "baseline", "--refresh")
	conflict := invoke(t, 2, "INCOMPLETE", "check", "--strict")
	if conflict.Rows[0].CurrentFit != "CONFLICT" {
		t.Fatal(conflict)
	}
	write(".nvmrc", "SECRET=$(touch should_not_exist)")
	invoke(t, 0, "REFERENCE_SAVED", "baseline", "--refresh")
	invoke(t, 2, "INCOMPLETE", "explain", "node", "--strict")
	var out strings.Builder
	if cli([]string{"check"}, &out) != 2 || strings.Contains(out.String(), "SECRET") || !strings.Contains(out.String(), "REQUIREMENT_UNKNOWN") {
		t.Fatal(out.String())
	}
	if _, err := os.Stat("should_not_exist"); !os.IsNotExist(err) {
		t.Fatal("executed .nvmrc")
	}
}

func TestRequiredManagerMissing(t *testing.T) {
	dir := playpen(t)
	if probe.Inspect("node", "/opt/homebrew/bin", dir, os.Getenv("HOME")).State != probe.OK {
		t.Skip("requires Homebrew Node")
	}
	t.Setenv("PATH", "/opt/homebrew/bin")
	if err := os.WriteFile("package.json", []byte(`{"packageManager":"pnpm@10.1.2"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/opt/homebrew/bin/pnpm"); !os.IsNotExist(err) {
		t.Skip("requires pnpm absent on selected PATH")
	}
	invoke(t, 0, "REFERENCE_SAVED", "baseline")
	r := invoke(t, 1, "DIFFERENCES", "check", "--strict")
	if r.Rows[len(r.Rows)-1].Findings[0].ID != "TOOL_NOT_ON_PATH" {
		t.Fatal(r)
	}
}

func TestBrief(t *testing.T) {
	dir := playpen(t)
	t.Setenv("PATH", dir)
	invoke(t, 2, "INVALID_ARGUMENT", "check", "--brief")
	invoke(t, 2, "INVALID_ARGUMENT", "baseline", "--brief")
	var b strings.Builder
	if cli([]string{"check", "--brief"}, &b) != 2 || !strings.Contains(b.String(), "REFERENCE_MISSING") {
		t.Fatal(b.String())
	}
	var r report
	r.Current = &contextInfo{}
	r.Reference = &contextInfo{}
	r.Result = "MATCH"
	a := probe.Reading{Name: "node", State: probe.OK, Version: "26.12.0"}
	missing := probe.Reading{Name: "node", State: probe.Missing}
	r.add(compare.Inspect(&a, &missing, 0, true), true)
	b.Reset()
	if err := r.writeBrief(&b); err != nil || r.Exit != 1 || !strings.Contains(b.String(), "ERROR") || !strings.Contains(b.String(), "shelldrift explain node") {
		t.Fatal(b.String())
	}
}
