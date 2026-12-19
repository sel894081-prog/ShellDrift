// Package snapshot manages private, versioned references outside the project.
package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"shelldrift.local/shelldrift/internal/platform"
	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/project"
)

const Schema = 1
const MaxAge = 7 * 24 * time.Hour

type Scope struct {
	Project   string `json:"project_id"`
	Directory string `json:"relative_dir"`
	Platform  string `json:"platform"`
	Arch      string `json:"arch"`
	Markers   string `json:"marker_revision"`
}

type Record struct {
	Schema int `json:"schema"`
	Scope
	Time     time.Time       `json:"measured_at"`
	Source   string          `json:"declared_source"`
	PID      int             `json:"pid"`
	Required string          `json:"required_tool,omitempty"`
	Tools    []probe.Reading `json:"tools"`
}

type Project struct {
	Scope
	Root, Home                   string
	Node, Python, Git, NPM, PNPM bool
	Requirements                 project.Requirements
}

var (
	ErrInvalid  = errors.New("invalid reference")
	ErrUnsafe   = errors.New("unsafe storage location")
	ErrMismatch = errors.New("reference belongs to another context")
	ErrStale    = errors.New("reference is stale")
)

var markers = []string{".nvmrc", ".node-version", "package.json", ".python-version", "pyproject.toml", "requirements.txt", ".tool-versions", "package-lock.json", "pnpm-lock.yaml"}

func Discover() (Project, error) {
	var p Project
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return p, ErrUnsafe
	}
	p.Home = home
	cwd, err := os.Getwd()
	if err != nil {
		return p, err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return p, err
	}
	// A Git worktree has its own root, whether .git is a file or directory.
	// Without Git, use the nearest supported project marker, then cwd.
	var nearest string
	for dir := cwd; ; dir = filepath.Dir(dir) {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			p.Root = dir
			p.Git = true
			break
		}
		if !os.IsNotExist(err) {
			return p, err
		}
		if nearest == "" {
			for _, file := range markers {
				if _, err := os.Lstat(filepath.Join(dir, file)); err == nil {
					nearest = dir
					break
				}
			}
		}
		if filepath.Dir(dir) == dir {
			p.Root = nearest
			break
		}
	}
	if p.Root == "" {
		p.Root = cwd
	}
	info, err := os.Stat(p.Root)
	if err != nil {
		return p, err
	}
	rootID, err := platform.Identity(p.Root, info)
	if err != nil {
		return p, err
	}
	p.Project = probe.ID(p.Root + "\x00" + probe.ID(rootID))
	p.Platform, p.Arch = runtime.GOOS, runtime.GOARCH
	rel, err := filepath.Rel(p.Root, cwd)
	if err != nil {
		return p, err
	}
	p.Directory = "."
	if rel != "." {
		p.Directory = "<subdir-" + probe.ID(rel)[:12] + ">"
	}
	// Use the nearest file of each kind. Never persist its raw contents.
	var meta strings.Builder
	p.Requirements = make(project.Requirements)
	seen := make(map[string]bool)
	for dir := cwd; ; dir = filepath.Dir(dir) {
		for _, name := range markers {
			f, err := os.Lstat(filepath.Join(dir, name))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return p, err
			}
			markerID, err := platform.Identity(filepath.Join(dir, name), f)
			if err != nil {
				return p, err
			}
			fmt.Fprintf(&meta, "%s/%s:%s:%d:%d\n", dir, name, probe.ID(markerID), f.Size(), f.ModTime().UnixNano())
			if seen[name] {
				continue
			}
			seen[name] = true
			p.Requirements.Read(filepath.Join(dir, name))
			switch name {
			case ".nvmrc", ".node-version", "package.json":
				p.Node = true
			case ".python-version", "pyproject.toml", "requirements.txt":
				p.Python = true
			case "package-lock.json":
				p.Node, p.NPM = true, true
			case "pnpm-lock.yaml":
				p.Node, p.PNPM = true, true
			}
		}
		if dir == p.Root {
			break
		}
	}
	p.PNPM = p.PNPM || len(p.Requirements["pnpm"]) > 0
	p.NPM = p.NPM || len(p.Requirements["npm"]) > 0 || seen["package.json"] && !p.PNPM
	p.Node = p.Node || p.NPM || p.PNPM || len(p.Requirements["node"]) > 0
	p.Python = p.Python || len(p.Requirements["python"]) > 0
	p.Git = p.Git || len(p.Requirements["git"]) > 0
	p.Markers = probe.ID(meta.String())
	return p, nil
}

