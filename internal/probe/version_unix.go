//go:build !windows

package probe

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"shelldrift.local/shelldrift/internal/platform"
)

func readVersion(r *Reading, f File, target, root string) {
	name := r.Name
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return
	}
	if (name == "npm" || name == "pnpm") && strings.HasSuffix(target, "/node_modules/corepack/dist/"+name+".js") {
		r.State = Corepack
		return
	}
	if runtime.GOOS == "linux" && (!linuxPath(name, f.Path, false) || !linuxPath(name, target, true)) {
		return
	}
	if runtime.GOOS == "darwin" && (linuxPath(name, f.Path, false) || linuxPath(name, target, true)) {
		return
	}
	if name == "npm" || name == "pnpm" {
		r.Version, r.State = packageVersion(name, f.Path, target, root)
		r.Manifest = r.State == OK
		return
	}
	if !allowedPath(name, f.Path, false) || !allowedPath(name, target, true) || !trustedBinary(target, f.Info) {
		return
	}
	args := []string{"--version"}
	if strings.HasPrefix(name, "python") {
		args = []string{"-I", "-S", "--version"}
	}
	r.Version, r.State = query(name, target, args, 2*time.Second)
}

// Trust the local administrator and the current user's own managed installations.
// Check the complete canonical directory chain and require a native file.
func trustedBinary(path string, original os.FileInfo) bool {
	for p := path; p != "/"; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		stat := info.Sys().(*syscall.Stat_t)
		if stat.Uid != 0 && (runtime.GOOS != "darwin" || int(stat.Uid) != os.Geteuid()) {
			return false
		}
		if info.Mode().Perm()&0002 != 0 || (info.Mode().Perm()&0020 != 0 && (runtime.GOOS != "darwin" || (stat.Gid != 80 && stat.Gid != 0))) {
			return false
		}
		if p == path && (!info.Mode().IsRegular() || !os.SameFile(original, info)) {
			return false
		}
	}
	file, err := platform.OpenRegular(path)
	if err != nil {
		return false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(original, opened) {
		return false
	}
	var magic [4]byte
	_, err = file.Read(magic[:])
	if runtime.GOOS == "linux" {
		return err == nil && string(magic[:]) == "\x7fELF"
	}
	return err == nil && (string(magic[:]) == "\xcf\xfa\xed\xfe" || string(magic[:]) == "\xca\xfe\xba\xbe")
}
