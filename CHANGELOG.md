# Changelog

Notable changes to WinzClean are recorded in this file.

## 0.1.0-alpha.1

Initial public alpha (prerelease).

### Added

- Windows-native drive discovery, capacity reporting and recursive directory scanning.
- Concurrent scanning with a configurable worker count, logical size aggregation, skipped-entry reporting and cancellation.
- Interactive terminal explorer with directory navigation, caching, sorting, search and storage intelligence.
- Storage classification, Windows protection rules and cleanup opportunity discovery.
- Multi-target cleanup planning and manifest generation, followed by read-only verification and full-path preview.
- Explicitly confirmed, handle-relative cleanup for eligible `node_modules` and `__pycache__` directories on fixed local NTFS drives.
- Cleanup progress, cancellation requests and outcome reporting.
- Shared CLI/TUI version information and a portable Windows AMD64 ZIP distribution with a SHA-256 checksum and third-party license notices.

### Validation

- Unit and regression tests cover scanner, analyzer, cleanup, CLI and TUI behavior.
- Windows CI includes formatting, static analysis, tests, build and read-only smoke checks, plus repeated race-detection tests.
- Manual packaging verifies a release configuration, version output and an unchanged disposable scan fixture.

### Important limitations

- Alpha software; use the scan-only features first, and test cleanup on disposable data. Back up important data before authorizing deletion.
- Confirmed cleanup is permanent and not transactional. Cancellation cannot restore deleted files.
- Filesystem validation reduces risk but cannot guarantee safety against every concurrent filesystem change.
- The displayed logical size is not measured physical disk usage or reclaimed space. Skipped entries and hard links can affect totals.
- Direct cleanup is restricted to eligible local NTFS targets; other recommendations are informational.
- The initial prebuilt executable targets AMD64 Windows and is unsigned. Native ARM64 and 32-bit packages, installer/package-manager distribution and undo/recovery are not included.

See [README.md](README.md) for installation and usage, and [SECURITY.md](SECURITY.md) for vulnerability reporting.
