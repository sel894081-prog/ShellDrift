package compare

import (
	"fmt"

	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/project"
)

func (r Row) Severity() string {
	rank := map[string]int{"PASS": 0, "INFO": 1, "WARNING": 2, "ERROR": 3, "UNKNOWN": 4}
	level := "PASS"
	for _, f := range r.Findings {
		if rank[f.Level] > rank[level] {
			level = f.Level
		}
	}
	if level == "PASS" {
		if r.CurrentFit == "UNKNOWN" || r.CurrentFit == "CONFLICT" || r.ReferenceFit == "UNKNOWN" || r.ReferenceFit == "CONFLICT" {
			return "UNKNOWN"
		}
		if r.CurrentFit == "FAIL" || r.ReferenceFit == "FAIL" {
			return "WARNING"
		}
		if r.Current != nil && r.Current.State == probe.Missing || r.Current == nil && r.Reference != nil && r.Reference.State == probe.Missing {
			return "INFO"
		}
	}
	return level
}

// Assess annotates stored observations as well as checks. Only comparisons
// produce live diagnostics: a reference is evidence, not a compatibility claim.
func (r *Row) Assess(rules project.Rules, optionalAlias bool) {
	if len(rules) == 0 {
		return
	}
	r.Requirements = rules
	if r.Reference != nil {
		r.ReferenceFit = rules.Evaluate(r.Reference.Version)
	}
	if r.Current != nil {
		r.CurrentFit = rules.Evaluate(r.Current.Version)
	}
	if r.Reference == nil || r.Current == nil {
		return
	}
	for i := range r.Findings {
		f := &r.Findings[i]
		if f.ID == "RUNTIME_VERSION_MISMATCH" {
			f.Evidence = "Measured versions differ."
			if r.ReferenceFit == "PASS" && r.CurrentFit == "PASS" {
				f.Evidence = "Both measured versions satisfy the project declarations."
				f.Suggestion = "Keep both versions unless a separate compatibility problem is reproduced."
			}
		}
	}
	add := func(id, level, evidence, cause, action string) {
		r.Findings = append(r.Findings, Finding{
			ID: id, Level: level, Evidence: evidence, PossibleCause: cause, Suggestion: action,
			Verify: "Repeat 'explain " + r.Name + "' in the same command environment, then rerun the original test.",
		})
	}
	switch r.CurrentFit {
	case "UNKNOWN":
		add("REQUIREMENT_UNKNOWN", "UNKNOWN", "A declaration could not be evaluated.", "A file is unreadable, malformed or uses unsupported syntax.", "Review the listed declaration. Verify compatibility manually before making changes.")
	case "CONFLICT":
		add("REQUIREMENT_CONFLICT", "UNKNOWN", "No stable version satisfies all listed declarations.", "Project version selectors or bounds disagree.", "Reconcile the listed constraints before selecting a runtime. Refresh the reference if a declaration changes.")
	case "UNMEASURED":
		if r.Current.State != probe.Missing || optionalAlias {
			return
		}
		// An explicit project requirement also matters when both PATHs lack the tool.
		for i := range r.Findings {
			f := &r.Findings[i]
			if f.ID == "TOOL_NOT_ON_PATH" {
				f.Level = "ERROR"
				f.Suggestion = "Make the declared tool available on this command's PATH."
				return
			}
		}
		add("TOOL_NOT_ON_PATH", "ERROR", "A declared tool is absent from the checked PATH.", "The current shell may not expose the required tool.", "Check the working terminal's runtime selection and the command name.")
	case "FAIL":
		evidence := fmt.Sprintf("%s %s is outside the declared range.", r.Name, r.Current.Version)
		cause := "The active version does not meet the project selection."
		action := "Select a version satisfying the listed declarations in this command environment."
		if r.Current.FileVersion {
			evidence = fmt.Sprintf("Installed file version %s is outside the declared range.", r.Current.Version)
			cause = "The Windows file version may differ from the runtime version."
			action = "Verify the runtime manually before changing the installation."
		} else if r.Current.Manifest {
			evidence = fmt.Sprintf("The installed %s package (%s) is outside the declared range.", r.Name, r.Current.Version)
			cause = "A package manager may delegate to a different version at runtime."
			action = "Check the project's package manager selection and the installed package before changing anything."
		} else if r.ReferenceFit == "PASS" {
			action = fmt.Sprintf("Select %s %s as in the reference, or another matching version.", r.Name, r.Reference.Version)
		} else if r.ReferenceFit == "FAIL" {
			cause = "The reference also misses the requirement. The difference between environments may be unrelated."
		}
		add("PROJECT_VERSION_MISMATCH", "ERROR", evidence, cause, action)
	case "PASS":
		if r.ReferenceFit == "FAIL" {
			add("REFERENCE_VERSION_MISMATCH", "WARNING", "Only the reference falls outside the declared range.", "The working terminal selected a different runtime.", "Verify the working terminal before refreshing the reference.")
		}
	}
}
