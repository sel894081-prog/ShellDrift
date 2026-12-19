# Changelog

## [0.5.0-rc.2](https://github.com/sel894081-prog/ShellDrift/releases/tag/v0.5.0-rc.2) · Pre-release

- Retry a Windows reference refresh when a concurrent reader temporarily prevents replacement. Retries wait up to 255 ms in total and recheck the target before each attempt.
- Confirm that the last successful refresh is readable after concurrent access.
- Enable automated checks for macOS, Linux and Windows on GitHub Actions.

## [0.5.0-rc.1](https://github.com/sel894081-prog/ShellDrift/releases/tag/v0.5.0-rc.1) · Pre-release

- Adopted the ShellDrift name, `shelldrift` command, private storage directory and `SHELLDRIFT_DISABLE_HOOKS` switch. Earlier prototype settings remain separate.
- Added `check --brief` for a compact comparison with the same strict exit behavior as the detailed report.
- Added a private POSIX installer, six standalone archives, SHA-256 verification and a controlled Node demonstration.
- Added platform checks, concurrent probes, stricter reference validation and tests for privacy, permissions and simultaneous access.
- Added experimental Linux builds and Windows Node file metadata checks. Native validation currently covers macOS on Apple silicon. See [validation notes](docs/TESTING.md).

### Earlier development milestones

| Local milestone | Change |
| --- | --- |
| 0.4 beta | Optional Claude Code and Codex reminders with preview, removal and status checks |
| 0.3 beta | Command-runner comparisons in Claude Code and Codex CLI |
| 0.2 | Project version requirements, findings and recheck suggestions |
| 0.1 alpha | Private baselines, manual checks, explanations and JSON |
| 0.0.1 | Controlled PATH selection and recovery experiment |
