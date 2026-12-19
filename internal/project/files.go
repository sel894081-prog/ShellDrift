package project

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"shelldrift.local/shelldrift/internal/platform"
)

type Requirements map[string]Rules

func (r Requirements) For(tool string) Rules {
	if tool == "python3" {
		tool = "python"
	}
	return r[tool]
}

func (r Requirements) issue(tool, source, issue string) {
	r[tool] = append(r[tool], Rule{Source: source, Issue: issue})
}

func (r Requirements) add(tool, source, raw string, kind dialect) {
	text := strings.TrimSpace(raw)
	set, ok := parse(text, kind)
	if !ok {
		// Never echo unrecognized project strings or parser errors.
		r.issue(tool, source, "unsupported_expression")
		return
	}
	r[tool] = append(r[tool], Rule{Source: source, Expression: text, allowed: set})
}

// Read only a small regular file. Do not follow links or block on pipes.
func ReadFile(path string) ([]byte, bool) {
	const limit = 256 << 10
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > limit {
		return nil, false
	}
	f, err := platform.OpenRegular(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(stat, info) || info.Size() > limit {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	return data, err == nil && len(data) <= limit
}

// Read the nearest occurrence of each declaration file, selected by Discover.
func (r Requirements) Read(path string) {
	name := filepath.Base(path)
	tool := "node"
	switch name {
	case ".python-version", "pyproject.toml":
		tool = "python"
	case ".nvmrc", ".node-version", "package.json", ".tool-versions":
	default:
		return
	}
	data, ok := ReadFile(path)
	if !ok {
		r.issue(tool, name, "unsafe_or_unreadable_file")
		return
	}
	switch name {
	case "package.json":
		r.packageJSON(data)
	case "pyproject.toml":
		var doc map[string]any
		if toml.Unmarshal(data, &doc) != nil {
			r.issue("python", name, "invalid_toml")
			return
		}
		if project, found := doc["project"]; found {
			table, ok := project.(map[string]any)
			if !ok {
				r.issue("python", name, "invalid_project_table")
				return
			}
			if value, found := table["requires-python"]; found {
				text, _ := value.(string)
				r.add("python", "pyproject.toml project.requires-python", text, pep440)
			}
		}
	case ".tool-versions":
		seen := map[string]int{}
		for _, line := range strings.Split(string(data), "\n") {
			line, _, _ = strings.Cut(line, "#")
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			t := fields[0]
			switch t {
			case "nodejs":
				t = "node"
			case "node", "python", "git", "npm", "pnpm":
			default:
				continue
			}
			seen[t]++
			if seen[t] == 2 {
				r.issue(t, name+" "+fields[0], "duplicate_selection")
			}
			if seen[t] > 1 {
				continue
			}
			source := name + " " + fields[0]
			if len(fields) != 2 {
				r.issue(t, source, "unsupported_selection")
				continue
			}
			r.add(t, source, fields[1], selector)
		}
	default:
		r.add(tool, name, string(data), selector)
	}
}

// Decode a single JSON object without silently accepting duplicate keys.
func object(data []byte) (map[string]json.RawMessage, bool) {
	d := json.NewDecoder(bytes.NewReader(data))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return nil, false
	}
	result := map[string]json.RawMessage{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, false
		}
		k, ok := key.(string)
		if !ok || result[k] != nil {
			return nil, false
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil, false
		}
		result[k] = value
	}
	end, err := d.Token()
	return result, err == nil && end == json.Delim('}') && d.Decode(new(any)) == io.EOF
}

var integrity = regexp.MustCompile(`^sha(224|256|384|512)\.[a-fA-F0-9]+$`)

func (r Requirements) packageJSON(data []byte) {
	obj, ok := object(data)
	if !ok {
		r.issue("node", "package.json", "invalid_json")
		return
	}
	if raw, found := obj["engines"]; found {
		engines, ok := object(raw)
		if !ok {
			r.issue("node", "package.json engines", "invalid_engines")
		}
		for _, tool := range []string{"node", "npm", "pnpm", "git"} {
			if value, found := engines[tool]; found {
				var text string
				if json.Unmarshal(value, &text) != nil {
					text = ""
				}
				r.add(tool, "package.json engines."+tool, text, npmRange)
			}
		}
	}
	if raw, found := obj["packageManager"]; found {
		const src = "package.json packageManager"
		var manager string
		if json.Unmarshal(raw, &manager) != nil {
			r.issue("node", src, "invalid_package_manager")
			return
		}
		name, version, found := strings.Cut(manager, "@")
		if !found || name != "pnpm" && name != "npm" {
			r.issue("node", src, "unsupported_package_manager")
			return
		}
		version, hash, hasHash := strings.Cut(version, "+")
		if hasHash && !integrity.MatchString(hash) {
			r.issue(name, src, "unsupported_expression")
			return
		}
		r.add(name, src, version, exact)
	}
}
