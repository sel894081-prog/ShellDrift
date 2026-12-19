package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"shelldrift.local/shelldrift/internal/probe"
)

const tool = "demo-node"

// Newly created executables can take longer to start than installed runtimes.
// Only the temporary simulation programs use this budget.
const demoTimeout = 10 * time.Second

type fixture struct{ id, version string }

func demo(out io.Writer) (err error) {
	root, err := os.MkdirTemp("", "shelldrift-")
	if err != nil {
		return errors.New("could not create private workspace")
	}
	defer func() {
		if os.RemoveAll(root) != nil {
			err = errors.New("could not clean up private workspace")
		}
	}()
	if !filepath.IsAbs(root) || strings.ContainsAny(root, ":\n\r") {
		return errors.New("unsupported temporary directory")
	}
	a := fixture{"A", "22.4.0"}
	b := fixture{"B", "18.2.0"}
	for _, p := range []fixture{a, b} {
		dir := filepath.Join(root, p.id)
		// Only fixed, built-in test data is inserted into these scripts.
		script := fmt.Sprintf(`#!/bin/sh
case "$1" in
  --version) echo '%s' ;;
  --identity) echo '%s' ;;
  *) exit 2 ;;
esac
`, p.version, p.id)
		if os.Mkdir(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, tool), []byte(script), 0700) != nil {
			return errors.New("could not create test programs")
		}
	}

	fmt.Fprintln(out, "ShellDrift", version, "| PATH simulation | demo-node")
	fmt.Fprintln(out, "Case         PATH     Selected      Version   Shell ID   Result")
	var ref probe.Measurement
	steps := []struct {
		name          string
		first, second fixture
	}{
		{"Reference", a, b},
		{"Equal", a, b},
		{"Reversed", b, a},
		{"Restored", a, b},
	}
	for i, step := range steps {
		first, second := step.first, step.second
		path := filepath.Join(root, first.id) + ":" + filepath.Join(root, second.id)
		got, id, err := measure(root, path)
		if err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
		if got.Path != filepath.Join(root, first.id, tool) || id != first.id || got.Version != first.version {
			return errors.New("probe, shell and expected fixture disagree")
		}
		result := "REFERENCE"
		if i == 0 {
			ref = got
		} else {
			d := probe.Compare(ref, got)
			changed := first != steps[0].first
			if d.PathChanged != changed || d.FileChanged != changed || d.VersionChanged != changed {
				return errors.New("unexpected difference from reference")
			}
			result = "MATCH"
			if d.VersionChanged {
				result = "CHANGED"
			}
		}
		fmt.Fprintf(out, "%-12s %-8s %-13s %-9s %-10s %s\n", step.name, first.id+":"+second.id,
			filepath.Base(filepath.Dir(got.Path))+"/"+tool, got.Version, id, result)
	}
	fmt.Fprintln(out, "PASS  B wins only when it precedes A on PATH. Restoring A first restores the reference.")
	return nil
}

// measure is private to the demo. Only the two directories created above
// may be searched. Never pass an inherited or user-supplied PATH here.
func measure(root, path string) (probe.Measurement, string, error) {
	f, err := probe.Resolve(tool, path)
	if err != nil {
		return probe.Measurement{}, "", errors.New("could not resolve test program")
	}
	v, err := run(root, path, demoTimeout, f.Path, "--version")
	if err != nil {
		return probe.Measurement{}, "", fmt.Errorf("fixture version: %w", err)
	}
	// The independent shell gets the same cwd and PATH, but never the
	// resolved path. It selects by name and asks the program for its ID.
	raw, err := run(root, path, demoTimeout, "/bin/sh", "-c", "command -v demo-node && demo-node --identity")
	if err != nil {
		return probe.Measurement{}, "", fmt.Errorf("shell identity: %w", err)
	}
	selected, id, ok := strings.Cut(raw, "\n")
	if !ok || selected != f.Path {
		return probe.Measurement{}, "", errors.New("shell path did not match probe")
	}
	return probe.Measurement{File: f, Version: v}, id, nil
}

var errLimit = errors.New("output limit exceeded")
var errFailed = errors.New("test program failed")
var errInvalid = errors.New("invalid test output")

type limitedOutput struct{ strings.Builder }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 4096 {
		return 0, errLimit
	}
	return b.Builder.Write(p)
}

func run(root, path string, timeout time.Duration, executable string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = root
	cmd.Env = []string{"PATH=" + path, "LC_ALL=C"}
	cmd.WaitDelay = 100 * time.Millisecond
	var output limitedOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if errors.Is(err, errLimit) {
		return "", errLimit
	}
	if err != nil {
		return "", errFailed
	}
	value := strings.TrimSuffix(output.String(), "\n")
	if value == "" || strings.ContainsAny(value, "\r\x00") {
		return "", errInvalid
	}
	return value, nil
}
