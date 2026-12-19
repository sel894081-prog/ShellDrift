![ShellDrift — Same command. Different Node. Terminal 26.12.0 and agent 20.20.2](docs/assets/banner.png)

# ShellDrift

Your tests pass in the terminal. Codex runs them in the same repository and gets a Node version error. **Which `node` did each process find?**

ShellDrift compares your working terminal with the command runner in Claude Code or Codex. In this example, the project requires Node `>=22 <27`. An older installation comes first on the runner's PATH. Selecting the terminal's Node and checking again clears the mismatch.

![A strict check finds Node 20.20.2 instead of 26.12.0. Explain shows the earlier PATH entry. Restoring PATH gives MATCH.](docs/assets/demo.gif)

*Output excerpts from a [controlled run](scripts/release/demo.py) with two real Node installations on macOS. For measurements taken inside both agent CLIs, see the [test data](testdata/phase4-macos-arm64.csv).*

**[v0.5.0-rc.1](https://github.com/sel894081-prog/ShellDrift/releases/tag/v0.5.0-rc.1) · MIT · No telemetry or ShellDrift account.** The CLI runs without an LLM. Your agent's own usage charges may still apply.

## Download ShellDrift without Go

| Platform | ARM64 | x64 (AMD64) |
| --- | --- | --- |
| macOS | [Apple silicon](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_darwin_arm64.tar.gz) | [Intel](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_darwin_amd64.tar.gz) |
| Linux · experimental | [ARM64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_linux_arm64.tar.gz) | [x64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_linux_amd64.tar.gz) |
| Windows · preview | [ARM64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_windows_arm64.zip) | [x64](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/shelldrift_v0.5.0-rc.1_windows_amd64.zip) |

Choose the archive for your CPU. Compare its SHA-256 digest with [SHA256SUMS](https://github.com/sel894081-prog/ShellDrift/releases/download/v0.5.0-rc.1/SHA256SUMS) before extracting. See the [quickstart](https://github.com/sel894081-prog/ShellDrift/blob/v0.5.0-rc.1/QUICKSTART.md) for checksum commands and removal.

**macOS and Linux** — Open a terminal in the extracted folder. Run the binary directly or install it in your home directory.

```sh
./shelldrift demo
# Optional installation
sh ./install.sh
"$HOME/.local/opt/shelldrift/shelldrift" --version
```

**Windows** — Extract the ZIP and run `.\shelldrift.exe --version` in PowerShell from the extracted folder. The preview reads Node.js file metadata under Program Files. Hooks and the shell demo are unavailable on Windows.

Native testing covers Apple silicon. The Intel Mac build ran through Rosetta. Linux and Windows builds have passed cross-compilation and archive checks only. These binaries have no publisher signature or macOS notarization. Local policies may block them.

<details>
<summary>Build from source with Go</summary>


Start with Apple silicon. With Git and Go 1.23.0 or newer installed, clone the repository and review the installer before running it. The first build may fetch Go modules.

```sh
git clone https://github.com/sel894081-prog/ShellDrift.git
cd ShellDrift
sh ./install.sh
"$HOME/.local/opt/shelldrift/shelldrift" demo
```

The demo creates temporary test programs and changes PATH only for the experiment. The installer refuses to overwrite an existing installation and leaves shell profiles and agent settings alone. Use the full path so both processes run the same executable even when their PATH differs.

</details>

**Upgrading from an earlier prototype?** Remove any project hooks with the original executable before switching. ShellDrift uses separate settings and reference storage. Capture a fresh baseline and review new hooks in the client.

## Compare a project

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
- **Platform evidence** covers macOS on Apple silicon. The Intel build ran through Rosetta. Native Intel, Linux, Windows and WSL remain unverified. The Windows preview reads Node file metadata (`†`) under Program Files. It has no shell demo or hook installation. See [platform results](docs/TESTING.md#platforms).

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

[Contributing](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Changes](CHANGELOG.md) · [MIT license](LICENSE) · [Dependency notices](THIRD_PARTY_NOTICES.txt)
