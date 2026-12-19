# Release preparation

**Local candidate v0.5.0-rc.1.** No public tag, release, package or announcement exists for this checkout. The owner decides the destination and timing before anything is published.

## Build and inspect

From the repository root on macOS or Linux, use Go 1.23.0 or newer and Python 3.9 or newer. Follow the [contributor checks](../CONTRIBUTING.md) first. Preload modules for the offline source installation test.

```sh
go mod download
python3 -I scripts/release/package.py
python3 -I scripts/release/verify.py
python3 -I scripts/release/verify.py --install
```

The builder derives the version from the CLI, disables cgo, trims source paths and uses fixed archive metadata. It refuses to replace an existing version directory. Preserve the previous output elsewhere before rebuilding. Compare checksums under the same toolchain and compression libraries. Never replace a public artifact under an existing tag.

- `dist/v0.5.0-rc.1/` contains `SHA256SUMS` and six archives. Filenames include `darwin`, `linux` or `windows` and `arm64` or `amd64`. ZIP is used for Windows. Other archives are gzip-compressed tar files.
- Each archive contains the executable, [quickstart](../QUICKSTART.md), license and dependency notices. POSIX archives include the installer. No agent settings, test data, local references or source checkout are bundled.
- The default verification reads archives without running the binaries. It checks the six hashes, paths, file types, permissions, documents, installer and binary headers. Use only trusted local builds with `--install`. This also exercises native archive installation and an offline source build, refusal to overwrite, the demo and removal in temporary home directories.
- On the original Apple silicon test host, add `--rosetta --node` to `--install` to check both Mac builds with Homebrew Node 22–26 and `node@20`. This includes a strict error, explanation, recovery against the same reference and reference removal.
- Recreate the controlled transcript with `python3 -I scripts/release/demo.py` after building `bin/shelldrift`. To regenerate the README and social art on the design host, use `node scripts/release/render.cjs` with Playwright, Chrome, ffmpeg and the exact Node versions in the demo. Check the [dark](assets/social.png) and [light](assets/social-light.png) previews and [logo](assets/logo.svg) before use.

## Independent walkthrough

Give a developer on a separate clean machine just the candidate, a trusted copy of the checksums and the user documentation. Avoid coaching. Record where they stop. For a Node comparison, use a disposable project with a supported working Node, a second older installation and a numeric project requirement that only the first one meets.

| Step | Evidence to collect |
| --- | --- |
| Select and verify the archive, install and run the demo | Platform, architecture, elapsed time, any trust or installation warning |
| Save a reference from the working terminal | Scope and exit code, no private identifiers |
| Check from the actual agent command runner with the older installation first | Client, shell, elapsed time to diagnosis, selected versions and strict exit 1 |
| Explain the difference, restore the original order, repeat the check | Correct requirement and order, unchanged reference, strict exit 0 |
| Run the original test separately | Record whether the command now succeeds |
| Remove any optional hooks, reference and installation | Missing reference before binary removal, preserved unrelated settings, any leftovers |

Repeat with no PATH change to check for false alarms. Treat any need for assistance as a documentation or product finding. A new HOME on the build host cannot establish this result. On Windows use the preview instructions and record unsupported steps separately.
