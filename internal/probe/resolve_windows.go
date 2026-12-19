package probe

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"shelldrift.local/shelldrift/internal/platform"
)

// Search only explicit PATH entries, never an implicit current directory.
// This is a process-level search, not PowerShell's alias or script lookup.
func Resolve(name, path string) (File, error) {
	if !Known(name) {
		return File{}, ErrUnsupported
	}
	extensions := strings.ToLower(os.Getenv("PATHEXT"))
	if extensions == "" {
		extensions = ".com;.exe;.bat;.cmd"
	}
	exts := strings.Split(extensions, ";")
	if len(exts) > 64 {
		return File{}, ErrUnsupported
	}
	blocked := false
	for _, dir := range filepath.SplitList(path) {
		if !platform.LocalDrive(dir) || strings.Contains(filepath.ToSlash(dir)+"/", "/../") {
			return File{}, ErrUnsupported
		}
		for _, ext := range exts {
			if ext == "" {
				continue
			}
			if len(ext) < 2 || len(ext) > 16 || ext[0] != '.' || strings.ContainsAny(ext[1:], "./\\: \t") {
				return File{}, ErrUnsupported
			}
			candidate := filepath.Join(dir, name+ext)
			info, err := os.Lstat(candidate)
			switch {
			case errors.Is(err, os.ErrNotExist):
				continue
			case errors.Is(err, os.ErrPermission):
				blocked = true
				continue
			case err != nil:
				return File{}, err
			case info.Mode()&os.ModeSymlink != 0:
				return File{}, ErrUnsupported
			case info.Mode().IsRegular():
				return File{Path: candidate, Info: info}, nil
			}
		}
	}
	if blocked {
		return File{}, os.ErrPermission
	}
	return File{}, exec.ErrNotFound
}

// Read just the installed Node executable's bounded version resource.
// Do not run scripts, Store aliases, package managers or any Windows binary.
func readVersion(r *Reading, f File, target, root string) {
	if r.Name != "node" {
		return
	}
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return
	}
	expected := filepath.Join(dir, "nodejs", "node.exe")
	if !strings.EqualFold(f.Path, expected) || !strings.EqualFold(target, expected) {
		return
	}
	var unused windows.Handle
	n, err := windows.GetFileVersionInfoSize(target, &unused)
	if err != nil || n == 0 || n > 1<<20 {
		return
	}
	data := make([]byte, n)
	ptr := unsafe.Pointer(&data[0])
	if windows.GetFileVersionInfo(target, 0, n, ptr) != nil {
		return
	}
	var info *windows.VS_FIXEDFILEINFO
	var size uint32
	if windows.VerQueryValue(ptr, "\\", unsafe.Pointer(&info), &size) != nil || info == nil || uintptr(size) < unsafe.Sizeof(*info) || info.Signature != 0xfeef04bd {
		return
	}
	v := fmt.Sprintf("%d.%d.%d", info.FileVersionMS>>16, info.FileVersionMS&65535, info.FileVersionLS>>16)
	if versionRE.MatchString(v) {
		r.State = OK
		r.Version = v
		r.FileVersion = true
	}
}
