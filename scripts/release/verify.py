"""Check local release candidates. Only --install runs code from an archive."""
import argparse
import hashlib
import os
from pathlib import Path
import platform
import runpy
import stat
import subprocess
import sys
import tarfile
import tempfile
import zipfile

package = runpy.run_path(str(Path(__file__).with_name("package.py")))
ROOT = package["ROOT"]
TAG = package["version"]()
DIST = ROOT / "dist" / TAG


def require(ok, message):
    if not ok:
        raise ValueError(message)


def architecture(raw, system, arch):
    arm = arch == "arm64"

    def number(pos, size):
        return int.from_bytes(raw[pos:pos + size], "little")

    if system == "darwin":
        return raw[:4] == bytes.fromhex("cffaedfe") and number(4, 4) == (0x100000C if arm else 0x1000007)
    if system == "linux":
        return raw[:6] == b"\x7fELF\x02\x01" and number(18, 2) == (183 if arm else 62)
    pe = number(60, 4)
    return (raw[:2] == b"MZ" and raw[pe:pe + 4] == b"PE\0\0"
            and number(pe + 4, 2) == (0xAA64 if arm else 0x8664))


def contents(archive, name, system, arch):
    windows = system == "windows"
    exe = "shelldrift.exe" if windows else "shelldrift"
    wanted = {item: 0o644 for item in ("LICENSE", "THIRD_PARTY_NOTICES.txt", "QUICKSTART.md")}
    wanted[exe] = 0o755
    if not windows:
        wanted["install.sh"] = 0o755
    files = {}

    def accept(path, mode, read):
        item = path.removeprefix(name + "/")
        require(path == f"{name}/{item}" and item in wanted and item not in files, path)
        require(mode == wanted[item], f"Unexpected permissions on {path}")
        data = read()
        if item == exe:
            require(architecture(data, system, arch), f"Wrong target in {path}")
        else:
            require(data == (ROOT / item).read_bytes(), f"Stale file in {path}")
        files[item] = data

    if windows:
        with zipfile.ZipFile(archive) as z:
            for entry in z.infolist():
                mode = entry.external_attr >> 16
                require(stat.S_ISREG(mode), entry.filename)
                accept(entry.filename, stat.S_IMODE(mode), lambda: z.read(entry))
    else:
        with tarfile.open(archive) as tar:
            for entry in tar:
                require(entry.isfile(), entry.name)
                accept(entry.name, entry.mode, lambda: tar.extractfile(entry).read())
    require(files.keys() == wanted.keys(), name)
    return files


def install(files=None, node=False):
    with tempfile.TemporaryDirectory(prefix="ShellDrift ç ") as folder:
        home = Path(folder).resolve()
        env = dict(HOME=str(home), XDG_CONFIG_HOME=str(home / ".config"), PATH="/usr/bin:/bin", LC_ALL="C")
        source = ROOT
        if files:
            source = home / "archive"
            source.mkdir()
            for item, data in files.items():
                (source / item).write_bytes(data)
        else:
            env.update(PATH=os.environ["PATH"], GOPROXY="off", GOTOOLCHAIN="local")
            for key in ("GOCACHE", "GOMODCACHE"):
                env[key] = subprocess.check_output(["go", "env", key], text=True).strip()
        script = source / "install.sh"
        binary = home / ".local/opt/shelldrift/shelldrift"

        def run(*args, code=0):
            result = subprocess.run(args, cwd=home, env=env, capture_output=True, text=True, timeout=120)
            require(result.returncode == code, f"{args}: {result.stderr} {result.stdout}")
            return result.stdout

        run("sh", script)
        require(run(binary, "--version").strip() == "ShellDrift " + TAG[1:], "Version mismatch")
        before = binary.read_bytes()
        require(binary.stat().st_mode & 0o777 == 0o700, "Expected private executable")
        if files:
            require(before == files["shelldrift"], "Changed binary")
        run("sh", script, code=1)
        require(binary.read_bytes() == before, "Reinstallation changed the binary")
        run(binary, "demo")
        if node:
            subprocess.run([sys.executable, "-I", ROOT / "scripts/release/demo.py", binary],
                           stdout=subprocess.DEVNULL, check=True, timeout=60)
        binary.unlink()
        binary.parent.rmdir()
        require(not binary.parent.exists(), "Installation directory remains")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--install", action="store_true", help="Test native POSIX archive and offline source install")
    parser.add_argument("--rosetta", action="store_true", help="Also run amd64 on an Apple silicon Mac")
    parser.add_argument("--node", action="store_true", help="Exercise the local Homebrew Node fixture")
    args = parser.parse_args()
    host = platform.system().lower()
    cpu = {"arm64": "arm64", "aarch64": "arm64", "x86_64": "amd64"}.get(platform.machine().lower())
    if (args.rosetta or args.node) and not (args.install and host == "darwin" and cpu == "arm64"):
        parser.error("--rosetta and --node require --install on Apple silicon")
    if args.install and (host not in ("darwin", "linux") or not cpu):
        parser.error("Installation checks require a supported POSIX host")
    sums = []
    tests = {}
    for system in ("darwin", "linux", "windows"):
        for arch in ("amd64", "arm64"):
            name = f"shelldrift_{TAG}_{system}_{arch}"
            archive = DIST / (name + (".zip" if system == "windows" else ".tar.gz"))
            sums.append(f"{hashlib.sha256(archive.read_bytes()).hexdigest()}  {archive.name}\n")
            files = contents(archive, name, system, arch)
            if args.install and system == host and (cpu == arch or args.rosetta):
                tests[name] = files
    require((DIST / "SHA256SUMS").read_bytes() == "".join(sums).encode("ascii"), "Checksum mismatch")
    print("Verified six checksums, file lists, permissions, bundled documents and executable targets")
    for name, files in tests.items():
        install(files, args.node)
        print("Install, duplicate refusal, demo and removal passed for", name)
    if args.install:
        install(node=args.node)
        print("Offline source install, duplicate refusal, demo and removal passed")


if __name__ == "__main__":
    main()
