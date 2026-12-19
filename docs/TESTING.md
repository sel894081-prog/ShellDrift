# ShellDrift validation

## Agent comparisons

The [50 observations](../testdata/phase4-macos-arm64.csv) come from an earlier development build on macOS 26.6.2 on Apple silicon. We used a temporary project and isolated reference storage. The baseline came from an interactive Terminal.app session. Two clients ran checks in their own command tools, once launched from Terminal.app and once from a Codex desktop session.

| Command runner | Launched from Terminal.app | Launched from a Codex desktop session |
| --- | --- | --- |
| Claude Code 2.1.301, Bash | Python 3.13.5 | Python 3.15.2 |
| Codex CLI 0.177.4, zsh | Python 3.13.5 | Python 3.15.2 |

Both versions satisfied the project's Python requirement. The selected executable changed with the launch context. The result was informational. These observations cover those CLI sessions only. The CSV also includes a direct desktop command and controlled scenarios. See [fixture setup](../scripts/phase4/prepare.sh) for the host-specific prerequisites.

The [README demo](assets/demo.gif) uses two Homebrew Node installations and a simulated runner. It captures a baseline, selects an older Node first on PATH, explains the failing requirement and restores the original order. It is independent of the earlier agent sessions.

## Platforms

| Target | Evidence for the release candidate |
| --- | --- |
| macOS arm64 | Native tests on Apple silicon, installer, baseline, comparison, removal and shell checks |
| macOS amd64 | Archive tested through Rosetta. CI also runs on macOS Intel. |
| Linux amd64 and arm64 | Cross-builds, archive inspection and CLI checks on Ubuntu runners |
| Windows amd64 and arm64 | Cross-builds and archive inspection. CI checks project-local command rejection in PowerShell. Preview supports Node file metadata only. |

The renamed CLI was tested with simulated hook events for two projects. The actual agent sessions predate the rename. CI builds from source. Independent end-user walkthroughs and WSL testing remain open.

## Reproduce

Start with the [Go test commands](../CONTRIBUTING.md) and [archive checks](RELEASE.md). On the original Apple silicon test setup, the following scripts use temporary directories. They require Homebrew Node 26, Node 20, Python, Git and the other local fixtures referenced in the scripts.

```sh
python3 -I scripts/release/demo.py
python3 -I scripts/phase5/smoke.py
python3 -I scripts/phase6/verify.py
```

The [CI workflow](../.github/workflows/verify.yml) runs for pushes and pull requests. See [GitHub Actions](https://github.com/sel894081-prog/ShellDrift/actions/workflows/verify.yml) for results by platform and commit.
