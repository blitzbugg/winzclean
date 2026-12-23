[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?$')]
    [string]$Version,

    [Parameter(Mandatory)]
    [ValidatePattern('^[a-fA-F0-9]{64}$')]
    [string]$ExpectedSha256,

    [string]$Archive,
    [string]$CompilerPath
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$definition = Join-Path $repo 'installer\winzclean.iss'
$base = "winzclean-${Version}-windows-amd64"
$setupBase = "$base-setup"
$archiveName = "$base.zip"
$dist = Join-Path $repo 'dist'
$finalExe = Join-Path $dist "$setupBase.exe"
$finalHash = "$finalExe.sha256"

if ((Test-Path -LiteralPath $finalExe) -or (Test-Path -LiteralPath $finalHash)) {
    throw 'Installer output already exists. Move it elsewhere before rebuilding.'
}

if (-not $CompilerPath) {
    $command = Get-Command ISCC.exe -CommandType Application -ErrorAction SilentlyContinue
    if ($command) { $CompilerPath = $command.Source }
}
if (-not $CompilerPath) {
    $roots = @(${env:ProgramFiles(x86)}, $env:ProgramFiles, "$env:LOCALAPPDATA\Programs")
    foreach ($root in $roots) {
        if (-not $root) { continue }
        foreach ($name in @('Inno Setup 7', 'Inno Setup 6')) {
            $candidate = Join-Path (Join-Path $root $name) 'ISCC.exe'
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                $CompilerPath = $candidate
                break
            }
        }
        if ($CompilerPath) { break }
    }
}
if (-not $CompilerPath -or -not (Test-Path -LiteralPath $CompilerPath -PathType Leaf)) {
    throw 'Inno Setup compiler (ISCC.exe) not found. Install Inno Setup 6.3+ or supply -CompilerPath.'
}

$stage = Join-Path ([IO.Path]::GetTempPath()) ('winzclean-installer-' + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $stage
try {
    $localArchive = Join-Path $stage $archiveName
    if ($Archive) {
        Copy-Item -LiteralPath $Archive -Destination $localArchive
    } else {
        $url = "https://github.com/blitzbugg/winzclean/releases/download/$Version/$archiveName"
        Write-Host "Downloading published release: $url"
        Invoke-WebRequest -Uri $url -OutFile $localArchive -UseBasicParsing
    }

    $actualHash = (Get-FileHash -LiteralPath $localArchive -Algorithm SHA256).Hash
    if ($actualHash -ine $ExpectedSha256) {
        throw "Release archive SHA-256 mismatch. Expected $ExpectedSha256; got $actualHash."
    }

    $payload = Join-Path $stage 'payload'
    Expand-Archive -LiteralPath $localArchive -DestinationPath $payload
    $expected = @('winzclean.exe', 'README.md', 'LICENSE', 'THIRD-PARTY-NOTICES.txt')
    $entries = @(Get-ChildItem -LiteralPath $payload -Force)
    if ($entries.Count -ne $expected.Count) { throw 'Unexpected release archive contents.' }
    foreach ($file in $expected) {
        if (-not (Test-Path -LiteralPath (Join-Path $payload $file) -PathType Leaf)) {
            throw "Release archive is missing $file."
        }
    }

    $appVersion = $Version.Substring(1)
    $versionOutput = & (Join-Path $payload 'winzclean.exe') --version
    if ($LASTEXITCODE -ne 0 -or (($versionOutput -join ' ').Trim() -ne "winzclean version $appVersion")) {
        throw "Unexpected WinzClean version: $versionOutput"
    }

    $output = Join-Path $stage 'output'
    $null = New-Item -ItemType Directory -Path $output
    Write-Host 'Compiling installer...'
    & $CompilerPath "-dAppVersion=$appVersion" "-dPayloadDir=$payload" "-o$output" "-f$setupBase" $definition
    if ($LASTEXITCODE -ne 0) { throw "ISCC failed with exit code $LASTEXITCODE." }

    $setup = Join-Path $output "$setupBase.exe"
    if (-not (Test-Path -LiteralPath $setup -PathType Leaf)) { throw 'Expected installer was not produced.' }
    $hash = (Get-FileHash -LiteralPath $setup -Algorithm SHA256).Hash.ToLowerInvariant()
    $hashFile = "$setup.sha256"
    Set-Content -LiteralPath $hashFile -Value "$hash  $setupBase.exe" -Encoding ascii

    $null = New-Item -ItemType Directory -Path $dist -Force
    # File.Move refuses to overwrite existing files.
    [IO.File]::Move($setup, $finalExe)
    [IO.File]::Move($hashFile, $finalHash)
    Write-Host "Installer: $finalExe"
    Write-Host "Checksum:  $finalHash"
} finally {
    # Remove only the unique, script-created build staging directory.
    Remove-Item -LiteralPath $stage -Force -Recurse
}
