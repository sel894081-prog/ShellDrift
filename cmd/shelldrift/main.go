package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"shelldrift.local/shelldrift/internal/adapter"
	"shelldrift.local/shelldrift/internal/compare"
	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/snapshot"
)

const version = "0.5.0-rc.1"
const help = `ShellDrift — compare local command environments

  shelldrift baseline [--tool NAME] [--refresh | --remove]
  shelldrift status
  shelldrift check [--tool NAME] [--strict] [--brief | --json]
  shelldrift explain NAME [--strict]
  shelldrift install claude|codex|all [--apply] [--json]
  shelldrift uninstall claude|codex|all [--apply] [--json]
  shelldrift doctor [--json]
  shelldrift demo | --version | --help

Project hook changes are previews until --apply. Review trust in /hooks.
Set SHELLDRIFT_DISABLE_HOOKS=1 to silence ShellDrift hooks.
NAME is node, python, python3, git, npm or pnpm. Use --json for machine-readable reports.
Measurements accept --source terminal|claude|codex|simulation (declared, not inferred).
Run baseline from the working terminal and check in the same project directory.
Use the same command runner. Shell aliases and functions are unknown.
Use --tool on baseline to require one command. --refresh replaces the reference.
Exit 0: complete, 1: confirmed strict mismatch, 2: invalid or incomplete.
Project requirements are evaluated against stable numeric versions.
npm and pnpm report local package metadata without running package managers.
Windows preview: use baseline --tool node for a standard Program Files installation.
Windows reports file metadata only. Hook installation and demo require POSIX.`

func main() { os.Exit(cli(os.Args[1:], os.Stdout)) }

type options struct {
	command, source, tool                string
	strict, json, refresh, remove, brief bool
}

func parse(args []string) (options, bool) {
	o := options{source: "unknown"}
	if len(args) == 0 {
		return o, false
	}
	o.command = args[0]
	args = args[1:]
	if o.command == "explain" {
		if len(args) == 0 || !probe.Known(args[0]) {
			return o, false
		}
		o.tool = args[0]
		args = args[1:]
	}
	seen := map[string]bool{}
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		if seen[flag] {
			return o, false
		}
		seen[flag] = true
		switch flag {
		case "--source", "--tool":
			if len(args) == 0 {
				return o, false
			}
			value := args[0]
			args = args[1:]
			if flag == "--source" {
				if !snapshot.SourceOK(value) {
					return o, false
				}
				o.source = value
			} else {
				if !probe.Known(value) || o.command == "explain" {
					return o, false
				}
				o.tool = value
			}
		case "--refresh":
			o.refresh = true
		case "--remove":
			o.remove = true
		case "--strict":
			o.strict = true
		case "--brief":
			o.brief = true
		case "--json":
			o.json = true
		default:
			return o, false
		}
	}
	if o.brief && (o.command != "check" || o.json) {
		return o, false
	}
	switch o.command {
	case "baseline":
		return o, !o.strict && (!o.remove || (!o.refresh && !seen["--source"] && o.tool == ""))
	case "status":
		return o, len(seen) == 0 || len(seen) == 1 && o.json
	case "explain", "check":
		return o, !o.refresh && !o.remove
	default:
		return o, false
	}
}

func cli(args []string, out io.Writer) int {
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, help)
		return 0
	}
	if len(args) == 1 {
		switch args[0] {
		case "--version":
			fmt.Fprintln(out, "ShellDrift", version)
			return 0
		case "demo":
			if runtime.GOOS == "windows" {
				fmt.Fprintln(out, "The shell demo requires a POSIX shell.")
				return 2
			}
			if err := demo(out); err != nil {
				fmt.Fprintln(out, "Experiment failed:", err)
				return 1
			}
			return 0
		}
	}
	switch args[0] {
	case "install", "uninstall", "doctor":
		return automation(args, out)
	case "hook":
		if runtime.GOOS != "windows" && len(args) == 3 && (args[2] == "--shelldrift-v1" || args[2] == "--shelldrift-v1-merge") {
			if clients := adapter.Clients(args[1]); len(clients) == 1 {
				clients[0].Run(os.Stdin, out)
			}
		}
		return 0
	}
	o, ok := parse(args)
	rep := report{Schema: 1, Rows: []compare.Row{}}
	if !ok {
		for _, arg := range args {
			if arg == "--json" {
				o.json = true
			}
		}
		rep.fail("INVALID_ARGUMENT", "Invalid command or option. Try shelldrift --help.")
	} else {
		rep.Command = o.command
		rep.execute(o)
	}
	if ok && o.brief {
		if err := rep.writeBrief(out); err != nil {
			return 2
		}
	} else if err := rep.write(out, o.json); err != nil {
		return 2
	}
	return rep.Exit
}

