#!/bin/sh
# Build disposable fixtures, never run checks in a user's working tree.
set -eu
umask 077
here=$(cd "$(dirname "$0")" && pwd -P)
binary="$here/../../bin/shelldrift"
python=/opt/homebrew/bin/python3
for exe in "$binary" "$python" /opt/homebrew/bin/node /opt/homebrew/opt/node@20/bin/node /opt/homebrew/bin/npm /opt/anaconda3/bin/python; do
  test -x "$exe" || { echo "Missing local test prerequisite: $exe" >&2; exit 1; }
done
root=$(mktemp -d /private/tmp/shelldrift-stage4.XXXXXXXX)
trap 'echo "Preparation failed. Inspect the temporary directory: $root" >&2' EXIT
live="$root/Örnek proje"
fixed="$root/controlled"
mkdir "$live" "$fixed" "$root/state" "$root/other" "$fixed/sub" "$fixed/blocked" "$fixed/node_modules" "$fixed/node_modules/.bin"
cp "$binary" "$live/shelldrift"
cp "$here/matrix.py" "$live/matrix"
cp "$here/probe.sh" "$live/probe"
chmod 700 "$live/probe"
chmod 700 "$live/matrix"
for dir in "$live" "$fixed"; do
  printf '%s\n' '{"private":true,"engines":{"node":">=22 <27","npm":">=10"}}' > "$dir/package.json"
  printf '%s\n' '[project]' 'requires-python = ">=3.12"' > "$dir/pyproject.toml"
  printf 'git 2\n' > "$dir/.tool-versions"
  touch "$dir/pnpm-lock.yaml"
done
# The only lifecycle command is this fixed, local test. No dependencies installed.
printf '%s\n' '{"private":true,"engines":{"node":">=22 <27","npm":">=10"},"scripts":{"observe":"command -v node && node --version && ../Örnek\\ proje/shelldrift check --tool node --source $SHELLDRIFT_TEST_SOURCE --strict --json"}}' > "$fixed/package.json"
ln -s /opt/homebrew/opt/node@20/bin/node "$fixed/node_modules/.bin/node"
touch "$fixed/blocked/node"
chmod 600 "$fixed/blocked/node"
"$python" -I -m venv --without-pip --symlinks "$fixed/venv"
# ShellDrift reads pnpm metadata without running the forwarder.
fallback="$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/bin/fallback"
controlled="/opt/homebrew/bin:/opt/anaconda3/bin:$fallback:/usr/bin:/bin"
(cd "$fixed" && HOME="$root/state" PATH="$controlled" "$live/shelldrift" baseline --source simulation --json) > "$root/control.json"
"$python" -I - "$root/control.json" <<'PY'
import json
import sys
with open(sys.argv[1]) as stream:
    tools = {row["name"]: row for row in json.load(stream)["tools"]}
for name in ("node", "python", "pnpm"):
    if tools[name]["current"]["state"] != "ok":
        sys.exit(f"Controlled baseline needs a measurable {name} on the fixture PATH.")
if tools["node"]["current_fit"] != "PASS":
    sys.exit("Controlled baseline needs Node >=22 <27.")
PY
trap - EXIT
printf '%s\n' "$live"
