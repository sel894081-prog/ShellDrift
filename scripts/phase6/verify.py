"""Run native CLI timing and privacy checks in disposable POSIX projects."""
import json
import os
from pathlib import Path
import platform
import shutil
from statistics import median
import subprocess
import sys
import tempfile
from time import perf_counter_ns

BINARY = Path(sys.argv[1] if len(sys.argv) > 1 else "bin/shelldrift").resolve(strict=True)
SECRET = "NO_LEAK_PHASE6_92bac"
RUNS = 20
MAC = sys.platform == "darwin"
GIT_ONLY = MAC and "--git-only" in sys.argv
TOOL = "git" if GIT_ONLY else "python3"


def main(root):
    project = root / ("Örnek proje " + SECRET)
    home = root / ("home " + SECRET)
    project.mkdir()
    home.mkdir()
    (project / ".git").mkdir()
    (project / ".env").write_text("PASSWORD=" + SECRET)
    (project / "pyproject.toml").write_text('[project]\nrequires-python=">=3"\n# ' + SECRET)
    paths = ["/usr/bin", "/bin"]
    if GIT_ONLY:
        paths = ["/opt/homebrew/opt/git/bin", "/usr/local/opt/git/bin"] + paths
    elif MAC:
        paths = ["/opt/homebrew/bin", "/opt/anaconda3/bin",
                 str(Path.home() / ".cache/codex-runtimes/codex-primary-runtime/dependencies/bin/fallback")] + paths
        (project / "package.json").write_text(json.dumps({
            "engines": {"node": ">=16", "npm": ">=6"}, "scripts": {"preinstall": SECRET}}))
        (project / "pnpm-lock.yaml").touch()
    env = {"HOME": str(home), "XDG_CONFIG_HOME": str(home / "config"),
           "PATH": os.pathsep.join(paths), "LC_ALL": "C", "HISTFILE": "/dev/null",
           "FAKE_API_KEY": SECRET, "NODE_OPTIONS": "--require=" + SECRET, "PYTHONPATH": SECRET}
    private = [SECRET.encode(), str(root).encode(), str(Path.home()).encode()]

    def execute(args, *, code=0, payload=None, path=None):
        start = perf_counter_ns()
        p = subprocess.run(args, cwd=project, env=env if path is None else dict(env, PATH=path),
                           input=payload, capture_output=True, timeout=12)
        ms = (perf_counter_ns() - start) / 1e6
        assert not any(x in p.stdout + p.stderr for x in private), "private output"
        assert p.returncode == code, (p.returncode, code, p.stdout[:140])
        return ms, p.stdout

    def cli(*args, **kw):
        return execute([BINARY, *args], **kw)

    def measure(label, args, expected, **kw):
        samples = []
        for i in range(RUNS + 1):
            ms, raw = cli(*args, **kw)
            if expected:
                result = json.loads(raw)
                assert result["result"] == expected
                if expected == "MATCH" and "--tool" not in args:
                    assert all(r["current"]["state"] in ("ok", "not_on_path") for r in result["tools"])
            elif args[0] == "hook":
                assert not raw
            samples.append(ms)
        warm = samples[1:]
        print(f"{label:16} {samples[0]:8.2f} {median(warm):8.2f} {sorted(warm)[18]:8.2f} {max(warm):8.2f}")

    print(platform.system(), platform.machine(), "first / median / p95 / max (ms), 20 repeats")
    measure("startup", ["--version"], None)
    ms, raw = cli("baseline", "--source", "simulation", "--json", *(["--tool", "git"] if GIT_ONLY else []))
    baseline = json.loads(raw)
    assert baseline["result"] == "REFERENCE_SAVED"
    print("baseline", baseline["current"]["arch"], round(ms, 2), [(row["name"], row["current"]["state"]) for row in baseline["tools"]])
    measure("status", ["status", "--json"], "REFERENCE_READY")
    measure("single", ["check", "--tool", TOOL, "--strict", "--json"], "MATCH")
    measure("full", ["check", "--strict", "--json"], "MATCH")
    event = {"hook_event_name": "SessionStart", "cwd": str(project), "session_id": SECRET}
    hook = ["hook", "codex", "--shelldrift-v1"]
    measure("session hook", hook, None, payload=json.dumps(event).encode())
    event.update(hook_event_name="PostToolUse", tool_name="Bash", tool_input={"command": TOOL + " " + SECRET},
                 tool_response={"exit_code": 1, "stderr": SECRET + "\ncommand not found: " + TOOL})
    msg = cli(*hook, payload=json.dumps(event).encode())[1]
    assert ("explain " + TOOL).encode() in msg
    assert not cli(*hook, payload=json.dumps(event).encode())[1]

    # Never run an unknown wrapper, even when it would sleep or print a secret.
    slow = project / "bin"
    slow.mkdir()
    (slow / TOOL).write_text("#!/bin/sh\n: > ran\necho " + SECRET + " >&2\n/bin/sleep 5\n")
    (slow / TOOL).chmod(0o700)
    measure("slow skipped", ["check", "--tool", TOOL, "--json"], "INCOMPLETE",
            path=str(slow), code=2)
    assert b"path_only" in cli("check", "--tool", TOOL, path=str(slow), code=2)[1]
    assert not (project / "ran").exists()
    cli("check", "--tool", SECRET, "--json", code=2)
    cli("check", "--strict")
    for shell, flags in [("bash", ["--noprofile", "--norc"]), ("zsh", ["-f"])]:
        program = shutil.which(shell, path="/usr/bin:/bin")
        if not program:
            print(shell, "unavailable")
            continue
        for interactive in [False, True]:
            command = ('case "$-" in *i*) v=interactive;; *) v=batch;; esac; '
                       'printf "%s\\n" "$v"; exec "$1" check --strict --json')
            _, data = execute([program, *flags, *(["-i"] if interactive else []),
                               "-c", command, shell, BINARY])
            mode, result = data.split(b"\n", 1)
            assert mode == (b"interactive" if interactive else b"batch")
            assert json.loads(result)["result"] == "MATCH"
            print(shell, mode.decode(), "MATCH")
    for file in home.rglob("*"):
        if file.is_file():
            assert not any(x in file.read_bytes() for x in private), "private data stored"
    print("PASS privacy, non-execution, hook deduplication")


if __name__ == "__main__":
    if not __debug__ or sys.platform not in ("darwin", "linux"):
        raise SystemExit("Requires Python assertions and a macOS or Linux host.")
    with tempfile.TemporaryDirectory() as temp:
        main(Path(temp).resolve())
