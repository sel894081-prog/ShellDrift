// Package adapter manages opt-in project hooks. It never grants client trust.
package adapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"unicode/utf8"

	"shelldrift.local/shelldrift/internal/platform"
)

const maxConfig = 1 << 20

var errConfig = errors.New("unsafe, ambiguous or unreadable project hooks")
var errConflict = errors.New("modified or duplicate ShellDrift entry; review manually")

type Client struct{ Name, File, Post string }

var Claude = Client{"claude", ".claude/settings.local.json", "PostToolUseFailure"}
var Codex = Client{"codex", ".codex/hooks.json", "PostToolUse"}

func Clients(target string) []Client {
	switch target {
	case "claude":
		return []Client{Claude}
	case "codex":
		return []Client{Codex}
	case "all":
		return []Client{Claude, Codex}
	}
	return nil
}

func (c Client) Events() []string { return []string{"SessionStart", "PreToolUse", c.Post} }

type object = map[string]any

// JSON object keys must be unique. Avoid silent last-value wins when editing
// another program's settings, and preserve numbers without float conversion.
func value(d *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errConfig
	}
	t, err := d.Token()
	if err != nil {
		return nil, errConfig
	}
	switch t {
	case json.Delim('{'):
		m := object{}
		for d.More() {
			k, err := d.Token()
			name, ok := k.(string)
			if _, exists := m[name]; err != nil || !ok || exists {
				return nil, errConfig
			}
			v, err := value(d, depth+1)
			if err != nil {
				return nil, err
			}
			m[name] = v
		}
		if _, err := d.Token(); err != nil {
			return nil, errConfig
		}
		return m, nil
	case json.Delim('['):
		a := []any{}
		for d.More() {
			v, err := value(d, depth+1)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		if _, err := d.Token(); err != nil {
			return nil, errConfig
		}
		return a, nil
	}
	return t, nil
}

