# Setup script for building Wars & Warriors: Joan of Arc (Go) with CGO on Windows.
# Mitigates the M1 Windows MinGW-w64 CGO risk documented in docs/08-development-roadmap.md.
#
# Usage (PowerShell):
#   .\scripts\setup-windows.ps1
#
# What it checks / installs:
#   1. Go 1.25+
#   2. MinGW-w64 (gcc) via MSYS2 or WinLibs/winget (no MSVC required, ADR-001)
#   3. Optional GOTMPDIR helper for machines with Windows Application Control (doc 09 §2)

[CmdletBinding()]
param(
    [switch]$InstallMinGW
)

$ErrorActionPreference = "Stop"

Write-Host "=== Joan of Arc Go Reimplementation — Windows CGO Setup ==="

# 1. Check Go
$goCmd = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCmd) {
    Write-Error "Go is not installed or not on PATH. Install Go 1.25+ from https://go.dev/dl/."
}
Write-Host ("Go: " + (& go version))

# 2. Check gcc (MinGW-w64)
$gccCmd = Get-Command gcc -ErrorAction SilentlyContinue
if (-not $gccCmd) {
    if ($InstallMinGW) {
        Write-Host "Installing MinGW-w64 via winget (BrechtSanders.WinLibs.POSIX.UCRT)..."
        winget install --id BrechtSanders.WinLibs.POSIX.UCRT --accept-source-agreements --accept-package-agreements
        Write-Host "Restart your terminal so gcc is on PATH, then re-run this script."
        exit 0
    } else {
        Write-Warning "gcc (MinGW-w64) not found on PATH."
        Write-Host "Install MinGW-w64 (no MSVC required) with:"
        Write-Host "  .\scripts\setup-windows.ps1 -InstallMinGW"
        Write-Host "Or via MSYS2 (UCRT64): pacman -S mingw-w64-ucrt-x86_64-gcc"
        exit 1
    }
}
Write-Host ("GCC: " + (& gcc --version | Select-Object -First 1))

# 3. Recommend GOTMPDIR if Windows Application Control blocks %TEMP% test binaries
if (-not $env:GOTMPDIR) {
    $suggested = Join-Path $env:USERPROFILE "gotmp"
    Write-Host "Note: If Windows Application Control blocks 'go test' in %TEMP%, run:"
    Write-Host "  New-Item -ItemType Directory -Force '$suggested' | Out-Null"
    Write-Host "  `$env:GOTMPDIR = '$suggested'"
}

# 4. Verify non-CGO tests and CGO build
Write-Host "`nRunning T0 unit tests (CGO_ENABLED=0)..."
$env:CGO_ENABLED = "0"
& go test ./...

Write-Host "`nBuilding commands with CGO (CGO_ENABLED=1)..."
$env:CGO_ENABLED = "1"
& go build ./cmd/...

Write-Host "`nWindows CGO environment is ready."
