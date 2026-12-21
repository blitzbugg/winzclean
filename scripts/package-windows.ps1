[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [string]$Version,

    [string]$OutputDirectory = "dist"
)

$ErrorActionPreference = "Stop"

if ($Version -cnotmatch '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.(0|[1-9][0-9]*))?\z') {
    throw "Use a version such as v0.1.0-alpha.1 or v0.1.0."
}

if ($env:OS -ne "Windows_NT") {
    throw "Windows is required to build and smoke-test this package."
}

$repo = Split-Path -Parent $PSScriptRoot
$versionNumber = $Version.Substring(1)
$baseName = "winzclean-$Version-windows-amd64"
$archiveName = "$baseName.zip"
$stage = Join-Path ([IO.Path]::GetTempPath()) ("winzclean-package-" + [guid]::NewGuid().ToString("N"))

# Keep changes to the caller's Go environment temporary.
$environment = @{}
foreach ($name in @("GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS")) {
    $environment[$name] = [Environment]::GetEnvironmentVariable($name, "Process")
}

$stageCreated = $false
Push-Location -LiteralPath $repo
try {
    if (-not [IO.Path]::IsPathRooted($OutputDirectory)) {
        $OutputDirectory = Join-Path $repo $OutputDirectory
    }

    $OutputDirectory = [IO.Path]::GetFullPath($OutputDirectory)
    $archive = Join-Path $OutputDirectory $archiveName
    $checksum = "$archive.sha256"

    if ((Test-Path -LiteralPath $archive) -or (Test-Path -LiteralPath $checksum)) {
        throw "Distribution already exists. Choose a new version or output directory."
    }

    $package = Join-Path $stage "package"
    $fixture = Join-Path $stage "fixture"
    New-Item -ItemType Directory -Path $stage | Out-Null
    $stageCreated = $true
    New-Item -ItemType Directory -Path $package, $fixture | Out-Null

    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    $env:GOFLAGS = "-mod=readonly"

    Write-Host "Testing Windows AMD64 release configuration..."
    & go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) {
        throw "Release configuration tests failed."
    }

    Write-Host "Building $baseName..."
    $exe = Join-Path $package "winzclean.exe"
    $ldflags = "-X github.com/blitzbugg/winzclean/internal/version.Current=$versionNumber"
    & go build -trimpath -ldflags $ldflags -o $exe ./cmd/winzclean
    if ($LASTEXITCODE -ne 0) {
        throw "Release build failed."
    }

    $versionOutput = & $exe --version
    if ($LASTEXITCODE -ne 0 -or ($versionOutput -join [Environment]::NewLine).Trim() -cne "winzclean version $versionNumber") {
        throw "The executable did not report the expected version."
    }
    Write-Host $versionOutput

    & $exe --help
    if ($LASTEXITCODE -ne 0) {
        throw "Help smoke test failed."
    }

    # Only scan files created by this script. Never execute cleanup.
    $file = Join-Path $fixture "keep.bin"
    [IO.File]::WriteAllBytes($file, [byte[]]::new(1024))
    $hashBefore = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash
    $scanOutput = & $exe scan $fixture --workers 1 --limit 0
    if ($LASTEXITCODE -ne 0) {
        throw "Read-only scan smoke test failed."
    }
    $scanOutput | Write-Output
    if (($scanOutput -join [Environment]::NewLine) -notmatch '1\.00 KiB \(logical\)') {
        throw "The fixture's reported logical size is incorrect."
    }
    if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
        throw "The smoke scan removed the fixture."
    }
    if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $hashBefore) {
        throw "The smoke scan modified the fixture."
    }

    Copy-Item -LiteralPath @("README.md", "LICENSE") -Destination $package

    # Include license/notice files from modules linked into this executable.
    $moduleFormat = '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}'
    $moduleRows = & go list -deps -f $moduleFormat ./cmd/winzclean
    if ($LASTEXITCODE -ne 0) {
        throw "Dependency enumeration failed."
    }

    $goRoot = & go env GOROOT
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $goRoot -PathType Container)) {
        throw "Go installation directory could not be resolved."
    }
    $goVersion = & go version
    if ($LASTEXITCODE -ne 0) {
        throw "Go version could not be resolved."
    }

    $notices = [System.Text.StringBuilder]::new()
    [void]$notices.AppendLine("Third-party license and notice files")
    [void]$notices.AppendLine("WinzClean $Version")
    [void]$notices.AppendLine("")

    function Add-LicenseFiles {
        param(
            [string]$Title,
            [string]$Directory
        )

        $licenseFiles = @(Get-ChildItem -LiteralPath $Directory -File |
            Where-Object { $_.Name -match '^(LICENSE|LICENCE|COPYING|NOTICE|PATENTS|COPYRIGHT)([._-].*)?$' } |
            Sort-Object Name)

        if ($licenseFiles.Count -eq 0) {
            throw "No license or notice file found for $Title."
        }

        [void]$notices.AppendLine("============================================================")
        [void]$notices.AppendLine($Title)
        foreach ($licenseFile in $licenseFiles) {
            [void]$notices.AppendLine("")
            [void]$notices.AppendLine("--- $($licenseFile.Name) ---")
            [void]$notices.AppendLine([IO.File]::ReadAllText($licenseFile.FullName))
        }
        [void]$notices.AppendLine("")
    }

    Add-LicenseFiles -Title "Go standard library ($goVersion)" -Directory $goRoot
    foreach ($row in ($moduleRows | Where-Object { $_ } | Sort-Object -Unique)) {
        $parts = $row -split '\|', 3
        if ($parts.Count -ne 3 -or -not (Test-Path -LiteralPath $parts[2] -PathType Container)) {
            throw "Dependency directory could not be resolved."
        }
        Add-LicenseFiles -Title "$($parts[0]) $($parts[1])" -Directory $parts[2]
    }
    [IO.File]::WriteAllText(
        (Join-Path $package "THIRD-PARTY-NOTICES.txt"),
        $notices.ToString(),
        [System.Text.UTF8Encoding]::new($false)
    )

    $stagedArchive = Join-Path $stage $archiveName
    Compress-Archive -Path (Join-Path $package "*") -DestinationPath $stagedArchive -CompressionLevel Optimal
    $hash = (Get-FileHash -LiteralPath $stagedArchive -Algorithm SHA256).Hash.ToLowerInvariant()
    $stagedChecksum = "$stagedArchive.sha256"
    "$hash  $archiveName" | Set-Content -LiteralPath $stagedChecksum -Encoding ascii

    New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
    # File.Move refuses to overwrite an existing destination.
    [IO.File]::Move($stagedArchive, $archive)
    [IO.File]::Move($stagedChecksum, $checksum)

    Write-Host ""
    Write-Host "Package created:"
    Write-Host $archive
    Write-Host $checksum
    Write-Host "SHA-256: $hash"
}
finally {
    foreach ($name in $environment.Keys) {
        [Environment]::SetEnvironmentVariable($name, $environment[$name], "Process")
    }
    Pop-Location
    # The only recursive removal is our GUID-named temporary staging directory.
    if ($stageCreated -and (Test-Path -LiteralPath $stage -PathType Container)) {
        Remove-Item -LiteralPath $stage -Recurse -Force
    }
}
