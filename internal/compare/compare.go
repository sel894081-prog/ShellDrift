// Package compare classifies two local observations without running commands.
package compare

import (
	"fmt"

	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/project"
)

type Finding struct {
	ID            string `json:"id"`
	Level         string `json:"level"`
	Evidence      string `json:"evidence"`
	PossibleCause string `json:"possible_cause"`
	Suggestion    string `json:"suggestion"`
	Verify        string `json:"verify"`
}

type Row struct {
	Name         string         `json:"name"`
	Reference    *probe.Reading `json:"reference,omitempty"`
	Current      *probe.Reading `json:"current,omitempty"`
	Findings     []Finding      `json:"findings"`
	Level        string         `json:"level"`
	Requirements project.Rules  `json:"requirements,omitempty"`
	ReferenceFit string         `json:"reference_fit,omitempty"`
	CurrentFit   string         `json:"current_fit,omitempty"`
}

func problem(s probe.State) string {
	switch s {
	case probe.Corepack:
		return "Corepack was selected. Its dispatcher may download or select a different package manager."
	case probe.Untrusted:
		return "Version skipped. This location or package wrapper is not recognized."
	case probe.Denied:
		return "Access was denied during resolution or execution."
	case probe.Timeout:
		return "The version query exceeded its time limit."
	case probe.Invalid:
		return "The version output was invalid or exceeded the size limit."
	case probe.Unsupported:
		return "PATH is empty or contains a relative or parent-traversal entry before selection."
	case probe.Unmeasured:
		return "No measurement was taken."
	default:
		return "The runtime could not be inspected."
	}
}

func Incomplete(s probe.State) bool { return s != probe.OK && s != probe.Missing }

// Inspect compares a single command. previousPosition is the reference
// directory's rank in the current search path, or zero if absent.
func Inspect(ref, cur *probe.Reading, previousPosition int, required bool) Row {
	row := Row{Reference: ref, Current: cur, Findings: []Finding{}}
	if cur != nil {
		row.Name = cur.Name
	} else {
		row.Name = ref.Name
	}
	add := func(id, level, evidence, cause, action string) {
		row.Findings = append(row.Findings, Finding{id, level, evidence, cause, action, "Repeat 'explain " + row.Name + "' with the same ShellDrift binary and working directory."})
	}
	for _, side := range []struct {
		label string
		r     *probe.Reading
	}{{"Reference", ref}, {"Current", cur}} {
		if side.r != nil && Incomplete(side.r.State) {
			add("PROBE_UNAVAILABLE", "UNKNOWN", side.label+" measurement incomplete.", problem(side.r.State), "Inspect the command in the same shell. Only use a trusted native runtime.")
			if row.Name == "npm" || row.Name == "pnpm" {
				row.Findings[len(row.Findings)-1].Suggestion = "Check the local package manager selection and packageManager field before invoking the launcher."
			}
			if ref == nil {
				row.Findings[len(row.Findings)-1].Verify = "Retry baseline in the working terminal."
			}
		}
	}
	if ref == nil || cur == nil {
		return row
	}
	if ref.VirtualEnv != cur.VirtualEnv {
		add("VIRTUAL_ENV_MISMATCH", "INFO", "VIRTUAL_ENV presence changed.", "Virtual environment activation may differ.", "Check the active environment and the selected Python executable.")
	}
	if ref.Path != "" && cur.Path != "" {
		switch {
		case ref.Path != cur.Path:
			evidence := "Different command paths were selected."
			if ref.FileID == cur.FileID {
				evidence = "Different paths point to the same recorded file identity."
			}
			cause := "The earlier command may no longer be executable in the reference directory."
			switch {
			case previousPosition == 0:
				cause = "The reference directory is absent from the current PATH."
			case previousPosition > cur.Position:
				cause = fmt.Sprintf("The selected PATH entry at position %d precedes the reference entry at position %d.", cur.Position, previousPosition)
			}
			add("EXECUTABLE_PATH_DIFF", "INFO", evidence, cause, "Check PATH order in the command environment.")
		case ref.FileID != cur.FileID || ref.Target != cur.Target:
			add("EXECUTABLE_PATH_DIFF", "INFO", "The selected path has a different file identity or target.", "The installation or symlink may have changed.", "Verify the active installation and symlink target.")
		}
	}
	if cur.State == probe.Missing && ref.State == probe.OK {
		level := "WARNING"
		if required {
			level = "ERROR"
		}
		cause := "The reference directory is absent from the current PATH."
		if previousPosition > 0 {
			cause = "The reference directory is still on PATH. Check whether the executable moved."
		}
		add("TOOL_NOT_ON_PATH", level, "The reference command was not found on the current PATH.", cause, "Check the original runtime directory before reinstalling anything.")
	}
	if required && cur.State == probe.Missing && ref.State == probe.Missing {
		add("TOOL_NOT_ON_PATH", "UNKNOWN", "Neither PATH resolves the requested command.", "The command may use a different name.", "Check the command name in the working terminal.")
	}
	if ref.State == probe.Missing && cur.State == probe.OK {
		add("TOOL_NOW_AVAILABLE", "INFO", "Only the current PATH resolves this command.", "The search path or installation may have changed.", "Verify whether this tool is needed.")
	}
	if ref.State == probe.OK && cur.State == probe.OK && ref.Version != cur.Version {
		add("RUNTIME_VERSION_MISMATCH", "INFO", "Measured versions differ. Project compatibility has not been evaluated.", "The selected runtime or its version selection may differ.", "Check project requirements before changing code or tools.")
	}
	return row
}
