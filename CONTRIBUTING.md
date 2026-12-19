# Contributing to ShellDrift

Start with the [user walkthrough](README.md) and [code of conduct](CODE_OF_CONDUCT.md). For a possible security issue, follow [private reporting guidance](SECURITY.md) before sharing anything publicly.

## Report a problem

Reproduce it in an empty project if possible. Include the CLI version, OS and architecture, client version, launcher, shell, working directory relationship, expected outcome and actual exit code. A few sanitized lines from `check --brief` or `explain` are enough. Replace names, identifiers and private paths with placeholders. Never attach full references, configuration files, environment dumps or agent transcripts.

For a feature, start with a command that works in your terminal and behaves differently in the agent. Explain the evidence needed to tell the two environments apart and what would count as a false alarm.

## Build and test

Use Go 1.23.0 or later. From the repository root, run the following on macOS or Linux.

```sh
go build -trimpath -o bin/shelldrift ./cmd/shelldrift
./bin/shelldrift demo
gofmt -l cmd internal
go mod verify
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
```

Formatting should print no filenames. Run the race detector where supported. On Windows build `bin/shelldrift.exe` and use `--version` instead of the POSIX demo. See the [verification workflow](.github/workflows/verify.yml) for OS-specific scripts and the [release guide](docs/RELEASE.md) for archive checks.

## Make a focused change

- Keep command parsing and output in `cmd/shelldrift`, observations in `internal/probe`, project rules in `internal/project`, references in `internal/snapshot` and comparisons in `internal/compare`. Keep client-specific logic in `internal/adapter`.
- Add a failing example and a matching control. For a PATH change, restore the original order and check against the same reference. Cover incomplete measurements separately.
- Use temporary directories, fake secrets and isolated storage. Never edit the developer's live agent settings in tests. State whether an agent result came from its actual command runner, a hook fixture or a simulation.
- Keep diagnostic output stable and local. Test both text and JSON. Avoid new runtime dependencies and explain any new module or permission.
- Document changed behavior and verification limits in the pull request. Include the platform and tests actually run. Distinguish a successful cross-build from execution on that host.
