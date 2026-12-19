package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"shelldrift.local/shelldrift/internal/platform"
	"shelldrift.local/shelldrift/internal/probe"
)

func fixture(t testing.TB) (Project, Store, Record) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("APPDATA", filepath.Join(os.Getenv("HOME"), "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), "config"))
	p := Project{Scope: Scope{Project: probe.ID(root), Directory: ".", Platform: "darwin", Arch: "arm64", Markers: probe.ID("")}, Root: root}
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	r := Record{Schema: Schema, Scope: p.Scope, Time: time.Now().UTC(), Source: "terminal", PID: 1, Tools: []probe.Reading{
		{Name: "node", State: probe.OK, Path: "/opt/homebrew/bin/node", Target: "/opt/homebrew/Cellar/node/22.0.0/bin/node", Position: 1, Version: "22.0.0", FileID: probe.ID("fixture")},
	}}
	return p, s, r
}

func TestAtomicCreate(t *testing.T) {
	_, s, r := fixture(t)
	if _, err := s.Read(); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Fatal("read changed storage")
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- s.Save(r, false) }()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !os.IsExist(err) {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatal(wins)
	}
	files, err := os.ReadDir(s.dir)
	if err != nil || len(files) != 1 {
		t.Fatal("temporary files left over")
	}
	for file, mode := range map[string]os.FileMode{s.file: 0600, s.dir: 0700} {
		info, err := os.Stat(file)
		if err != nil || !platform.Private(file, info) || runtime.GOOS != "windows" && info.Mode().Perm() != mode {
			t.Fatal(file, err)
		}
	}
	r.Tools[0].Version = "22.0.1"
	if err := s.Save(r, true); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(); err != nil || got.Tools[0].Version != "22.0.1" {
		t.Fatal(got, err)
	}
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
}

func TestContext(t *testing.T) {
	p, _, r := fixture(t)
	if err := r.Context(p, r.Time); err != nil {
		t.Fatal(err)
	}
	for _, dt := range []time.Duration{MaxAge + 1, -2 * time.Minute} {
		if !errors.Is(r.Context(p, r.Time.Add(dt)), ErrStale) {
			t.Fatal(dt)
		}
	}
	for _, field := range []string{"project", "working dir", "arch", "os", "markers"} {
		changed := p
		expected := ErrMismatch
		switch field {
		case "project":
			changed.Project = probe.ID("second")
		case "working dir":
			changed.Directory = "subdir"
		case "os":
			changed.Platform = "linux"
		case "arch":
			changed.Arch = "amd64"
		case "markers":
			changed.Markers = probe.ID("different")
			expected = ErrStale
		}
		if !errors.Is(r.Context(changed, r.Time), expected) {
			t.Fatal(field)
		}
	}
}

func TestStorageBoundaries(t *testing.T) {
	p, s, r := fixture(t)
	p.Root = os.Getenv("HOME")
	if _, err := Open(p); !errors.Is(err, ErrUnsafe) {
		t.Fatal("in-project storage allowed", err)
	}
	if err := s.Save(r, false); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"{", "{}", "{}{}", "null", string(make([]byte, 16385))} {
		if err := os.WriteFile(s.file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Read(); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if err := s.Remove(); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "foreign"), s.file); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink unavailable")
		}
		t.Fatal(err)
	}
	if _, err := s.Read(); !errors.Is(err, ErrUnsafe) {
		t.Fatal(err)
	}
	if err := s.Save(r, true); !errors.Is(err, ErrUnsafe) {
		t.Fatal(err)
	}
	if err := s.Remove(); !errors.Is(err, ErrUnsafe) {
		t.Fatal(err)
	}
}

