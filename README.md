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

WinzClean currently operates in read-only mode. It does not delete or modify files.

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

WinzClean keeps filesystem scanning independent of its user interface.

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

## Technology Stack

| Technology | Purpose |
| --- | --- |
| Go | Core application |
| Cobra | Command-line interface |
| Lip Gloss | Terminal styling |
| golang.org/x/sys/windows | Native Windows API integration |
| Goroutines and channels | Concurrent filesystem scanning |

Bubble Tea is planned for the interactive terminal interface.

## Project Structure

```text
winzclean/
├── cmd/
│   └── winzclean/
│       └── main.go
├── internal/
│   ├── cli/
│   │   ├── root.go
│   │   ├── drives.go
│   │   └── scan.go
│   ├── scanner/
│   │   ├── types.go
│   │   ├── scanner.go
│   │   └── scanner_test.go
│   └── windows/
│       ├── drives.go
│       └── filesystem.go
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
- [ ] Interactive terminal interface
- [ ] Interactive drive selection
- [ ] Real-time scanning progress
- [ ] Directory exploration without rescanning
- [ ] Large file discovery
- [ ] Storage categorisation
- [ ] Cache and temporary file identification
- [ ] Safe cleanup engine
- [ ] Cleanup preview and confirmation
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
- Cleanup functionality is not yet implemented.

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
