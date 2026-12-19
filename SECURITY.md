# Security policy

ShellDrift is an unpublished release candidate. Reports against the current source and candidate are welcome. No stable maintenance branches exist yet.

## Report privately

[Report a vulnerability privately](https://github.com/sel894081-prog/ShellDrift/security/advisories/new) through GitHub. If you cannot access this form, ask for a private contact without sharing technical details.

Keep sensitive details out of public issues, pull requests and screenshots. Privately include the affected version, platform, impact, minimal reproduction using synthetic data and any workaround. Remove credentials, user names, project names, private paths, identifiers and transcripts. Do not send raw reference files, hook payloads, shell history or environment dumps.

## Trust boundaries

- Review the source and origin of an executable before running it. A checksum only verifies a match to the supplied digest. The local candidate has no publisher signature or notarization.
- Diagnostics read selected project declarations as data. Recognized POSIX version probes execute local binaries with fixed arguments, bounded output and timeouts. A compromised tool installation is outside this protection. Unknown launchers may yield a path only.
- Treat tool versions, paths and project identifiers as potentially identifying even after masking. Review [what is stored](README.md#local-data-and-removal) before sharing a report.
- Optional hooks receive client event data. They examine it locally and may add a reminder to the client context. The client controls how that context is handled. ShellDrift does not retain raw event payloads. An applied configuration contains an absolute executable path.
- Review project hook changes and client trust settings separately. If you suspect a compromised installation, disable its hooks in the client and avoid executing the suspect binary, including for removal.
