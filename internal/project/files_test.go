package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func declarations(t *testing.T, files map[string]string) Requirements {
	t.Helper()
	dir := t.TempDir()
	r := Requirements{}
	for name, body := range files {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		r.Read(file)
	}
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data), "SECRET") {
		t.Fatal("private input disclosed")
	}
	return r
}

func TestSixSources(t *testing.T) {
	r := declarations(t, map[string]string{
		".nvmrc":          "v22\n",
		".node-version":   "22.4.0",
		".python-version": "3.12",
		"pyproject.toml":  "[project]\nrequires-python = '>=3.11,<3.13' # SECRET\n[tool.other]\nsecret='SECRET'\n",
		".tool-versions":  "nodejs 22.4.0 # comment\npython 3.12.5\ngit 2.56.0\nother SECRET",
		"package.json":    `{"scripts":{"preinstall":"SECRET"},"engines":{"node":"^22.3.0","npm":"10.x","pnpm":">=9"},"packageManager":"pnpm@9.15.0+sha512.abc123"}`,
	})
	for tool, version := range map[string]string{"node": "22.4.0", "python": "3.12.5", "python3": "3.12.5", "git": "2.56.0", "npm": "10.2.1", "pnpm": "9.15.0"} {
		if fit := r.For(tool).Evaluate(version); fit != "PASS" {
			t.Errorf("%s: %s %v", tool, fit, r.For(tool))
		}
	}
	if len(r["node"]) != 4 || len(r["python"]) != 3 || len(r["pnpm"]) != 2 || r["pnpm"].Evaluate("9.15.1") != "FAIL" {
		t.Fatal(r)
	}
}

func TestMalformedData(t *testing.T) {
	for _, test := range []struct{ file, body, tool string }{
		{"package.json", `{"engines":{"node":"20","node":"22"}}`, "node"},
		{"package.json", `{"name":"SECRET"} //!`, "node"},
		{"package.json", `{"engines":{"node":123}}`, "node"},
		{"package.json", `{"packageManager":"pnpm@SECRET"}`, "pnpm"},
		{"package.json", `{"packageManager":"npm@10.0.0+SECRET"}`, "npm"},
		{"package.json", `{"packageManager":"yarn@1.0.0"}`, "node"},
		{"pyproject.toml", "[project]\nrequires-python = ['SECRET']", "python"},
		{"pyproject.toml", "[project", "python"},
		{".tool-versions", "python 3.10.1 3.11.2", "python"},
		{".tool-versions", "nodejs 20.0.0\nnodejs 22.0.0", "node"},
		{".nvmrc", strings.Repeat("S", 256*1024+1), "node"},
	} {
		r := declarations(t, map[string]string{test.file: test.body})
		if r.For(test.tool).Evaluate("20.0.0") != "UNKNOWN" {
			t.Errorf("%s %s", test.file, test.tool)
		}
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "data"), []byte("20"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".nvmrc")
	if err := os.Symlink("data", path); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("symlink unavailable")
		}
		t.Fatal(err)
	}
	r := Requirements{}
	r.Read(path)
	if r["node"].Evaluate("20.0.0") != "UNKNOWN" {
		t.Fatal("symlink followed")
	}
}
