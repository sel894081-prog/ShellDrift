package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"shelldrift.local/shelldrift/internal/compare"
	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/snapshot"
)

type contextInfo struct {
	snapshot.Scope
	Method   string    `json:"method"`
	At       time.Time `json:"measured_at"`
	Source   string    `json:"declared_source"`
	PID      int       `json:"pid"`
	Required string    `json:"required_tool,omitempty"`
}

func metadata(s snapshot.Record) *contextInfo {
	method := "local_path_and_version_or_manifest"
	if s.Platform == "windows" {
		method = "local_path_and_file_metadata"
	}
	return &contextInfo{Scope: s.Scope, Method: method, At: s.Time, Source: s.Source, PID: s.PID, Required: s.Required}
}

type report struct {
	Schema    int           `json:"schema"`
	Command   string        `json:"command,omitempty"`
	Result    string        `json:"result"`
	Message   string        `json:"message,omitempty"`
	Reference *contextInfo  `json:"reference,omitempty"`
	Age       int64         `json:"reference_age_seconds"`
	Current   *contextInfo  `json:"current,omitempty"`
	Unknowns  []string      `json:"unknowns,omitempty"`
	Rows      []compare.Row `json:"tools"`
	Exit      int           `json:"exit_code"`
}

func (r *report) fail(id, message string) { r.Exit = 2; r.Result = id; r.Message = message }

func (r *report) add(row compare.Row, strict bool) {
	row.Level = row.Severity()
	r.Rows = append(r.Rows, row)
	for _, f := range row.Findings {
		if f.Level == "UNKNOWN" {
			r.Exit = 2
			r.Result = "INCOMPLETE"
			continue
		}
		if r.Exit == 2 {
			continue
		}
		r.Result = "DIFFERENCES"
		if strict && f.Level == "ERROR" {
			r.Exit = 1
		}
	}
}

func describe(v *probe.Reading) string {
	if v == nil {
		return "-"
	}
	if v.State == probe.OK {
		if v.FileVersion {
			return v.Version + "†"
		}
		if v.Manifest {
			return v.Version + "*"
		}
		return v.Version
	}
	return string(v.State)
}

func (r report) write(out io.Writer, structured bool) error {
	if len(r.Rows) > 0 {
		r.Unknowns = []string{"shell_aliases", "shell_functions"}
	}
	if structured {
		return json.NewEncoder(out).Encode(r)
	}
	var b strings.Builder
	fmt.Fprintln(&b, "ShellDrift", version, "|", r.Result)
	for _, side := range []struct {
		label string
		data  *contextInfo
	}{{"Reference", r.Reference}, {"Current", r.Current}} {
		c := side.data
		if c == nil {
			continue
		}
		fmt.Fprintf(&b, "%s  %s  %s/%s  source %s  project %s  dir %s  pid %d", side.label, c.At.Format(time.RFC3339), c.Platform, c.Arch, c.Source, c.Project[:10], c.Directory, c.PID)
		if c.Required != "" {
			fmt.Fprintf(&b, "  required %s", c.Required)
		}
		if c == r.Reference {
			fmt.Fprintf(&b, "  age %s", time.Duration(r.Age)*time.Second)
		}
		fmt.Fprintln(&b)
	}
	if len(r.Rows) > 0 {
		fmt.Fprintf(&b, "\n%-10s %-20s %-20s %-9s %s\n", "Tool", "Reference", "Current", "Level", "Project fit (ref / now)")
		hasPackage, hasFile := false, false
		for _, row := range r.Rows {
			fit := "-"
			if len(row.Requirements) > 0 {
				ref, cur := row.ReferenceFit, row.CurrentFit
				if ref == "" {
					ref = "-"
				}
				if cur == "" {
					cur = "-"
				}
				fit = ref + " / " + cur
			}
			if row.Reference != nil && row.Reference.FileVersion || row.Current != nil && row.Current.FileVersion {
				hasFile = true
			}
			if row.Reference != nil && row.Reference.Manifest || row.Current != nil && row.Current.Manifest {
				hasPackage = true
			}
			fmt.Fprintf(&b, "%-10s %-20s %-20s %-9s %s\n", row.Name, describe(row.Reference), describe(row.Current), row.Level, fit)
		}
		if hasFile {
			fmt.Fprintln(&b, "† Windows file version metadata. The executable was not launched.")
		}
		if hasPackage {
			fmt.Fprintln(&b, "* Installed package metadata. Runtime delegation was not tested.")
		}
		fmt.Fprintln(&b, "Shell aliases and functions are unknown. Run the check in the same command context.")
		for _, row := range r.Rows {
			if r.Command == "check" && len(row.Findings) == 0 {
				continue
			}
			if len(row.Findings) == 0 && len(row.Requirements) == 0 && (row.Reference == nil || row.Reference.Path == "") && (row.Current == nil || row.Current.Path == "") {
				continue
			}
			fmt.Fprintf(&b, "\n%s\n", row.Name)
			for _, rule := range row.Requirements {
				value := rule.Expression
				if rule.Issue != "" {
					value = "[" + rule.Issue + "]"
				}
				fmt.Fprintf(&b, "  Required by %s  %s\n", rule.Source, value)
			}
			for _, side := range []struct {
				label string
				v     *probe.Reading
			}{{"Reference", row.Reference}, {"Current", row.Current}} {
				v := side.v
				if v == nil {
					continue
				}
				if v.Path != "" {
					fmt.Fprintf(&b, "  %s PATH #%d  %s", side.label, v.Position, v.Path)
					if v.Target != v.Path {
						fmt.Fprint(&b, " -> ", v.Target)
					}
					fmt.Fprintln(&b)
				}
				if v.VirtualEnv {
					fmt.Fprintln(&b, " ", side.label, "VIRTUAL_ENV is set")
				}
			}
			var verify string
			for _, f := range row.Findings {
				if f.ID == "RUNTIME_VERSION_MISMATCH" && (row.CurrentFit == "FAIL" || row.ReferenceFit == "FAIL") {
					continue
				}
				fmt.Fprintf(&b, "  %s %s  %s\n  %s\n  %s\n", f.Level, f.ID, f.Evidence, f.PossibleCause, f.Suggestion)
				if verify == "" || f.Level == row.Level {
					verify = f.Verify
				}
			}
			if verify != "" {
				fmt.Fprintf(&b, "  Verify: %s\n", verify)
			}
		}
	}
	if r.Message != "" {
		fmt.Fprintln(&b, r.Message)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// writeBrief preserves the result and exit status while leaving full context
// and evidence to explain and the structured report.
func (r report) writeBrief(out io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "ShellDrift  %s\n", r.Result)
	if r.Message != "" {
		fmt.Fprintln(&b, r.Message)
	}
	if r.Current != nil && r.Reference != nil {
		fmt.Fprintf(&b, "%-9s %-18s %-18s %s\n", "Tool", "Reference", "Current", "Level")
		var metadata bool
		for _, row := range r.Rows {
			fmt.Fprintf(&b, "%-9s %-18s %-18s %s\n", row.Name, describe(row.Reference), describe(row.Current), row.Level)
			for _, v := range []*probe.Reading{row.Reference, row.Current} {
				if v != nil && (v.Manifest || v.FileVersion) {
					metadata = true
				}
			}
			for _, f := range row.Findings {
				if f.Level == row.Level {
					fmt.Fprintln(&b, "  "+f.Evidence)
					fmt.Fprintln(&b, "  Details: shelldrift explain "+row.Name)
					break
				}
			}
		}
		if metadata {
			fmt.Fprintln(&b, "* package metadata | † file metadata")
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
