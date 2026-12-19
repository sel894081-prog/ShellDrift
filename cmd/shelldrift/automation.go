package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"shelldrift.local/shelldrift/internal/adapter"
	"shelldrift.local/shelldrift/internal/project"
	"shelldrift.local/shelldrift/internal/snapshot"
)

type integration struct {
	Client    string   `json:"client"`
	File      string   `json:"project_file"`
	Available bool     `json:"on_path"`
	State     string   `json:"configuration"`
	Disabled  bool     `json:"disabled_locally"`
	Events    []string `json:"event_changes,omitempty"`
}
type automationReport struct {
	Command   string        `json:"command"`
	Result    string        `json:"result"`
	Reference string        `json:"reference,omitempty"`
	Clients   []integration `json:"clients,omitempty"`
	Notice    string        `json:"message"`
	Exit      int           `json:"exit_code"`
}

func (r automationReport) write(out io.Writer, structured bool) int {
	if structured {
		if json.NewEncoder(out).Encode(r) != nil {
			return 2
		}
	} else {
		fmt.Fprintln(out, "ShellDrift", version, "|", r.Result)
		if r.Reference != "" {
			fmt.Fprintln(out, "Reference", r.Reference)
		}
		for _, c := range r.Clients {
			fmt.Fprintf(out, "%s  %s  %s  on PATH %t  disabled locally %t\n", c.Client, c.File, c.State, c.Available, c.Disabled)
			if len(c.Events) > 0 {
				fmt.Fprintf(out, "  %s  %s  (current absolute binary, hook %s, timeout 2s, tool matcher ^Bash$)\n", r.Command, strings.Join(c.Events, ", "), c.Client)
			}
		}
		fmt.Fprintln(out, r.Notice)
	}
	return r.Exit
}

func automation(args []string, out io.Writer) int {
	action := args[0]
	args = args[1:]
	structured, apply := false, false
	target := "all"
	valid := true
	if action != "doctor" && len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		target, args = args[0], args[1:]
	} else if action != "doctor" {
		valid = false
	}
	for _, flag := range args {
		switch {
		case flag == "--apply" && !apply && action != "doctor":
			apply = true
		case flag == "--json" && !structured:
			structured = true
		default:
			valid = false
		}
	}
	report := automationReport{Command: action}
	fail := func(reason string) int {
		report.Result = "AUTOMATION_UNAVAILABLE"
		report.Exit = 2
		report.Notice = reason
		return report.write(out, structured)
	}
	clients := adapter.Clients(target)
	if !valid || len(clients) == 0 {
		return fail("Invalid option. Try shelldrift --help.")
	}
	if runtime.GOOS == "windows" && action != "doctor" {
		return fail("Project hook commands require POSIX shell support. Use manual checks on Windows.")
	}
	p, err := snapshot.Discover()
	if err != nil || p.Directory != "." {
		return fail("Run in the project root.")
	}
	home, err := filepath.EvalSymlinks(p.Home)
	if err != nil || home == p.Root || p.Root == filepath.Dir(p.Root) {
		return fail("Choose a project directory other than the home or filesystem root.")
	}
	bin, err := os.Executable()
	if err != nil {
		return fail("Cannot locate the ShellDrift executable.")
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		return fail("Cannot resolve the ShellDrift executable.")
	}
	var plans []adapter.Plan
	changed := false
	problem := ""
	for _, client := range clients {
		_, lookup := exec.LookPath(client.Name)
		plan, err := client.Prepare(p.Root, bin, action == "uninstall")
		c := integration{Client: client.Name, File: client.File, Available: lookup == nil, Disabled: plan.Disabled || os.Getenv("SHELLDRIFT_DISABLE_HOOKS") == "1"}
		if client == adapter.Codex && codexDisabled(p.Root) {
			c.Disabled = true
		}
		switch {
		case err != nil:
			c.State = "REVIEW"
			problem = err.Error()
		case plan.Present == 0:
			c.State = "ABSENT"
		case plan.Present == len(client.Events()):
			c.State = "CONFIGURED"
		default:
			c.State = "PARTIAL"
		}
		if action != "doctor" && err == nil {
			c.Events = plan.Changes
			changed = changed || len(c.Events) > 0
			plans = append(plans, plan)
		}
		report.Clients = append(report.Clients, c)
	}
	if action == "doctor" {
		report.Reference = "UNAVAILABLE"
		if s, err := snapshot.Open(p); err == nil {
			ref, err := s.Read()
			switch {
			case os.IsNotExist(err):
				report.Reference = "MISSING"
			case err != nil:
				report.Reference = "UNREADABLE"
			case ref.Context(p, time.Now()) != nil || !ref.Covers(p):
				report.Reference = "REVIEW"
			default:
				report.Reference = "READY"
			}
		}
		report.Result = "LOCAL_STATUS"
		report.Notice = "Static project settings only. Check /hooks for effective policy, trust and activation."
	} else {
		report.Result = "UNCHANGED"
		report.Notice = "No project hook changes needed."
	}
	if problem != "" {
		return fail(problem)
	}
	if changed {
		report.Result = "PREVIEW"
		report.Notice = "Project files may be tracked and contain the absolute binary path. Use a stable, trusted binary. Repeat with --apply to write."
		if apply {
			if err := adapter.Apply(plans); err != nil {
				return fail(err.Error())
			}
			report.Result = "APPLIED"
			report.Notice = "Changes applied. Start a new session and review /hooks. Manual checks remain available."
			for i := range report.Clients {
				if action == "install" {
					report.Clients[i].State = "CONFIGURED"
				} else {
					report.Clients[i].State = "ABSENT"
				}
			}
		}
	}
	return report.write(out, structured)
}

// Only inspect the local feature switch. Client trust and effective settings
// must be reviewed in the client itself.
func codexDisabled(root string) bool {
	path := filepath.Join(root, ".codex", "config.toml")
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return false
	}
	data, ok := project.ReadFile(path)
	var config struct {
		Features struct {
			Hooks *bool `toml:"hooks"`
		} `toml:"features"`
	}
	return ok && toml.Unmarshal(data, &config) == nil && config.Features.Hooks != nil && !*config.Features.Hooks
}
