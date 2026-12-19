package probe

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"shelldrift.local/shelldrift/internal/platform"
	"strings"
	"time"
)

type State string

const (
	OK          State = "ok"
	Missing     State = "not_on_path"
	Denied      State = "permission_denied"
	Untrusted   State = "path_only"
	Corepack    State = "corepack_skipped"
	Timeout     State = "timeout"
	Invalid     State = "invalid_output"
	Failed      State = "failed"
	Unsupported State = "unsupported_path"
	Unmeasured  State = "not_measured"
)

type Reading struct {
	Name        string `json:"name"`
	State       State  `json:"state"`
	Path        string `json:"path,omitempty"`
	Target      string `json:"target,omitempty"`
	FileID      string `json:"file_id,omitempty"`
	Position    int    `json:"path_position,omitempty"`
	Version     string `json:"version,omitempty"`
	FileVersion bool   `json:"version_from_file,omitempty"`
	Manifest    bool   `json:"version_from_manifest,omitempty"`
	VirtualEnv  bool   `json:"virtual_env_set,omitempty"`
}

func Known(name string) bool {
	switch name {
	case "node", "python", "python3", "git", "npm", "pnpm":
		return true
	}
	return false
}

// Only identifiers for selected files and project locations are fingerprinted.
// Do not use this for environment values or command output.
func ID(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}

var (
	// Keep both the selected path and the resolved target on the allowlist.
	// Do not execute wrappers, version managers, OS installer stubs or project binaries.
	nodeTarget   = regexp.MustCompile(`^/(opt/homebrew|usr/local)/Cellar/node(@[0-9]+)?/[0-9._]+/bin/node$`)
	pythonTarget = regexp.MustCompile(`^(/(opt/homebrew|usr/local)/Cellar/python@[0-9.]+/[0-9._]+/Frameworks/Python.framework/Versions/[0-9.]+/bin/python[0-9.]+|/opt/anaconda3/bin/python[0-9.]+)$`)
	nodeLink     = regexp.MustCompile(`^/(opt/homebrew|usr/local)/(opt/node(@[0-9]+)?/)?bin/node$`)
	pythonLink   = regexp.MustCompile(`^/(opt/anaconda3|(opt/homebrew|usr/local)(/opt/python@[0-9.]+(/libexec)?)?)/bin/python3?$`)
	versionRE    = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
	privateRE    = regexp.MustCompile(`^<(project|home|private)-[a-f0-9]{12}>/(python3?|node|git|npm|pnpm)$`)
	gitTarget    = regexp.MustCompile(`^/(opt/homebrew|usr/local)/Cellar/git/[0-9._]+/bin/git$`)
	idRE         = regexp.MustCompile(`^[a-f0-9]{32}$`)
)

func allowedPath(name, path string, target bool) bool {
	if len(path) > 240 {
		return false
	}
	if linuxPath(name, path, target) || name == "npm" && path == "/usr/share/nodejs/npm/bin/npm-cli.js" {
		return true
	}
	switch name {
	case "git":
		return gitTarget.MatchString(path) || !target && (path == "/opt/homebrew/bin/git" || path == "/opt/homebrew/opt/git/bin/git" || path == "/usr/bin/git" || path == "/usr/local/bin/git" || path == "/usr/local/opt/git/bin/git")
	case "npm", "pnpm":
		return packagePath(name, path, target)
	case "node":
		return nodeTarget.MatchString(path) || (!target && nodeLink.MatchString(path))
	}
	return pythonTarget.MatchString(path) || (!target && pythonLink.MatchString(path))
}

func Inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// Arbitrary PATH components may contain private project or user names.
func display(name, path, root, home string) string {
	kind := "private"
	switch {
	case Inside(root, path):
		kind = "project"
	case home != "" && Inside(home, path):
		kind = "home"
	case allowedPath(name, path, false):
		return path
	}
	return "<" + kind + "-" + ID(filepath.Dir(path))[:12] + ">/" + name
}

