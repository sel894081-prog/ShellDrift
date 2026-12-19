# ShellDrift release candidate

Compare the commands on your terminal's PATH with those available to Claude Code or Codex. The executable runs locally. It needs no ShellDrift account or language model.

## Check the archive

Before extracting, compare the archive's SHA-256 digest with its entry in the trusted release's `SHA256SUMS`. Use `shasum -a 256 FILE` on macOS, `sha256sum FILE` on Linux or `Get-FileHash FILE -Algorithm SHA256` on Windows. A checksum detects changed bytes. Verify the source of the download separately.

## macOS and Linux

From the extracted directory, run `sh ./install.sh`. It creates a private installation under your home directory. It leaves your PATH, shell startup files and agent settings alone. Use the absolute path so both processes run the same binary.

```sh
"$HOME/.local/opt/shelldrift/shelldrift" demo
```

The demo uses two temporary test programs and cleans them up. For a real check, enter a project that works in your terminal and run:

```sh
"$HOME/.local/opt/shelldrift/shelldrift" baseline --source terminal
```

Ask the agent to run **one** of these in that same directory, using the same command tool it uses for your tests.

```sh
"$HOME/.local/opt/shelldrift/shelldrift" check --source claude
"$HOME/.local/opt/shelldrift/shelldrift" check --source codex
```

If the agent has a different home directory, supply the verified absolute path to the same executable. Both processes need the same reference storage. Use `explain node` for details, then repeat the check after selecting the expected runtime. ShellDrift never reruns your failed test. If a full reference is incomplete, start with `baseline --tool node` for a supported installation. Use `status` to inspect an existing reference before explicitly replacing it with `baseline --refresh`.

Only macOS on Apple silicon has been verified natively. Other builds are experimental. Unsigned binaries may be restricted by local policy. Build from reviewed source if necessary.

## Windows preview

Extract the ZIP into a stable user-owned directory. Run `.\shelldrift.exe --version` there, then use its absolute path from your project in PowerShell. Start with `baseline --tool node` and `check --strict`. Only standard Program Files Node.js file metadata is supported. Shell demo and hook installation are unavailable.

## Remove

In each project where you installed hooks, preview `uninstall all` and then run `uninstall all --apply` using the original executable. Remove each project reference with `baseline --remove` in its original directory. Remove the installed file and the empty directory on macOS or Linux:

```sh
rm "$HOME/.local/opt/shelldrift/shelldrift"
rmdir "$HOME/.local/opt/shelldrift"
```

On Windows delete the extracted folder after removing references. Empty notification markers may remain under the user configuration directory in `ShellDrift/references-v1`. Review remaining project references before cleaning this directory. To upgrade, remove old hooks first and install the new binary in the same location.
