package adapter

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/snapshot"
)

// Never persist, echo or evaluate command text, error data or the hook payload.
type event struct {
	Name  string `json:"hook_event_name"`
	CWD   string `json:"cwd"`
	Tool  string `json:"tool_name"`
	Input struct {
		Command string `json:"command"`
	} `json:"tool_input"`
	Error       string          `json:"error"`
	Interrupted bool            `json:"is_interrupt"`
	Response    json.RawMessage `json:"tool_response"`
}

// Recognize direct, ordinary invocations only. Shell expressions, wrappers and
// ambiguous compound commands are intentionally outside the observation.
func commandName(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 8192 || strings.Contains(strings.ToLower(s), "shelldrift") || strings.ContainsAny(s, "\r\n;&|`$()<>") {
		return ""
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	name := fields[0]
	if !probe.Known(name) {
		return ""
	}
	return name
}

var exitLine = regexp.MustCompile(`(?im)^(?:process exited with code |exit code:? |exited with status )([0-9]{1,3})\b`)

func (e event) failure(c Client) string {
	if e.Interrupted {
		return ""
	}
	if c == Claude {
		return e.Error
	}
	var text string
	if json.Unmarshal(e.Response, &text) == nil {
		// Some Codex shell responses contain only tool output. Never infer an
		// exit code from missing metadata. Only specific diagnostics qualify.
		if status := exitLine.FindStringSubmatch(text); status != nil && status[1] == "0" {
			return ""
		}
		return text
	}
	var obj struct {
		Exit     *int `json:"exit_code"`
		Code     *int `json:"exitCode"`
		Metadata struct {
			Exit *int `json:"exit_code"`
		} `json:"metadata"`
		Output    string `json:"output"`
		Stderr    string `json:"stderr"`
		Stdout    string `json:"stdout"`
		Aggregate string `json:"aggregated_output"`
	}
	if json.Unmarshal(e.Response, &obj) != nil {
		return ""
	}
	for _, status := range []*int{obj.Exit, obj.Code, obj.Metadata.Exit} {
		if status != nil {
			if *status == 0 {
				return ""
			}
			return strings.Join([]string{obj.Output, obj.Stderr, obj.Stdout, obj.Aggregate}, "\n")
		}
	}
	return ""
}

var missingCommand = regexp.MustCompile(`(?m)(?:^|[ :])(?:(?:command not found|permission denied): (python3?|node|npm|pnpm|git)[ \t\r]*$|(python3?|node|npm|pnpm|git): (?:command not found|not found|permission denied|no such file or directory)[ \t\r]*$)`)

func suspect(name, detail string) string {
	text := strings.ToLower(detail)
	if match := missingCommand.FindStringSubmatch(text); match != nil {
		return match[1] + match[2]
	}
	switch name {
	case "node", "pnpm", "npm":
		if strings.Contains(text, "unsupported engine") || strings.Contains(text, "ebadengine") || strings.Contains(text, "err_pnpm_unsupported_engine") {
			return "node"
		}
	case "python", "python3":
		if strings.Contains(text, "modulenotfounderror: no module named") || strings.Contains(text, "requires a different python") {
			return name
		}
	}
	return ""
}

// Run never invokes a tool or assumes this process has the agent's PATH.
// Errors produce no output and the hook entry point always exits successfully.
func (c Client) Run(in io.Reader, out io.Writer) {
	if os.Getenv("SHELLDRIFT_DISABLE_HOOKS") == "1" {
		return
	}
	const limit = 256 << 10
	data, err := io.ReadAll(io.LimitReader(in, limit+1))
	var e event
	if err != nil || len(data) > limit || json.Unmarshal(data, &e) != nil || !filepath.IsAbs(e.CWD) {
		return
	}
	tool := ""
	switch e.Name {
	case "SessionStart":
	case "PreToolUse", c.Post:
		if e.Tool != "Bash" {
			return
		}
		tool = commandName(e.Input.Command)
		if tool == "" {
			return
		}
		if e.Name == c.Post {
			tool = suspect(tool, e.failure(c))
			if tool == "" {
				return
			}
		}
	default:
		return
	}
	here, err := os.Stat(".")
	if err != nil {
		return
	}
	cwd, err := os.Stat(e.CWD)
	if err != nil || !os.SameFile(here, cwd) {
		return
	}
	p, err := snapshot.Discover()
	if err != nil {
		return
	}
	s, err := snapshot.Open(p)
	if err != nil {
		return
	}
	ref, err := s.Read()
	now := time.Now()
	var key, message string
	switch {
	case os.IsNotExist(err):
		key, message = "missing", "No reference here. Ask the developer to run ShellDrift baseline in the working terminal."
	case err != nil:
		key, message = "invalid", "Cannot read the reference. Review ShellDrift status in the working terminal."
	case ref.Context(p, now) != nil || !ref.Covers(p):
		key, message = "context", "Reference is stale or belongs to another directory. Review ShellDrift status in the original directory."
	case e.Name == "SessionStart":
		return
	default:
		measured := false
		for _, r := range ref.Tools {
			if r.Name == tool {
				measured = true
			}
		}
		if !measured {
			return
		}
		key = e.Name + "-" + tool
		if e.Name == c.Post {
			message = "Possible environment issue. Use the trusted ShellDrift binary with 'explain " + tool + " --source " + c.Name + "' in the same command context. Do not automatically retry."
		} else {
			message = "A reference exists. If needed, use the trusted ShellDrift binary with 'check --tool " + tool + " --source " + c.Name + "' in this command context."
		}
	}
	if !s.ClaimNotice(c.Name+"-"+key, now) {
		return
	}
	json.NewEncoder(out).Encode(object{"hookSpecificOutput": object{"hookEventName": e.Name, "additionalContext": "ShellDrift hook (no agent measurement). " + message}})
}
