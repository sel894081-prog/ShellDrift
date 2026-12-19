package compare

import (
	"os"
	"path/filepath"
	"testing"

	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/project"
)

func TestDiagnosis(t *testing.T) {
	for _, tc := range []struct{ expr, pin, ref, cur, id, level string }{
		{">=20", "", "20.1.0", "22.0.0", "RUNTIME_VERSION_MISMATCH", "INFO"},
		{">=20", "", "20.1.0", "20.1.0", "", "PASS"},
		{"22.x", "", "22.1.0", "18.2.0", "PROJECT_VERSION_MISMATCH", "ERROR"},
		{"22.x", "", "18.2.0", "18.2.0", "PROJECT_VERSION_MISMATCH", "ERROR"},
		{"22.x", "", "18.2.0", "22.4.1", "REFERENCE_VERSION_MISMATCH", "WARNING"},
		{">=22", "20", "20.2.0", "20.1.0", "REQUIREMENT_CONFLICT", "UNKNOWN"},
		{"latest", "", "22.1.0", "18.2.0", "REQUIREMENT_UNKNOWN", "UNKNOWN"},
	} {
		root := t.TempDir()
		req := project.Requirements{}
		for file, data := range map[string]string{"package.json": `{"engines":{"node":"` + tc.expr + `"}}`, ".nvmrc": tc.pin} {
			if data == "" {
				continue
			}
			path := filepath.Join(root, file)
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			req.Read(path)
		}
		a := probe.Reading{Name: "node", State: probe.OK, Version: tc.ref}
		b := a
		b.Version = tc.cur
		row := Inspect(&a, &b, 0, false)
		row.Assess(req.For("node"), false)
		if row.Severity() != tc.level {
			t.Fatal(tc, row)
		}
		found := tc.id == ""
		for _, f := range row.Findings {
			if f.ID == tc.id {
				found = true
			}
			if f.Evidence == "" || f.PossibleCause == "" || f.Suggestion == "" || f.Verify == "" {
				t.Fatal(f)
			}
		}
		if !found {
			t.Fatal(tc, row)
		}
	}
}

func TestCorepackAndPythonAlias(t *testing.T) {
	a := probe.Reading{Name: "pnpm", State: probe.OK, Version: "9.0.0", Manifest: true}
	b := probe.Reading{Name: "pnpm", State: probe.Corepack}
	row := Inspect(&a, &b, 0, true)
	if row.Severity() != "UNKNOWN" || row.Findings[0].ID != "PROBE_UNAVAILABLE" {
		t.Fatal(row)
	}
	py := probe.Reading{Name: "python", State: probe.Missing}
	path := filepath.Join(t.TempDir(), ".python-version")
	if err := os.WriteFile(path, []byte("3.12"), 0600); err != nil {
		t.Fatal(err)
	}
	rules := project.Requirements{}
	rules.Read(path)
	for alias, want := range map[bool]string{true: "INFO", false: "ERROR"} {
		row := Inspect(&py, &py, 0, false)
		row.Assess(rules.For("python"), alias)
		if row.Severity() != want {
			t.Fatal(row)
		}
	}
}