func TestSanitizedRecord(t *testing.T) {
	_, s, r := fixture(t)
	for _, key := range []string{"path", "target", "source", "version", "name", "state", "schema", "repeated", "directory"} {
		bad := r
		bad.Tools = append([]probe.Reading(nil), r.Tools...)
		const secret = "FAKE_SECRET"
		switch key {
		case "path":
			bad.Tools[0].Path = secret
		case "target":
			bad.Tools[0].Target = secret
		case "source":
			bad.Source = secret
		case "version":
			bad.Tools[0].Version = secret
		case "name":
			bad.Tools[0].Name = secret
		case "state":
			bad.Tools[0].State = secret
		case "schema":
			bad.Schema++
		case "repeated":
			bad.Tools = append(bad.Tools, bad.Tools[0])
		case "directory":
			bad.Directory = secret
		}
		if err := s.Save(bad, false); !errors.Is(err, ErrInvalid) {
			t.Fatal(key, err)
		}
	}
}

func TestDiscoveryWithGitAndMarkers(t *testing.T) {
	base := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("APPDATA", filepath.Join(os.Getenv("HOME"), "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Error(err)
		}
	})
	sub := filepath.Join(base, "alt paket")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}
	discover := func(want []string) Project {
		t.Helper()
		p, err := Discover()
		if err != nil {
			t.Fatal(err)
		}
		names := p.Names("")
		if !slices.Equal(names, want) {
			t.Fatalf("got %v want %v", names, want)
		}
		return p
	}
	both := []string{"node", "python", "python3"}
	noMarkers := discover(both)
	if noMarkers.Directory != "." {
		t.Fatal(noMarkers)
	}
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(base, name), []byte("SECRET"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json")
	root := discover([]string{"node", "npm"})
	if root.Project == noMarkers.Project || root.Directory == "." {
		t.Fatal("root not recognized")
	}
	write(".git")
	write("alt paket/pyproject.toml")
	mixed := discover([]string{"node", "python", "python3", "git", "npm"})
	if mixed.Project != root.Project || root.Markers == mixed.Markers {
		t.Fatal("markers not recognized")
	}
	if err := os.Remove(filepath.Join(base, "package.json")); err != nil {
		t.Fatal(err)
	}
	py := discover([]string{"python", "python3", "git"})
	if !slices.Equal(py.Names("node"), []string{"node"}) {
		t.Fatal("explicit scope ignored")
	}
	r := py.Capture("simulation", "", filepath.Join(base, "does-not-exist"), py.Names(""))
	if r.Source != "simulation" || len(r.Tools) != 3 || r.Tools[0].State != probe.Missing {
		t.Fatal(r)
	}
}

func TestRedirectedHome(t *testing.T) {
	p, _, _ := fixture(t)
	alias := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(p.Root, alias); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink unavailable")
		}
		t.Fatal(err)
	}
	t.Setenv("HOME", alias)
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("APPDATA", filepath.Join(os.Getenv("HOME"), "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(alias, "config"))
	if _, err := Open(p); !errors.Is(err, ErrUnsafe) {
		t.Fatal("redirected storage allowed", err)
	}
}

func TestScopeUpgrade(t *testing.T) {
	p, _, r := fixture(t)
	p.Git = true
	p.Node = true
	if r.Covers(p) {
		t.Fatal("old automatic capture ignored Git")
	}
	r.Required = "node"
	if !r.Covers(p) {
		t.Fatal("single-tool scope should be preserved")
	}
}

func TestForeignRecordRejected(t *testing.T) {
	_, s, r := fixture(t)
	_, _, other := fixture(t)
	if err := s.Save(other, false); !errors.Is(err, ErrInvalid) {
		t.Fatal("foreign save", err)
	}
	if err := s.Save(r, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		t.Fatal(err)
	}
	altered := strings.Replace(string(data), r.Project, other.Project, 1)
	if err := os.WriteFile(s.file, []byte(altered), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(); !errors.Is(err, ErrInvalid) {
		t.Fatal("foreign reference accepted", err)
	}
}

func TestExposedReferenceRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode test")
	}
	_, s, r := fixture(t)
	if err := s.Save(r, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.file, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(); !errors.Is(err, ErrUnsafe) {
		t.Fatal("exposed file accepted")
	}
	if err := s.Save(r, true); !errors.Is(err, ErrUnsafe) {
		t.Fatal("exposed file replaced")
	}
}
