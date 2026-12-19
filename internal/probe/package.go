package probe

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"shelldrift.local/shelldrift/internal/project"
)

var managerLink = regexp.MustCompile(`^/(opt/homebrew|usr/local)/(opt/(node(@[0-9]+)?|pnpm(@[0-9]+)?)/)?bin/(pnpm|npm)$`)
var managerScript = regexp.MustCompile(`^/(opt/homebrew|usr/local)/(Cellar/(node|pnpm)(@[0-9]+)?/[0-9._]+/(libexec/)?)?lib/node_modules/(npm/bin/npm-cli\.js|pnpm/bin/pnpm\.(cjs|mjs|js))$`)

func packagePath(name, path string, target bool) bool {
	return !target && managerLink.MatchString(path) && filepath.Base(path) == name ||
		managerScript.MatchString(path) && filepath.Base(filepath.Dir(filepath.Dir(path))) == name
}

// A local installation's manifest describes the installed package. Never
// invoke npm, pnpm, Corepack, or a version-selecting package wrapper.
func packageVersion(name, selected, target, root string) (string, State) {
	entry := target
	switch {
	case strings.HasSuffix(target, "/node_modules/corepack/dist/"+name+".js"):
		return "", Corepack
	case runtime.GOOS == "linux" && name == "npm" && linuxPath(name, selected, false) && linuxPath(name, target, true):
	case packagePath(name, selected, false) && packagePath(name, target, true):
	case name == "pnpm" && selected == target && strings.HasSuffix(target, "/.cache/codex-runtimes/codex-primary-runtime/dependencies/bin/fallback/pnpm"):
		// Recognize the exact reviewed forwarder. Changed scripts stay path-only.
		const wrapper = "cbed0a17e28f10bc29cfd6ea913043aac47a3169ed39a6e5290f0b4b1cc7dae8"
		data, ok := project.ReadFile(target)
		sum := sha256.Sum256(data)
		if !ok || hex.EncodeToString(sum[:]) != wrapper {
			return "", Untrusted
		}
		entry = filepath.Join(filepath.Dir(target), "../../node/node_modules/pnpm/bin/pnpm.mjs")
	default:
		return "", Untrusted
	}
	return readPackage(name, entry, root)
}

func readPackage(name, entry, root string) (string, State) {
	canonical, err := filepath.EvalSymlinks(entry)
	if err != nil || entry != canonical || Inside(root, canonical) {
		return "", Untrusted
	}
	if info, err := os.Stat(entry); err != nil || !info.Mode().IsRegular() {
		return "", Untrusted
	}
	dir := filepath.Dir(filepath.Dir(entry))
	data, ok := project.ReadFile(filepath.Join(dir, "package.json"))
	if !ok {
		return "", Untrusted
	}
	var meta struct {
		Name    string            `json:"name"`
		Version string            `json:"version"`
		Bin     map[string]string `json:"bin"`
	}
	if json.Unmarshal(data, &meta) != nil || meta.Name != name || !versionRE.MatchString(meta.Version) ||
		filepath.Join(dir, meta.Bin[name]) != entry {
		return "", Invalid
	}
	return meta.Version, OK
}