func (p Project) Names(tool string) []string {
	if tool != "" {
		return []string{tool}
	}
	var names []string
	if p.Node || !p.Python {
		names = append(names, "node")
	}
	if p.Python || !p.Node {
		names = append(names, "python", "python3")
	}
	if p.Git {
		names = append(names, "git")
	}
	if p.NPM {
		names = append(names, "npm")
	}
	if p.PNPM {
		names = append(names, "pnpm")
	}
	return names
}

// An automatic reference from an earlier release may cover fewer tools.
func (r Record) Covers(p Project) bool {
	names := p.Names(r.Required)
	if len(names) != len(r.Tools) {
		return false
	}
	for i, name := range names {
		if name != r.Tools[i].Name {
			return false
		}
	}
	return true
}

func (p Project) Capture(source, required, path string, names []string) Record {
	r := Record{Schema: Schema, Scope: p.Scope, Time: time.Now().UTC(), PID: os.Getpid(), Source: source, Required: required}
	// Each selected tool owns a fixed result slot. Independent timeouts
	// overlap without changing report order or the process environment.
	r.Tools = make([]probe.Reading, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Tools[i] = probe.Inspect(name, path, p.Root, p.Home)
		}()
	}
	wg.Wait()
	return r
}

func (r Record) Context(p Project, now time.Time) error {
	if r.Project != p.Project || r.Directory != p.Directory || r.Platform != p.Platform || r.Arch != p.Arch {
		return ErrMismatch
	}
	if r.Markers != p.Markers || now.Sub(r.Time) > MaxAge || r.Time.After(now.Add(time.Minute)) {
		return ErrStale
	}
	return nil
}

func SourceOK(s string) bool {
	switch s {
	case "unknown", "terminal", "claude", "codex", "simulation":
		return true
	}
	return false
}

var token = regexp.MustCompile(`^[a-f0-9]{32}$`)
var subdir = regexp.MustCompile(`^<subdir-[a-f0-9]{12}>$`)
var platformName = regexp.MustCompile(`^[a-z0-9]{2,12}$`)

func (r Record) valid() bool {
	if r.Schema != Schema || r.Time.IsZero() || !SourceOK(r.Source) || r.PID <= 0 ||
		!token.MatchString(r.Project) || !token.MatchString(r.Markers) ||
		!(r.Directory == "." || subdir.MatchString(r.Directory)) ||
		!platformName.MatchString(r.Platform) || !platformName.MatchString(r.Arch) ||
		len(r.Tools) == 0 || len(r.Tools) > 6 {
		return false
	}
	if r.Required != "" && (len(r.Tools) != 1 || r.Tools[0].Name != r.Required) {
		return false
	}
	seen := map[string]bool{}
	usable := false
	for _, v := range r.Tools {
		if !v.Valid() || seen[v.Name] || (v.State != probe.OK && v.State != probe.Missing) {
			return false
		}
		seen[v.Name] = true
		if v.State == probe.OK {
			usable = true
		}
	}
	return usable
}

// Store holds one baseline per physical project root. A different subdirectory
// cannot consume, refresh or remove the baseline silently.
type Store struct{ dir, file string }

