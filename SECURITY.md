# Security policy

WinzClean is a Windows-native storage analyzer and cleanup utility. It is early alpha software. Safety is a design priority, but it does not come with a guarantee against data loss.

## Supported versions

The project has not yet reached a stable release. Security fixes are intended for the latest published alpha or subsequent release. No support lifetime or response-time commitment is currently offered.

## Reporting a vulnerability

Examples of security-sensitive findings include:

- Deletion outside authorized or verified cleanup targets.
- Bypasses of Windows system protection rules or explicit cleanup confirmation.
- Filesystem races, handle-relative traversal errors or unexpected handling of junctions, reparse points or hard links.
- Tampering with the distributed executable, archive or checksum.

If private vulnerability reporting is enabled in the repository's **Security** tab, use it to submit a report to the maintainer. Otherwise, open a [GitHub issue](https://github.com/blitzbugg/winzclean/issues) requesting a private reporting channel. Do not include sensitive vulnerability details in the public issue.

For a private report, include the WinzClean version or commit, Windows version, filesystem type, expected and actual behavior, and minimal reproduction steps using synthetic files in a disposable directory. Redact usernames, personal paths, tokens and unrelated filesystem data.

Please do not test destructive operations on a machine or filesystem without permission. Avoid using production data and system folders as test fixtures. For non-security bugs, use the normal GitHub issue tracker.

## Safety and privacy

Scanning, classification, planning and dry-run verification are read-only. Cleanup is an explicitly confirmed operation. WinzClean checks protected paths, filesystem identity and other metadata, and rejects unsafe filesystem objects; these checks reduce risk rather than eliminate it.

Cleanup permanently requests deletion, not movement to the Recycle Bin. There is no rollback or undo. Errors and cancellation can leave partially completed cleanup. Always review complete target paths and keep backups of important files.

WinzClean does not intentionally collect telemetry or send scan results to external services. The paths and sizes displayed by the tool can still reveal personal information; treat screenshots and logs as potentially sensitive.

## Release integrity

Obtain distribution files from the official [GitHub Releases](https://github.com/blitzbugg/winzclean/releases) page and compare the ZIP's SHA-256 digest with the checksum file from the same release. A checksum detects mismatches but does not authenticate the publisher. The first alpha executable is unsigned.
