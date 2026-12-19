![ShellDrift — Same command. Different Node. Terminal 26.12.0 and agent 20.20.2](docs/assets/banner.png)

[![Pre-release v0.5.0-rc.2](docs/assets/badge-release.svg)](https://github.com/sel894081-prog/ShellDrift/releases/tag/v0.5.0-rc.2)
[![Verify ShellDrift](https://github.com/sel894081-prog/ShellDrift/actions/workflows/verify.yml/badge.svg?branch=main)](https://github.com/sel894081-prog/ShellDrift/actions/workflows/verify.yml)
[![MIT license](docs/assets/badge-license.svg)](LICENSE)
[![Tested on macOS arm64](docs/assets/badge-platform.svg)](docs/TESTING.md#platforms)

# ShellDrift

**Tests pass in your terminal but fail in Claude Code or Codex?** ShellDrift shows which executable each environment finds, what changed in PATH and whether the selected version meets your project's requirements.

**[Download without Go](#download-shelldrift-without-go)** · [Compare a project](#compare-a-project) · [Troubleshooting](#troubleshooting) · [Ask a question](https://github.com/sel894081-prog/ShellDrift/discussions/categories/q-a)

## Same project, different Node.js

The project requires Node `>=22 <27`. Your terminal finds Node 26. The agent finds Node 20 first. Run `explain node` to see which PATH entry wins, then repeat the check after selecting the intended runtime.

![A strict check finds Node 20.20.2 instead of 26.12.0. Explain shows the earlier PATH entry. Restoring PATH gives MATCH.](docs/assets/demo.gif)

*This [controlled demo](scripts/release/demo.py) uses two real Node installations on macOS. See [what changed in actual Claude Code and Codex sessions](docs/TESTING.md#agent-comparisons).*

## Download ShellDrift without Go

| Platform | ARM64 | x64 (AMD64) |
| --- | --- | --- |
| macOS | [Apple silicon](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_darwin_arm64.tar.gz) | [Intel](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_darwin_amd64.tar.gz) |
| Linux · experimental | [ARM64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_linux_arm64.tar.gz) | [x64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_linux_amd64.tar.gz) |
| Windows · preview | [ARM64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_windows_arm64.zip) | [x64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/shelldrift_v0.5.0-rc.2_windows_amd64.zip) |

Choose the archive for your CPU. The CLI runs locally without Go, an LLM, telemetry or a ShellDrift account. Your agent's own usage charges may still apply. Compare its SHA-256 digest with [SHA256SUMS](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.2/SHA256SUMS) before extracting. See the [quickstart](https://github.com/sel894081-prog/ShellDrift/blob/v0.5.0-rc.2/QUICKSTART.md) for checksum commands and removal.

**macOS and Linux** — Open a terminal in the extracted folder. Try the demo with temporary programs. Install once to use the full paths in the project walkthrough. The installer leaves your PATH, shell profiles and agent settings unchanged.

```sh
./shelldrift demo
# Optional installation
sh ./install.sh
"$HOME/.local/opt/shelldrift/shelldrift" --version
```

**Windows** — Extract the ZIP and run `.\shelldrift.exe --version` in PowerShell from the extracted folder. The preview reads Node.js file metadata under Program Files. Hooks and the shell demo are unavailable on Windows.

GitHub Actions checks both architectures on macOS, Ubuntu and Windows. The Windows checks cover a limited preview. See [test coverage](docs/TESTING.md#platforms). These binaries have no publisher signature or macOS notarization. Local policies may block them.

<details>
<summary>Build from source with Go</summary>

With Git and Go 1.23.0 or newer installed, clone the repository and review the installer before running it. The first build may fetch Go modules.

```sh
git clone https://github.com/sel894081-prog/ShellDrift.git
cd ShellDrift
sh ./install.sh
"$HOME/.local/opt/shelldrift/shelldrift" demo
```

</details>

**Upgrading from an earlier prototype?** Remove any project hooks with the original executable before switching. ShellDrift uses separate settings and reference storage. Capture a fresh baseline and review new hooks in the client.

## Compare a project

These commands assume a macOS or Linux installation. Use the same absolute path in both environments, even if their PATH differs.

**1. Save the working environment.** In your own terminal, enter the directory where the command succeeds. For a Node problem, start with one tool.

```sh
"$HOME/.local/opt/shelldrift/shelldrift" baseline --tool node --source terminal
```

Omit `--tool node` to select tools from the project files. Other choices are `python`, `python3`, `git`, `npm` and `pnpm`.

**2. Ask the agent to check.** Have it run one of these commands in the same directory and through the same runner it uses for tests. Keep any relevant wrapper, such as `mise exec`, consistent on both sides.

```sh
# Claude Code
"$HOME/.local/opt/shelldrift/shelldrift" check --source claude --brief
# Codex
"$HOME/.local/opt/shelldrift/shelldrift" check --source codex --brief
```

The source label records what you declare. Both processes need access to the same executable and reference. A separate container, worktree or remote host may have its own filesystem.

**3. Inspect the evidence and recheck.** In the agent's runner, inspect both paths and the project's requirement.

```sh
"$HOME/.local/opt/shelldrift/shelldrift" explain node
```

Select the intended runtime in that runner. Keep the original baseline and repeat the check there.

```sh
"$HOME/.local/opt/shelldrift/shelldrift" check --strict --brief
```

A match covers only the measured tools. Run your original test separately to confirm the fix. ShellDrift never reruns it for you.

## Read the result

Use `check` for full details or `check --strict --json` for automation. Choose either `--json` or `--brief`.

| Check exit | Meaning |
| --- | --- |
| `0` | Measurement complete. Inspect findings. Even strict mode allows informational differences. |
| `1` | With `--strict`, at least one confirmed error, such as an unmet project requirement. |
| `2` | Incomplete measurement, invalid arguments or unusable reference. Resolve this first. |

In a [real macOS test](docs/TESTING.md#agent-comparisons), both CLIs found Python 3.13.5 when launched from Terminal.app and 3.15.2 from a Codex desktop session. Both versions satisfied `>=3.12`, so the difference was informational.

## What gets measured

- The CLI checks executable selection on the inherited PATH. It can run recognized Node, Python and Git binaries with fixed version arguments. It skips untrusted project executables and unknown launchers. Shell functions, aliases and changes made inside a later command may be invisible.
- A `*` marks installed npm or pnpm package metadata. ShellDrift does not launch package managers or activate Corepack. A wrapper could select a different version at runtime.
- Supported project inputs include `.nvmrc`, `.node-version`, `.python-version`, `.tool-versions`, `package.json` engines and packageManager, and `pyproject.toml` requires-python. The parser handles a subset of stable numeric ranges. Unsupported expressions stay unknown.
- **Platform evidence** includes automated checks on macOS, Ubuntu and Windows. Independent installation trials and WSL remain open. The Windows preview reads Node file metadata (`†`) under Program Files. It has no shell demo or hook installation. See [platform results](docs/TESTING.md#platforms).

## Troubleshooting

Commands below are arguments to the same installed executable.

| Symptom | Next step |
| --- | --- |
| Missing reference or different project | Run `status`. Check the working directory, worktree, platform and user storage. Capture the reference in your working terminal. |
| Existing or stale reference | Inspect `status`. After seven days or a project marker change, review and run `baseline --refresh --source terminal` from the working terminal. |
| Tool outside the reference | Use `status` to inspect scope. To deliberately replace it, use `baseline --refresh --tool node --source terminal` for Node. |
| Incomplete reference or `path_only` | Check the resolved location. Try one supported installation, such as Homebrew Node on macOS. A project-local virtual environment may provide only a path. |
| Missing command | Check the agent's PATH order. A tool may be installed elsewhere. |
| Match but tests still fail | Check wrappers, shell initialization and dependencies. Inspect the application error independently. |

## Optional agent reminders

Hooks are small helpers triggered by the client. They can suggest a check when a reference is missing or a command fails. **The agent still needs to run the measurement.** Repeated reminders are suppressed for 15 minutes per project, client and notice.

From the project root, set a variable in your current terminal and preview the changes. Substitute `claude` or `codex` for `all` to select one client.

```sh
sdbin="$HOME/.local/opt/shelldrift/shelldrift"
"$sdbin" doctor
"$sdbin" install all
```

After review, run `"$sdbin" install all --apply`. This edits `.claude/settings.local.json` and `.codex/hooks.json`. Check for absolute paths before committing any settings. Start a new client session, inspect `/hooks` and review trust there. To silence reminders, pass `SHELLDRIFT_DISABLE_HOOKS=1` to the hook process. Manual checks work independently.

## Local data and removal

References contain project and directory identifiers, marker revisions, timestamps, process metadata and selected tool observations. ShellDrift masks private paths, skips `.env` and never saves the full environment. Reports can still identify your setup. Review excerpts before sharing. See [security guidance](SECURITY.md).

| System | Reference and reminder directory |
| --- | --- |
| macOS | `~/Library/Application Support/ShellDrift/references-v1` |
| Linux | `$XDG_CONFIG_HOME/ShellDrift/references-v1` or `~/.config/ShellDrift/references-v1` |
| Windows | `%AppData%\ShellDrift\references-v1` |

Before moving or deleting the executable, preview removal in every project where you enabled reminders. Apply only after reviewing the preview. Remove each reference in its original working directory.

```sh
sdbin="$HOME/.local/opt/shelldrift/shelldrift"
"$sdbin" uninstall all
# After reviewing the preview, if hooks were installed
"$sdbin" uninstall all --apply
# In each directory where you saved a baseline
"$sdbin" baseline --remove
```

Empty reminder files and settings directories may remain. Review any other project records before deleting them. Finally, remove the private installation on macOS or Linux.

```sh
rm "$HOME/.local/opt/shelldrift/shelldrift"
rmdir "$HOME/.local/opt/shelldrift"
```

## Get help or share a result

- [Share your results](https://github.com/sel894081-prog/ShellDrift/discussions/1) about a command that behaved differently. Which tool did each side find? Did the original test pass after the change?
- [Report a bug](https://github.com/sel894081-prog/ShellDrift/issues/new?template=bug_report.yml) or [suggest a feature](https://github.com/sel894081-prog/ShellDrift/issues/new?template=feature_request.yml). Share only sanitized excerpts. Remove private paths, names and secrets.
- [Report a security concern privately](https://github.com/sel894081-prog/ShellDrift/security/advisories/new).

[Contributing](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Changes](CHANGELOG.md) · [MIT license](LICENSE) · [Dependency notices](THIRD_PARTY_NOTICES.txt)
