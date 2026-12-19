package compare

import (
	"shelldrift.local/shelldrift/internal/probe"
	"strings"
	"testing"
)

func TestClassification(t *testing.T) {
	ref := probe.Reading{Name: "node", State: probe.OK, Path: "A", FileID: "a", Version: "22.0.0", Position: 1}
	cur := ref
	if len(Inspect(&ref, &cur, 1, true).Findings) != 0 {
		t.Fatal("false alarm")
	}
	cur.Version = "20.0.0"
	got := Inspect(&ref, &cur, 1, true).Findings
	if len(got) != 1 || got[0].ID != "RUNTIME_VERSION_MISMATCH" || got[0].Level != "INFO" {
		t.Fatal(got)
	}
	cur = ref
	cur.Path = "B"
	got = Inspect(&ref, &cur, 2, true).Findings
	if len(got) != 1 || !strings.Contains(got[0].Evidence, "same recorded") || !strings.Contains(got[0].PossibleCause, "precedes") {
		t.Fatal(got)
	}
	cur.FileID = "b"
	got = Inspect(&ref, &cur, 0, true).Findings
	if !strings.Contains(got[0].PossibleCause, "absent") {
		t.Fatal(got)
	}
	cur = probe.Reading{Name: "node", State: probe.Missing}
	for required, want := range map[bool]string{true: "ERROR", false: "WARNING"} {
		got = Inspect(&ref, &cur, 0, required).Findings
		if len(got) != 1 || got[0].ID != "TOOL_NOT_ON_PATH" || got[0].Level != want {
			t.Fatal(got)
		}
	}
	if len(Inspect(&cur, &cur, 0, false).Findings) != 0 {
		t.Fatal("both missing optional")
	}
	cur = probe.Reading{Name: "node", State: probe.Denied}
	if got := Inspect(&ref, &cur, 0, true).Findings; len(got) != 1 || got[0].Level != "UNKNOWN" {
		t.Fatal(got)
	}
	ref.Name = "python3"
	cur = ref
	cur.VirtualEnv = true
	if got := Inspect(&ref, &cur, 0, true).Findings; len(got) != 1 || got[0].ID != "VIRTUAL_ENV_MISMATCH" {
		t.Fatal(got)
	}
}