func decode(data []byte) (object, error) {
	if data == nil {
		return object{}, nil
	}
	if !utf8.Valid(data) {
		return nil, errConfig
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := value(d, 0)
	m, ok := v.(object)
	if _, end := d.Token(); err != nil || !ok || end != io.EOF {
		return nil, errConfig
	}
	return m, nil
}

type Plan struct {
	Client        Client
	Present       int
	Disabled      bool
	Changes       []string
	path          string
	before, after []byte
	mode          os.FileMode
}

func read(path string) ([]byte, os.FileMode, error) {
	dir, err := os.Lstat(filepath.Dir(path))
	if os.IsNotExist(err) {
		return nil, 0600, nil
	}
	if err != nil || !dir.IsDir() {
		return nil, 0, errConfig
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, 0600, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxConfig {
		return nil, 0, errConfig
	}
	f, err := platform.OpenRegular(path)
	if err != nil {
		return nil, 0, errConfig
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, 0, errConfig
	}
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil || len(data) > maxConfig {
		return nil, 0, errConfig
	}
	return data, info.Mode().Perm(), nil
}

func (c Client) command(bin string) string {
	return "'" + strings.ReplaceAll(bin, "'", "'\\''") + "' hook " + c.Name + " --shelldrift-v1"
}

func (c Client) rule(bin, event string, merge bool) object {
	cmd := c.command(bin)
	if merge {
		cmd += "-merge"
	}
	rule := object{"hooks": []any{object{"type": "command", "command": cmd, "timeout": json.Number("2")}}}
	if event != "SessionStart" {
		rule["matcher"] = "^Bash$"
	}
	return rule
}

func (c Client) Prepare(root, bin string, remove bool) (Plan, error) {
	p := Plan{Client: c, path: filepath.Join(root, c.File)}
	if !filepath.IsAbs(bin) || !utf8.ValidString(bin) || strings.ContainsAny(bin, "\x00\r\n") || strings.Contains(bin, "${") {
		return p, errConfig
	}
	var err error
	p.before, p.mode, err = read(p.path)
	if err != nil {
		return p, err
	}
	settings, err := decode(p.before)
	if err != nil {
		return p, err
	}
	if c == Claude {
		p.Disabled = settings["disableAllHooks"] == true || settings["allowManagedHooksOnly"] == true
		if settings["disableAllHooks"] == nil {
			if raw, _, err := read(filepath.Join(root, ".claude", "settings.json")); err == nil {
				if other, err := decode(raw); err == nil && other["disableAllHooks"] == true {
					p.Disabled = true
				}
			}
		}
	}
	hooks := object{}
	if v, exists := settings["hooks"]; exists {
		var ok bool
		if hooks, ok = v.(object); !ok {
			return p, errConfig
		}
	}
	for _, event := range c.Events() {
		groups := []any{}
		if v, exists := hooks[event]; exists {
			var ok bool
			if groups, ok = v.([]any); !ok {
				return p, errConfig
			}
		}
		wanted := c.rule(bin, event, p.before != nil)
		index := -1
		for i, entry := range groups {
			group, ok := entry.(object)
			if !ok {
				return p, errConfig
			}
			handlers, ok := group["hooks"].([]any)
			if !ok {
				return p, errConfig
			}
			for _, handler := range handlers {
				h, ok := handler.(object)
				if !ok {
					return p, errConfig
				}
				cmd, _ := h["command"].(string)
				if !strings.Contains(cmd, "--shelldrift-v1") {
					continue
				}
				if index >= 0 || (!reflect.DeepEqual(group, wanted) && !reflect.DeepEqual(group, c.rule(bin, event, false))) {
					return p, errConflict
				}
				index = i
			}
		}
		if index >= 0 {
			p.Present++
		}
		if (index >= 0) != remove {
			continue
		}
		p.Changes = append(p.Changes, event)
		if remove {
			groups = append(groups[:index], groups[index+1:]...)
		} else {
			groups = append(groups, wanted)
		}
		if len(groups) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = groups
		}
	}
	if len(p.Changes) == 0 {
		return p, nil
	}
	if len(hooks) > 0 {
		settings["hooks"] = hooks
	} else {
		delete(settings, "hooks")
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil || len(data) >= maxConfig {
		return p, errConfig
	}
	p.after = append(data, '\n')
	// Delete only a file matching the complete unmodified generated configuration.
	if remove && len(settings) == 0 && p.Present == 3 {
		original := object{}
		for _, event := range c.Events() {
			original[event] = []any{c.rule(bin, event, false)}
		}
		generated, _ := json.MarshalIndent(object{"hooks": original}, "", "  ")
		if bytes.Equal(p.before, append(generated, '\n')) {
			p.after = nil
		}
	}
	return p, nil
}

func (p Plan) replace(before, after []byte) error {
	dir := filepath.Dir(p.path)
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return errConfig
	}
	current, mode, err := read(p.path)
	if err != nil || !bytes.Equal(current, before) || before != nil && mode != p.mode {
		return errConfig
	}
	if after == nil {
		if os.Remove(p.path) != nil {
			return errConfig
		}
		return nil
	}
	tmp, err := os.CreateTemp(dir, ".shelldrift-")
	if err != nil {
		return errConfig
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(after)
	if err == nil {
		err = tmp.Chmod(p.mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return errConfig
	}
	if before == nil {
		err = os.Link(tmp.Name(), p.path)
	} else {
		current, mode, err = read(p.path)
		if err != nil || !bytes.Equal(current, before) || mode != p.mode {
			return errConfig
		}
		err = os.Rename(tmp.Name(), p.path)
	}
	if err != nil {
		return errConfig
	}
	return nil
}

// Apply preflighted changes. If another file cannot be updated, roll back
// earlier edits only when they still match what this process wrote.
func Apply(plans []Plan) error {
	var done []Plan
	for _, p := range plans {
		if len(p.Changes) == 0 {
			continue
		}
		if err := p.replace(p.before, p.after); err != nil {
			for i := len(done) - 1; i >= 0; i-- {
				prev := done[i]
				if prev.replace(prev.after, prev.before) != nil {
					return errors.New("partial change; review both project files")
				}
			}
			return err
		}
		done = append(done, p)
	}
	return nil
}