func Open(p Project) (Store, error) {
	base, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(base) || !token.MatchString(p.Project) {
		return Store{}, ErrUnsafe
	}
	dir := filepath.Join(base, "ShellDrift", "references-v1")
	root, err := filepath.EvalSymlinks(p.Root)
	if err != nil || probe.Inside(p.Root, dir) {
		return Store{}, ErrUnsafe
	}
	// Resolve existing ancestors before making directories, including redirected homes.
	for ancestor := dir; ; ancestor = filepath.Dir(ancestor) {
		_, err := os.Lstat(ancestor)
		if err == nil {
			real, err := filepath.EvalSymlinks(ancestor)
			if err != nil {
				return Store{}, ErrUnsafe
			}
			tail, _ := filepath.Rel(ancestor, dir)
			if probe.Inside(root, filepath.Join(real, tail)) {
				return Store{}, ErrUnsafe
			}
			break
		}
		if !os.IsNotExist(err) || ancestor == filepath.Dir(ancestor) {
			return Store{}, ErrUnsafe
		}
	}
	return Store{dir, filepath.Join(dir, p.Project+".json")}, nil
}

func private(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if directory != info.IsDir() || (!directory && !info.Mode().IsRegular()) ||
		!platform.Private(path, info) {
		return ErrUnsafe
	}
	return nil
}

func (s Store) checkDir(create bool) error {
	for _, dir := range []string{filepath.Dir(s.dir), s.dir} {
		if create {
			if err := platform.MakePrivateDir(dir); err != nil {
				return err
			}
		}
		if err := private(dir, true); err != nil {
			return err
		}
	}
	return nil
}

func (s Store) Read() (Record, error) {
	var r Record
	if err := s.checkDir(false); err != nil {
		return r, err
	}
	if err := private(s.file, false); err != nil {
		return r, err
	}
	f, err := platform.OpenRegular(s.file)
	if err != nil {
		return r, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !platform.Private(s.file, info) {
		return r, ErrUnsafe
	}
	const max = 16384
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return r, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if len(data) > max || dec.Decode(&r) != nil || dec.Decode(&struct{}{}) != io.EOF || !r.valid() || filepath.Base(s.file) != r.Project+".json" {
		return Record{}, ErrInvalid
	}
	return r, nil
}

func (s Store) Save(r Record, refresh bool) error {
	if !r.valid() || filepath.Base(s.file) != r.Project+".json" {
		return ErrInvalid
	}
	if err := s.checkDir(true); err != nil {
		return err
	}
	if refresh {
		if err := private(s.file, false); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(s.dir, ".capture-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(r)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if refresh {
		// Windows may deny replacement while a reader still has the old file open.
		// Keep the original intact and recheck the target on each bounded retry.
		for delay := time.Millisecond; ; delay *= 2 {
			err = os.Rename(tmp.Name(), s.file)
			if err == nil || delay > 128*time.Millisecond || !platform.RetryReplace(err) {
				return err
			}
			time.Sleep(delay)
			if err := private(s.file, false); err != nil {
				return err
			}
		}
	}
	// A concurrent creator wins rather than losing its reference to a rename.
	return os.Link(tmp.Name(), s.file)
}

func (s Store) Remove() error {
	if err := s.checkDir(false); err != nil {
		return err
	}
	if err := private(s.file, false); err != nil {
		return err
	}
	return os.Remove(s.file)
}

// ClaimNotice rate-limits a fixed diagnostic per project and client. The empty
// marker carries only a timestamp. Never pass session data or commands as key.
func (s Store) ClaimNotice(key string, now time.Time) bool {
	if s.checkDir(true) != nil {
		return false
	}
	path := filepath.Join(s.dir, strings.TrimSuffix(filepath.Base(s.file), ".json")+"-"+probe.ID(key)+".notice")
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || now.Sub(info.ModTime()) < 15*time.Minute {
			return false
		}
		if os.Remove(path) != nil {
			return false
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return false
	}
	return f.Close() == nil
}
