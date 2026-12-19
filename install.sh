#!/bin/sh
# Install from the source tree or an extracted ShellDrift archive.
set -eu
umask 077
here=$(CDPATH= cd -P "$(dirname "$0")" && pwd)
case ${HOME:-} in /*) ;; *) echo "An absolute HOME is required." >&2; exit 1 ;; esac
dest="$HOME/.local/opt/shelldrift"
mkdir -p "$HOME/.local/opt"
if ! mkdir "$dest"; then
  echo "Cannot create the installation directory. Existing installations are never overwritten." >&2
  exit 1
fi
cleanup() {
  rm -f "$dest/.installing"
  rmdir "$dest" 2>/dev/null || :
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
if [ -f "$here/go.mod" ]; then
  (cd "$here" && CGO_ENABLED=0 go build -mod=readonly -buildvcs=false -trimpath -ldflags="-s -w" -o "$dest/.installing" ./cmd/shelldrift)
else
  cp "$here/shelldrift" "$dest/.installing"
fi
chmod 700 "$dest/.installing"
"$dest/.installing" --version
mv "$dest/.installing" "$dest/shelldrift"
trap - EXIT HUP INT TERM
printf '%s\n' 'Installed at $HOME/.local/opt/shelldrift/shelldrift' 'Try "$HOME/.local/opt/shelldrift/shelldrift" demo'