func (r *report) execute(o options) {
	p, err := snapshot.Discover()
	if err != nil {
		r.fail("PROJECT_UNAVAILABLE", "Cannot identify this project and working directory.")
		return
	}
	store, err := snapshot.Open(p)
	if err != nil {
		r.storageError(err)
		return
	}
	ref, err := store.Read()
	fresh := o.command == "baseline" && !o.refresh && !o.remove
	if os.IsNotExist(err) && !fresh {
		r.fail("REFERENCE_MISSING", "No reference for this project. Run shelldrift baseline in the working terminal.")
		return
	}
	if errors.Is(err, snapshot.ErrInvalid) && o.remove {
		r.remove(store)
		return
	}
	if err != nil && !os.IsNotExist(err) {
		r.storageError(err)
		return
	}
	if err == nil {
		r.Reference = metadata(ref)
		r.Age = int64(time.Since(ref.Time) / time.Second)
		issue := ref.Context(p, time.Now())
		if errors.Is(issue, snapshot.ErrMismatch) {
			r.fail("PROJECT_MISMATCH", "Project, working directory or platform differs. Return to the original directory.")
			return
		}
		if o.remove {
			r.remove(store)
			return
		}
		if issue == nil && !o.refresh && o.command == "check" && o.tool == "" && !ref.Covers(p) {
			r.fail("REFERENCE_STALE", "The automatic tool scope changed. Review and run baseline --refresh in the working terminal.")
			return
		}
		if issue != nil && !o.refresh {
			for i := range ref.Tools {
				r.add(compare.Inspect(&ref.Tools[i], nil, 0, false), false)
			}
			reason := "The reference is older than seven days."
			if ref.Markers != p.Markers {
				reason = "Project marker metadata changed."
			} else if ref.Time.After(time.Now()) {
				reason = "The reference timestamp is in the future."
			}
			r.fail("REFERENCE_STALE", reason+" Review and run baseline --refresh in the working terminal.")
			return
		}
		if fresh {
			r.fail("REFERENCE_EXISTS", "Reference already exists. Use shelldrift baseline --refresh to replace it.")
			return
		}
	}
	if o.command == "status" {
		for i := range ref.Tools {
			row := compare.Inspect(&ref.Tools[i], nil, 0, false)
			row.Assess(p.Requirements.For(row.Name), false)
			r.add(row, false)
		}
		r.Result = "REFERENCE_READY"
		return
	}
	path := os.Getenv("PATH")
	if o.command == "baseline" {
		required := o.tool
		if o.refresh && required == "" {
			required = ref.Required
		}
		now := p.Capture(o.source, required, path, p.Names(required))
		r.Current = metadata(now)
		usable := false
		for i := range now.Tools {
			cur := &now.Tools[i]
			row := compare.Inspect(nil, cur, 0, false)
			row.Assess(p.Requirements.For(row.Name), false)
			r.add(row, false)
			if cur.State == probe.OK {
				usable = true
			}
		}
		if !usable || r.Exit == 2 {
			r.fail("REFERENCE_INCOMPLETE", "Reference not saved. Use a working terminal or select a trusted runtime with --tool NAME.")
			return
		}
		if err := store.Save(now, o.refresh); err != nil {
			r.storageError(err)
			return
		}
		r.Result = "REFERENCE_SAVED"
		return
	}
	var selected []probe.Reading
	var names []string
	for _, v := range ref.Tools {
		if o.tool == "" || v.Name == o.tool {
			selected = append(selected, v)
			names = append(names, v.Name)
		}
	}
	if len(names) == 0 {
		r.fail("TOOL_NOT_MEASURED", "Tool outside reference scope. Review the reference with shelldrift status.")
		return
	}
	now := p.Capture(o.source, ref.Required, path, names)
	r.Current = metadata(now)
	r.Result = "MATCH"
	otherPython := false
	for _, tool := range now.Tools {
		if (tool.Name == "python" || tool.Name == "python3") && tool.State != probe.Missing {
			otherPython = true
		}
	}
	for i := range selected {
		before := &selected[i]
		rank := probe.Position(path, before.Name, before.Path, p.Root, p.Home)
		row := compare.Inspect(before, &now.Tools[i], rank, o.tool != "" || before.Name == ref.Required)
		optionalAlias := otherPython && (before.Name == "python" || before.Name == "python3") && now.Tools[i].State == probe.Missing
		row.Assess(p.Requirements.For(before.Name), optionalAlias)
		r.add(row, o.strict)
	}
}

func (r *report) remove(s snapshot.Store) {
	if err := s.Remove(); err != nil {
		r.storageError(err)
		return
	}
	r.Result = "REFERENCE_REMOVED"
}

func (r *report) storageError(err error) {
	switch {
	case errors.Is(err, snapshot.ErrInvalid):
		r.fail("REFERENCE_INVALID", "Unreadable or incompatible reference. Review it before using baseline --remove and capturing again.")
	case os.IsExist(err):
		r.fail("REFERENCE_EXISTS", "Reference exists. Inspect it with shelldrift status.")
	default:
		r.fail("STORAGE_UNAVAILABLE", "Cannot access private storage outside the project. Check user permissions and storage location.")
	}
}
