# WinzClean

![Platform](https://img.shields.io/badge/platform-Windows-0078D4?logo=windows)
![Language](https://img.shields.io/badge/language-Go-00ADD8?logo=go)
![License](https://img.shields.io/badge/license-MIT-green)
![Status](https://img.shields.io/badge/status-active%20development-orange)

A fast, lightweight, open-source disk space analyser and terminal-based storage management utility built exclusively for Windows.

WinzClean helps you understand where your storage is being consumed without leaving your terminal.

## Why WinzClean?

WinzClean started with a simple problem: figuring out what was consuming storage on a Windows machine using PowerShell.

Manually inspecting directories, calculating their sizes and identifying unnecessary files was tedious. WinzClean aims to simplify that process through a fast scanning engine and an intuitive terminal interface.

## Features

- Native Windows drive detection
- Drive capacity and usage statistics
- High-performance recursive filesystem scanning
- Concurrent directory traversal
- Configurable worker count
- Directory size aggregation
- File and directory counting
- Size-based result sorting
- Reparse point exclusion
- Permission error handling
- Scan cancellation using Ctrl+C
- Coloured terminal output
- Offline operation
- No telemetry or external services

- Interactive drive selection, cached directory navigation, search and sorting
- Storage classification, Windows protection rules and cleanup opportunity discovery
- Read-only cleanup planning, manifest creation and dry-run verification
- Explicitly authorized Windows-native cleanup with progress and cancellation

Scanning, browsing, planning and dry-run verification are read-only. Cleanup execution is a separate, explicitly confirmed operation. This project is still under active development; test the cleanup workflow on disposable files before relying on it for important data.

## Performance

WinzClean uses native Windows filesystem APIs and concurrent directory traversal to minimise scanning overhead.

### AppData benchmark

The following results were recorded during development on a Windows machine.

| Configuration | Scan duration |
| --- | ---: |
| Original sequential scanner | 106.315s |
| Native scanner — 1 worker | 7.528s |
| Native scanner — 4 workers | 2.328s |
| Native scanner — 8 workers | 1.761s |
| Native scanner — 16 workers | 1.491s |

The optimised scanner achieved approximately **71x faster scanning** compared to the original implementation.

### Full C drive benchmark

| Metric | Result |
| --- | ---: |
| Logical storage scanned | 130.81 GiB |
| Files | 953,078 |
| Directories | 274,919 |
| Skipped entries | 797 |
| Workers | 16 |
| Scan duration | 5.974s |

These are development benchmarks, not guaranteed performance figures. Results may vary depending on hardware, filesystem caching, permissions and directory structure.

## Installation

WinzClean is currently under active development.

Prebuilt binaries will be available through GitHub Releases once the initial public version is ready.

### Build from source

#### Prerequisites

- Windows
- Go
- Git

Use a Go version compatible with the project's `go.mod`.

```powershell
git clone https://github.com/blitzbugg/winzclean.git
cd winzclean
go mod download
go build -o winzclean.exe ./cmd/winzclean
```

Verify the installation:

```powershell
.\winzclean.exe --help
```

## Usage

### Interactive storage explorer

```powershell
.\winzclean.exe
```

Select a drive, navigate into directories, inspect storage intelligence with `i` and discover cleanup opportunities with `c`.

### Controlled cleanup

From a scanned directory:

1. Press `c` to inspect cleanup opportunities, then `b` to open cleanup selection.
2. Select individual targets with Space, or use `a` to select all and `x` to clear the selection.
3. Press Enter to build a read-only cleanup plan. Review the validation results, then press Enter to generate and verify a manifest.
4. Review the verified targets. Enter the preview, review the full paths, scroll to the end, type `CLEAN`, and press Enter. This acknowledgment does not delete anything.
5. To proceed with permanent deletion, press `d`, review the full paths and size information again, scroll to the end, type `DELETE`, and press Enter.
6. During execution, Esc, Ctrl+C or `q` requests cancellation. Wait for the final report. Returning from the report requires a fresh drive scan.

**Warning:** Direct cleanup is permanent and does not move files to the Recycle Bin. Cancellation cannot undo an operation that has already been accepted. Always review the exact paths, and keep backups of important or irreplaceable data.

Direct cleanup is currently limited to eligible, independently validated `node_modules` and `__pycache__` directories on fixed local NTFS drives. A recognized folder name does not guarantee that its contents are disposable. Other discovered opportunities may be recommendation-only; WinzClean does not automatically invoke package managers, browser cleanup tools or Windows maintenance utilities.

### List available drives

```powershell
.\winzclean.exe drives
```

Displays available Windows drives along with their filesystem, total capacity, used space and free space.

### Scan a drive

```powershell
.\winzclean.exe scan C:\
```

### Scan a specific directory

```powershell
.\winzclean.exe scan C:\Users
```

### Scan AppData

```powershell
.\winzclean.exe scan "$env:LOCALAPPDATA"
```

### Limit displayed results

```powershell
.\winzclean.exe scan C:\ --limit 10
```

The limit controls the number of displayed entries, not the number of entries scanned.

### Configure concurrent workers

```powershell
.\winzclean.exe scan C:\ --workers 16
```

### Combine options

```powershell
.\winzclean.exe scan C:\ --limit 10 --workers 16
```

### Display version

```powershell
.\winzclean.exe --version
```

## Example Output

```text
WINZCLEAN — STORAGE ANALYSIS

Path:        C:\
Size:        130.81 GiB (logical)
Files:       953078
Directories: 274919
Skipped:     797
Duration:    5.974s

Users\                         56.14 GiB
████████████░░░░░░░░░░░░░░░░░░  42.9%

Windows\                       35.97 GiB
████████░░░░░░░░░░░░░░░░░░░░░░  27.5%

Program Files\                 15.75 GiB
███░░░░░░░░░░░░░░░░░░░░░░░░░░░  12.0%

Partial scan: some entries were skipped or inaccessible.
No files modified.
```

## Architecture

WinzClean keeps filesystem scanning independent of its user interface. The cleanup workflow uses the scanner and storage intelligence for discovery, then a separate native validation and execution pipeline.

```mermaid
flowchart TD
    CLI["Cobra CLI"]
    Scanner["Concurrent Scanner"]
    Coordinator["Job Coordinator"]
    Workers["Directory Workers"]
    Native["Native Windows APIs"]
    FS["Windows Filesystem"]

    CLI --> Scanner
    Scanner --> Coordinator
    Coordinator --> Workers
    Workers --> Native
    Native --> FS
    Workers -->|Scan results| Coordinator
    Coordinator -->|Aggregated results| Scanner
```

The cleanup path is independent of scan traversal:

```mermaid
flowchart TD
    TUI["Interactive TUI"] --> INT["Storage intelligence"]
    INT --> PLAN["Cleanup planner"]
    PLAN --> VAL["Native validation"]
    VAL --> MAN["Operation manifest"]
    MAN --> DRY["Read-only dry run"]
    DRY --> CONF["Explicit confirmation"]
    CONF --> EXEC["Authorized executor"]
    EXEC --> REVAL["Revalidate manifest"]
    REVAL --> REL["Handle-relative NTFS operations"]
    REL --> REPORT["Progress and final report"]
```

The executor consumes a single-use authorization, verifies the authorized manifest again, and opens deletion targets relative to held directory handles. It checks filesystem identity, type, attributes and other metadata before requesting deletion. Junctions, reparse points and multiple hard links are rejected by the cleanup safety checks.

## Technology Stack

| Technology | Purpose |
| --- | --- |
| Go | Core application |
| Cobra | Command-line interface |
| Lip Gloss | Terminal styling |
| golang.org/x/sys/windows | Native Windows API integration |
| Goroutines and channels | Concurrent filesystem scanning |

Bubble Tea powers the interactive terminal interface.

## Project Structure

```text
winzclean/
├── cmd/
│   └── winzclean/
├── internal/
│   ├── analyzer/    # Classification, protection and discovery
│   ├── cleaner/     # Planning, manifests, verification and execution
│   ├── cli/         # Command-line entry points
│   ├── scanner/     # Concurrent storage scanning
│   ├── tui/         # Interactive explorer and cleanup workflow
│   └── windows/     # Native Windows filesystem and drive operations
├── .gitignore
├── go.mod
├── go.sum
├── LICENSE
└── README.md
```

## Roadmap

- [x] Project foundation
- [x] Command-line interface
- [x] Windows drive detection
- [x] Recursive filesystem scanning
- [x] Native Windows directory enumeration
- [x] Concurrent scanning engine
- [x] Configurable worker count
- [x] Scan cancellation
- [x] Interactive terminal interface
- [x] Interactive drive selection
- [x] Scan activity and elapsed time
- [x] Cleanup execution progress and cancellation
- [x] Directory exploration without rescanning
- [ ] Large file discovery
- [x] Storage categorisation
- [x] Cache and temporary file identification
- [x] Safe cleanup engine
- [x] Cleanup preview and confirmation
- [ ] Automated release builds
- [ ] Windows Package Manager distribution

## Design Principles

- **Windows first:** Built specifically for Windows.
- **Performance:** Minimise unnecessary filesystem operations.
- **Safety:** Never perform destructive operations without explicit user approval.
- **Privacy:** No telemetry, tracking or cloud dependencies.
- **Simplicity:** Avoid unnecessary abstractions and dependencies.
- **Transparency:** Clearly communicate scan limitations and skipped entries.

## Current Limitations

- Only Windows is supported.
- Reported file sizes represent logical sizes, not physical disk allocation.
- Hard-linked files may be counted more than once.
- Reparse points are intentionally excluded.
- Restricted directories may produce incomplete scan results.
- Filesystem changes during scanning may affect results.
- Long-path handling and additional Windows edge cases require further validation.
- Direct cleanup is restricted to eligible local NTFS targets and the currently supported rules; there is no arbitrary-path deletion command.
- Cleanup uses filesystem identity and metadata comparisons, not content hashing. Files may change during or between inspection and execution; no safety guarantee against every possible filesystem race is made.
- Cleanup is not transactional. Cancellation or an error can leave a partially completed cleanup.
- Logical bytes marked and completed deletion requests are not a measurement of physically reclaimed disk space.
- Direct cleanup is permanent; WinzClean does not provide a recovery or undo function. Application-managed and system-managed cleanup recommendations are informational only.

## Development

Format the source code:

```powershell
go fmt ./...
```

Run static analysis:

```powershell
go vet ./...
```

Run tests:

```powershell
go test ./... -v
```

Build the application:

```powershell
go build -o winzclean.exe ./cmd/winzclean
```

Run race-detection regression tests on a supported Windows Go toolchain with a compatible 64-bit C compiler available:

```powershell
go test -race -count=5 ./...
```

Cleanup safety tests use isolated temporary directories. For manual end-to-end verification, create fresh disposable test folders containing synthetic data. Do not test destructive execution against personal documents, production dependencies or system directories.

## Contributing

Contributions, bug reports and suggestions are welcome.

1. Fork the repository.
2. Create a feature branch.
3. Implement your changes.
4. Run the relevant tests.
5. Submit a pull request.

Please keep changes focused and follow the project's existing coding conventions.

WinzClean follows Conventional Commits.

## License

WinzClean is licensed under the [MIT License](LICENSE).

## Author

Developed and maintained by [Ananthapadmanabhan M](https://github.com/blitzbugg).
