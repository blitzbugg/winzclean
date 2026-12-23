# WinzClean Windows installer

A per-user Windows 10/11 x64 setup executable using Inno Setup 6.3+.
No Go toolchain or administrator access is needed by the person installing it.
The installer copies the four files from the published portable archive, adds
the installation folder to the user's PATH, adds a Start menu shortcut and
registers uninstall information. It does not launch or run cleanup.

## Build

Install Inno Setup from https://jrsoftware.org/isdl.php.

From the repository root, run:

```powershell
.\scripts\build-installer.ps1 -Version v0.1.0-alpha.1 -ExpectedSha256 c10d3c1469c97adb5ea1c7ebf2ee811ed4138183cd763879423ee5d1edfd69bc
```

The SHA-256 identifies the already-published GitHub release archive, not a
locally rebuilt archive. To use an existing copy of that exact archive, add
`-Archive 'C:\path\to\release.zip'`. If automatic compiler discovery fails,
add `-CompilerPath 'C:\path\to\ISCC.exe'`.

Outputs:
- `dist/winzclean-v0.1.0-alpha.1-windows-amd64-setup.exe`
- `dist/winzclean-v0.1.0-alpha.1-windows-amd64-setup.exe.sha256`

The setup EXE is unsigned. A checksum verifies integrity but is not a digital
signature. Do not replace the existing portable ZIP or checksum: WinGet
references that archive. Publish the installer and its own checksum separately
after testing. If the release is immutable, use a subsequent release.

## Acceptance tests (Windows x64, preferably a clean VM)

1. Record the current user PATH using
   `[Environment]::GetEnvironmentVariable('Path', 'User')`. 
2. Run the setup EXE as a standard user. Check the installation directory,
   Start menu shortcut, license and third-party notices. No cleanup or scan
   should be launched automatically.
3. Open a new terminal and run `Get-Command winzclean -All`,
   `winzclean --version` and `winzclean --help` from a different directory.
   Version should be 0.1.0-alpha.1. If another installation appears first,
   resolve that conflict rather than deleting an unrelated executable.
4. Reinstall: confirm the literal installer directory appears exactly once in
   the user PATH. Verify existing unrelated PATH tokens remain in the same order.
5. In Windows Settings > Apps > Installed apps, uninstall WinzClean. Reopen
   the terminal. Verify the installer-owned PATH token, executable and shortcut
   were removed. Verify unrelated PATH entries remain.
6. Test a preexisting exact PATH entry: add the fixed install path to PATH
   before setup, install, then uninstall. Verify that the entry remains.
7. Test a manually populated installation directory: setup should refuse it
   rather than overwrite files. Use disposable fixtures only.
8. Pass an incorrect SHA-256 to the build script: it must fail before extracting
   the archive or running its executable.

PATH is edited for the current user only; close and reopen the terminal.
The installer handles exact literal tokens case-insensitively, not arbitrary
equivalent paths expressed via environment variables or aliases.
If PATH cannot be edited, the installer warns and leaves the app accessible
via the Start menu. Avoid editing PATH concurrently with setup/uninstall.
