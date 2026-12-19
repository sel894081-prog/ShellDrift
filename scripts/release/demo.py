"""Capture a controlled Node mismatch using real installations and an isolated HOME."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

binary = Path(sys.argv[1] if len(sys.argv) > 1 else "bin/shelldrift").resolve(strict=True)
normal = "/opt/homebrew/bin:/usr/bin:/bin"
older = "/opt/homebrew/opt/node@20/bin:" + normal


def record(base):
    project = base / "demo"
    project.mkdir()
    (project / "package.json").write_text('{"engines":{"node":">=22 <27"}}')
    home = base / "state"
    home.mkdir()

    def call(path, *args, code=0):
        p = subprocess.run([binary, *args], env={"HOME": str(home), "PATH": path, "LC_ALL": "C"},
                           cwd=project, text=True, capture_output=True, timeout=12)
        if p.returncode != code or p.stderr or str(base) in p.stdout:
            raise RuntimeError(f"Unexpected result for {args[0]} (exit {p.returncode})")
        return p.stdout.strip()

    ref = json.loads(call(normal, "baseline", "--tool", "node", "--source", "simulation", "--json"))
    check = ("check", "--strict", "--brief")
    mismatch = call(older, *check, code=1)
    explanation = call(older, "explain", "node")
    match = call(normal, *check)
    status = json.loads(call(normal, "status", "--json"))
    if (ref["current"] != status["reference"] or "PROJECT_VERSION_MISMATCH" not in explanation
            or "precedes" not in explanation or "MATCH" not in match):
        raise RuntimeError("Expected a path-order mismatch, then recovery with the same reference")
    call(normal, "baseline", "--remove")
    if "REFERENCE_MISSING" not in call(normal, "status", code=2):
        raise RuntimeError("Reference removal failed")
    return mismatch, explanation, match


with tempfile.TemporaryDirectory() as tmp:
    print("\n\n".join(record(Path(tmp).resolve())))
