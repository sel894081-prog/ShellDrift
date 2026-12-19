"""Exercise project automation locally on macOS. Both clients are simulated."""
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import shutil
from statistics import median
import subprocess
from tempfile import TemporaryDirectory
from time import perf_counter

source = Path(__file__).resolve().parents[2] / "bin/shelldrift"
clients = {"claude": ".claude/settings.local.json", "codex": ".codex/hooks.json"}
fixture = "FAKE_SECRET_5"


def exercise(root, name):
    project = root / name
    project.mkdir()
    binary = root / "Örnek 'tool" / "shelldrift"
    env = {"HOME": str(root / "state"), "PATH": "/opt/homebrew/bin:/usr/bin:/bin"}
    (project / ".node-version").write_text("26\n")
    settings = project / clients["claude"]
    settings.parent.mkdir()
    initial = {"env": {"KEEP": fixture}, "hooks": {"Stop": [{"hooks": [
        {"type": "command", "command": "echo preserved"}]}]}}
    settings.write_text(json.dumps(initial))

    def invoke(*args, expected=0, path=None):
        call = subprocess.run([binary, *args, "--json"], cwd=project, text=True,
                              capture_output=True, timeout=5,
                              env=env if not path else dict(env, PATH=path))
        assert call.returncode == expected and fixture not in call.stdout + call.stderr
        return json.loads(call.stdout)

    assert invoke("install", "all")["result"] == "PREVIEW"
    assert not (project / clients["codex"]).exists()
    assert invoke("install", "all", "--apply")["result"] == "APPLIED"
    assert invoke("install", "all", "--apply")["result"] == "UNCHANGED"
    assert invoke("baseline", "--source", "simulation", "--tool", "node")["result"] == "REFERENCE_SAVED"
    status = invoke("doctor")
    assert status["reference"] == "READY"
    assert all(not item["on_path"] for item in invoke("doctor", path="/nonexistent")["clients"])
    durations = []
    for client, location in clients.items():
        config = json.loads((project / location).read_text())
        error_event = "PostToolUseFailure" if client == "claude" else "PostToolUse"

        def hook(event, command="node test", disabled=False):
            rule = config["hooks"][event][0]["hooks"][0]
            data = {"cwd": str(project), "session_id": fixture, "hook_event_name": event,
                    "tool_name": "Bash", "tool_input": {"command": command},
                    "tool_response": {"exit_code": 127, "stderr": "node: command not found"},
                    "error": "Exit code 127\nnode: command not found\n" + fixture}
            # Execute only rules generated here in an isolated project. No Node on the hook PATH.
            start = perf_counter()
            result = subprocess.run(["/bin/sh", "-c", rule["command"]], cwd=project,
                                    input=json.dumps(data), capture_output=True, text=True,
                                    env=dict(env, PATH="/nonexistent",
                                             SHELLDRIFT_DISABLE_HOOKS=str(int(disabled))),
                                    timeout=rule["timeout"])
            durations.append(1000 * (perf_counter() - start))
            assert result.returncode == 0 and not result.stderr and fixture not in result.stdout
            if not result.stdout:
                return ""
            msg = json.loads(result.stdout)
            assert set(msg) == {"hookSpecificOutput"}
            assert msg["hookSpecificOutput"]["hookEventName"] == event
            return msg["hookSpecificOutput"]["additionalContext"]

        assert not hook("SessionStart")
        assert not hook("PreToolUse", disabled=True)
        assert not hook("PreToolUse", "shelldrift check")
        assert "check --tool node" in hook("PreToolUse")
        for _ in range(10):
            assert not hook("PreToolUse")
        assert "explain node" in hook(error_event)
        assert not hook(error_event)

    assert invoke("uninstall", "all")["result"] == "PREVIEW"
    assert invoke("uninstall", "all", "--apply")["result"] == "APPLIED"
    assert invoke("uninstall", "all", "--apply")["result"] == "UNCHANGED"
    assert json.loads(settings.read_text()) == initial
    assert not (project / clients["codex"]).exists()
    old = "/opt/homebrew/opt/node@20/bin:" + env["PATH"]
    assert invoke("check", "--strict", path=old, expected=1)["result"] == "DIFFERENCES"
    assert invoke("check", "--strict")["result"] == "MATCH"
    return durations


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run without Python optimization so assertions stay active.")
    with TemporaryDirectory() as base:
        root = Path(base).resolve()
        (root / "state").mkdir()
        binary_dir = root / "Örnek 'tool"
        binary_dir.mkdir()
        shutil.copy2(source, binary_dir / "shelldrift")
        with ThreadPoolExecutor(max_workers=2) as pool:
            times = sum(pool.map(lambda project: exercise(root, project), ["Proje A", "Proje B"]), [])
        for path in (root / "state").rglob("*"):
            if path.is_file():
                assert fixture.encode() not in path.read_bytes()
        print(f"PASS: 2 projects, {len(times)} simulated hook calls, "
              f"median {median(times):.1f} ms, max {max(times):.1f} ms")
