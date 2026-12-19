package probe

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSystemPython(t *testing.T) {
	const bin = "/usr/bin/python3"
	if _, err := os.Stat(bin); os.IsNotExist(err) {
		t.Skip("system Python unavailable")
	}
	got := Inspect("python3", "/usr/bin", t.TempDir(), t.TempDir())
	if got.State != OK || !got.Valid() {
		t.Fatal(got)
	}
	cmd := exec.Command(bin, "-I", "-S", "--version")
	data, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(data)) != "Python "+got.Version {
		t.Fatal("independent Python version mismatch")
	}
}