func (r Reading) Valid() bool {
	if (r.FileVersion && (r.State != OK || r.Name != "node")) || !Known(r.Name) || (!strings.HasPrefix(r.Name, "python") && r.VirtualEnv) ||
		r.Manifest != (r.State == OK && (r.Name == "npm" || r.Name == "pnpm")) {
		return false
	}
	if r.State == OK {
		if !versionRE.MatchString(r.Version) {
			return false
		}
	} else if r.Version != "" {
		return false
	}
	switch r.State {
	case OK, Untrusted, Corepack, Timeout, Invalid, Failed, Denied, Missing, Unsupported, Unmeasured:
	default:
		return false
	}
	if r.Path == "" {
		return (r.State == Denied || r.State == Missing || r.State == Unsupported || r.State == Failed || r.State == Unmeasured) && r.Position == 0 && r.Target == "" && r.FileID == ""
	}
	safe := func(p string) bool { return allowedPath(r.Name, p, false) || privateRE.MatchString(p) }
	return r.State != Missing && r.State != Unsupported && r.State != Unmeasured && safe(r.Path) && safe(r.Target) && idRE.MatchString(r.FileID) && r.Position > 0
}

func Position(path, name, selected, root, home string) int {
	for i, dir := range filepath.SplitList(path) {
		if filepath.IsAbs(dir) && display(name, filepath.Join(dir, name), root, home) == selected {
			return i + 1
		}
	}
	return 0
}

func Inspect(name, path, root, home string) Reading {
	r := Reading{Name: name, State: Unmeasured}
	if !Known(name) {
		return r
	}
	r.VirtualEnv = strings.HasPrefix(name, "python") && os.Getenv("VIRTUAL_ENV") != ""
	if path == "" {
		r.State = Unsupported
		return r
	}
	f, err := Resolve(name, path)
	if err != nil {
		switch {
		case errors.Is(err, exec.ErrNotFound):
			r.State = Missing
		case errors.Is(err, os.ErrPermission):
			r.State = Denied
		case errors.Is(err, ErrUnsupported):
			r.State = Unsupported
		default:
			r.State = Failed
		}
		return r
	}
	target, err := filepath.EvalSymlinks(f.Path)
	if err != nil {
		r.State = Failed
		return r
	}
	identity, err := platform.Identity(target, f.Info)
	if err != nil {
		r.State = Failed
		return r
	}
	r.Path = display(name, f.Path, root, home)
	r.Target = display(name, target, root, home)
	r.FileID = ID(identity)
	r.Position = Position(path, name, r.Path, root, home)
	r.State = Untrusted
	if Inside(root, f.Path) || Inside(root, target) {
		return r
	}
	readVersion(&r, f, target, root)
	return r
}

var linuxPython = regexp.MustCompile(`^/usr/bin/python3\.[0-9]{1,2}$`)

func linuxPath(name, path string, target bool) bool {
	if !target {
		if strings.HasPrefix(path, "/bin/") {
			path = "/usr" + path
		}
	}
	switch name {
	case "node", "git":
		return path == "/usr/bin/"+name
	case "python", "python3":
		return (path == "/usr/bin/"+name && !target) || linuxPython.MatchString(path)
	case "npm":
		return !target && path == "/usr/bin/npm" || target && path == "/usr/share/nodejs/npm/bin/npm-cli.js"
	}
	return false
}

type capped struct {
	data     []byte
	overflow bool
}

func (b *capped) Write(p []byte) (int, error) {
	if len(b.data)+len(p) > 128 {
		b.overflow = true
		return 0, errors.New("output limit")
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

// Only called with canonical, trusted binaries. Never forward ambient startup
// options (NODE_OPTIONS, PYTHONPATH, ...), raw output or child errors.
func query(name, executable string, args []string, timeout time.Duration) (string, State) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = "/"
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin"}
	cmd.WaitDelay = 100 * time.Millisecond
	var out capped
	cmd.Stdout = &out
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return "", Timeout
	case out.overflow:
		return "", Invalid
	case errors.Is(err, os.ErrPermission):
		return "", Denied
	case err != nil:
		return "", Failed
	}
	prefix := "Python "
	if name == "node" {
		prefix = "v"
	} else if name == "git" {
		prefix = "git version "
	}
	value, ok := strings.CutPrefix(strings.TrimSuffix(string(out.data), "\n"), prefix)
	if !ok || !versionRE.MatchString(value) {
		return "", Invalid
	}
	return value, OK
}
