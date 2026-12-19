//go:build !windows

package probe

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Resolve searches POSIX PATH. Reject relative entries and parent traversals:
// cleaning ".." across symlink boundaries could select the wrong executable.
func Resolve(name, path string) (File, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return File{}, ErrUnsupported
	}
	var blocked bool
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) || strings.Contains(dir+"/", "/../") {
			return File{}, ErrUnsupported
		}
		// Supplying a full path prevents LookPath from searching the host PATH.
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		switch {
		case errors.Is(err, os.ErrNotExist):
			continue
		case errors.Is(err, os.ErrPermission):
			blocked = true
			continue
		case err != nil:
			return File{}, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if _, err := exec.LookPath(candidate); err != nil {
			if !errors.Is(err, os.ErrPermission) {
				return File{}, err
			}
			blocked = true
			continue
		}
		return File{Path: candidate, Info: info}, nil
	}
	if blocked {
		return File{}, os.ErrPermission
	}
	return File{}, exec.ErrNotFound
}
