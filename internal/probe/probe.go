// Package probe resolves commands in an explicit, ordered list of absolute
// directories. Only trusted native runtimes may be queried. The parent PATH is unchanged.
package probe

import (
	"errors"
	"os"
)

var ErrUnsupported = errors.New("expected a simple name and absolute search directories")

type File struct {
	Path string
	Info os.FileInfo
}

// Measurement represents a successfully resolved and versioned program.
type Measurement struct {
	File
	Version string
}

type Difference struct {
	PathChanged, FileChanged, VersionChanged bool
}

// Compare only complete measurements. A shim can change versions without
// changing files, and multiple paths can refer to one file.
func Compare(a, b Measurement) Difference {
	return Difference{
		PathChanged:    a.Path != b.Path,
		FileChanged:    !os.SameFile(a.Info, b.Info),
		VersionChanged: a.Version != b.Version,
	}
}
