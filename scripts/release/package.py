"""Create deterministic local release archives. No publishing or tagging."""
import gzip
import hashlib
import io
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]
SYSTEMS = ("darwin", "linux", "windows")
ARCHES = ("arm64", "amd64")
COMMON = ("LICENSE", "THIRD_PARTY_NOTICES.txt", "QUICKSTART.md")


def version():
    definitions = re.findall(r'^const version = "([0-9]+\.[0-9]+\.[0-9]+(?:-rc\.[0-9]+)?)"$',
                             (ROOT / "cmd/shelldrift/main.go").read_text(), re.M)
    if len(definitions) != 1:
        raise ValueError("Expected a single release version")
    return "v" + definitions[0]


def pack(folder, system, arch, tag):
    name = f"shelldrift_{tag}_{system}_{arch}"
    windows = system == "windows"
    exe = "shelldrift.exe" if windows else "shelldrift"
    binary = folder / exe
    subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                    "-ldflags=-s -w", "-o", binary, "./cmd/shelldrift"], cwd=ROOT,
                   env=dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch), check=True)
    members = [(exe, binary.read_bytes(), 0o755)]
    binary.unlink()
    for item in COMMON:
        members.append((item, (ROOT / item).read_bytes(), 0o644))
    if windows:
        archive = folder / (name + ".zip")
        with zipfile.ZipFile(archive, "w") as z:
            for item, data, mode in members:
                info = zipfile.ZipInfo(f"{name}/{item}")
                info.create_system = 3
                info.external_attr = (0o100000 | mode) << 16
                z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
    else:
        members.append(("install.sh", (ROOT / "install.sh").read_bytes(), 0o755))
        archive = folder / (name + ".tar.gz")
        with archive.open("wb") as raw, gzip.GzipFile(filename="", fileobj=raw, mode="wb", mtime=0) as gz:
            with tarfile.open(mode="w", fileobj=gz, format=tarfile.USTAR_FORMAT) as tar:
                for item, data, mode in members:
                    info = tarfile.TarInfo(f"{name}/{item}")
                    info.mode, info.size = mode, len(data)
                    tar.addfile(info, io.BytesIO(data))
    return archive


def main():
    tag = version()
    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    target = dist / tag
    if target.exists():
        raise SystemExit(f"{target.name} already exists. Move the previous build before rebuilding.")
    with tempfile.TemporaryDirectory(dir=dist) as work:
        folder = Path(work)
        archives = [pack(folder, system, arch, tag) for system in SYSTEMS for arch in ARCHES]
        lines = [f"{hashlib.sha256(f.read_bytes()).hexdigest()}  {f.name}\n" for f in sorted(archives)]
        (folder / "SHA256SUMS").write_bytes("".join(lines).encode("ascii"))
        folder.rename(target)
    print(f"Built {len(archives)} archives and SHA256SUMS in dist/{tag}")


if __name__ == "__main__":
    main()
