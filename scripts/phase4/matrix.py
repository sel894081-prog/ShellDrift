#!/opt/homebrew/bin/python3 -I
"""Disposable macOS test harness. Receives the real, unmodified PATH check on stdin."""
import json
import os
from pathlib import Path
import subprocess
import sys

live = Path.cwd()
root = live.parent
fixed = root / "controlled"
binary = str(live / "shelldrift")
source = sys.argv[1]
assert source in ("codex", "claude", "simulation")
assert live.name == "Örnek proje" and root.name.startswith("shelldrift-stage4.")
home = str(root / "state")
base = "/opt/homebrew/bin:/opt/anaconda3/bin:/usr/bin:/bin"
old = "/opt/homebrew/opt/node@20/bin"
fallback = os.path.expanduser("~/.cache/codex-runtimes/codex-primary-runtime/dependencies/bin/fallback")
normal = f"/opt/homebrew/bin:/opt/anaconda3/bin:{fallback}:/usr/bin:/bin"


def run(args, env, directory=fixed):
    return subprocess.run(args, cwd=directory, env=env, capture_output=True, text=True, timeout=20)


def rows(data):
    return {item["name"]: item for item in data["tools"]}


def version(reading):
    return reading.get("version", reading["state"])


def record(case, data, result=None, code=None, witness=None):
    actual = data["exit_code"]
    if code is not None and (actual != code or data["result"] != result):
        raise SystemExit(f"{case}: unexpected {data['result']} ({actual})")
    current = data.get("current", {})
    ref = data.get("reference", {})
    if current and (current["declared_source"] != source or current["project_id"] != ref["project_id"]):
        raise SystemExit(f"{case}: wrong source or project")
    print(json.dumps({
        "case": case, "result": data["result"], "exit": actual,
        "pid": current.get("pid"), "ref_pid": ref.get("pid"),
        "tools": {name: [version(row["reference"]), version(row["current"]), row["level"]]
                  for name, row in rows(data).items() if "current" in row},
        "witness": witness
    }, separators=(",", ":")), flush=True)


def check(case, path, name, result, code, directory=fixed, **extra):
    env = {"HOME": home, "PATH": path, "LC_ALL": "C", **extra}
    proc = run([binary, "check", "--strict", "--json", "--source", source, "--tool", name], env, directory)
    data = json.loads(proc.stdout)
    assert proc.returncode == data["exit_code"]
    witness = None
    if data.get("current"):
        # A separate shell selects by name. Only execute the known test runtimes.
        command = {"node": "node", "python": "python", "pnpm": "pnpm"}[name]
        selected = run(["/bin/sh", "-c", "command -v " + command], env, directory)
        path_found = selected.stdout.strip()
        reading = rows(data)[name]["current"]
        if case in ("equal", "old-node", "restored"):
            assert path_found == (old + "/node" if case == "old-node" else "/opt/homebrew/bin/node")
            witness = run(["/bin/sh", "-c", "node --version"], env).stdout.strip()
            assert witness == "v" + reading["version"] and path_found == reading["path"]
        elif case == "venv":
            assert path_found == str(fixed / "venv/bin/python") and reading["virtual_env_set"]
            assert reading["state"] == "path_only"
            witness = run(["/bin/sh", "-c", "python -I -c 'import sys;print(sys.prefix != sys.base_prefix)'"], env).stdout.strip()
            assert witness == "True"
        elif case == "missing-pnpm":
            assert selected.returncode != 0 and reading["state"] == "not_on_path"
            witness = "not found"
        elif case == "permission":
            assert reading["state"] == "permission_denied"
            assert not os.access(fixed / "blocked/node", os.X_OK)
            witness = "non-executable"
    record(case, data, result, code, witness)


natural = json.load(sys.stdin)
assert natural["exit_code"] == int(sys.argv[2])
if not natural.get("current"):
    raise SystemExit("No live reference: " + natural["result"])
# Verify the reported python3 choice without dumping arbitrary executable paths.
ambient = {"PATH": os.environ.get("PATH", ""), "LC_ALL": "C", "HOME": home}
selection = run(["/bin/sh", "-c", "command -v python3"], ambient, live).stdout.strip()
observed_python = None
if selection in ("/opt/homebrew/bin/python3", "/opt/anaconda3/bin/python3"):
    observed_python = run(["/bin/sh", "-c", "python3 -I -S --version"], ambient, live).stdout.strip()
    py = rows(natural)["python3"]["current"]
    assert selection == py["path"] and observed_python == "Python " + py["version"]
pnpm_found = run(["/bin/sh", "-c", "command -v pnpm"], ambient, live).returncode == 0
assert pnpm_found == bool(rows(natural)["pnpm"]["current"].get("path"))
record("natural", natural, witness={"python3": observed_python, "pnpm_found": pnpm_found})
check("equal", normal, "node", "MATCH", 0)
check("old-node", old + ":" + normal, "node", "DIFFERENCES", 1)
check("restored", normal, "node", "MATCH", 0)
check("venv", str(fixed / "venv/bin") + ":" + base, "python", "INCOMPLETE", 2,
      VIRTUAL_ENV=str(fixed / "venv"))
check("missing-pnpm", "/usr/bin:/bin", "pnpm", "DIFFERENCES", 1)
check("permission", str(fixed / "blocked"), "node", "INCOMPLETE", 2)
check("subdir", base, "node", "PROJECT_MISMATCH", 2, fixed / "sub")
check("other-project", base, "node", "REFERENCE_MISSING", 2, root / "other")

# Exercise npm's own PATH injection. The fixture has no downloads, no external
# packages and one known script. Ignore all pre/post scripts and user config.
npm_env = {"SHELLDRIFT_TEST_SOURCE": source, "PATH": base, "HOME": home, "LC_ALL": "C",
           "npm_config_userconfig": "/dev/null",
           "npm_config_globalconfig": str(root / "empty-global-config"), "npm_config_logs_max": "0",
           "npm_config_update_notifier": "false", "npm_config_offline": "true"}
proc = run(["/opt/homebrew/bin/npm", "--silent", "--ignore-scripts", "run", "observe"], npm_env)
if not proc.stdout:
    raise SystemExit(f"npm fixture returned {proc.returncode} without a report")
selected, observed, report = proc.stdout.strip().splitlines()[-3:]
assert selected == str(fixed / "node_modules/.bin/node")
data = json.loads(report)
assert proc.returncode == data["exit_code"] == 2
assert rows(data)["node"]["current"]["state"] == "path_only"
assert observed.startswith("v20.")
record("npm-run", data, "INCOMPLETE", 2, observed)
