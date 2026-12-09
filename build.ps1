#!/usr/bin/env pwsh
# BiliGo Build Script for Windows
# Usage: .\build.ps1 [-WithMpv] [-OutputDir "dist"]

param(
    [switch]$WithMpv,
    [string]$OutputDir = "dist"
)

$ErrorActionPreference = "Continue"

Write-Host "Building BiliGo..." -ForegroundColor Cyan

# Regenerate app icon (ui/icon.png + assets/icon.ico) and the linker
# resource (biligo.syso) so the exe carries its own icon.
& "C:\Program Files\Go\bin\go.exe" run ./cmd/genicon
if ($LASTEXITCODE -ne 0) { Write-Error "genicon failed"; exit 1 }
$windres = "C:\Users\Aneter-MiniPC\scoop\apps\mingw\current\bin\windres.exe"
if (Test-Path $windres) {
    & $windres -i biligo.rc -O coff -o biligo.syso
    if ($LASTEXITCODE -ne 0) { Write-Warning "windres failed; exe will lack an embedded icon" }
} else {
    Write-Warning "windres not found; skipping icon embedding (biligo.syso may be stale)"
}

# Clean output directory
if (Test-Path $OutputDir) {
    Remove-Item $OutputDir -Recurse -Force
}
New-Item -ItemType Directory -Path $OutputDir | Out-Null

# Build Go binary. Tags must be an array so PowerShell splats them into
# separate arguments (a single "-tags libmpv" string is passed as ONE arg,
# which go can't parse).
$buildTags = @()
if ($WithMpv) {
    $buildTags = @("-tags", "libmpv")
    Write-Host "Building with libmpv support..." -ForegroundColor Yellow
} else {
    Write-Host "Building with mock mpv (development)..." -ForegroundColor Yellow
}

& "C:\Program Files\Go\bin\go.exe" build @buildTags -ldflags="-s -w" -o "$OutputDir\biligo.exe" .
if ($LASTEXITCODE -ne 0) {
    Write-Error "Build failed"
    exit 1
}

$exeSize = [math]::Round((Get-Item "$OutputDir\biligo.exe").Length / 1MB, 1)
Write-Host "biligo.exe: $exeSize MB" -ForegroundColor Green

# Copy UI assets (already embedded, but copy for reference)
if (Test-Path "ui") {
    Copy-Item "ui" -Destination "$OutputDir\ui" -Recurse
}

if (Test-Path "assets") {
    Copy-Item "assets" -Destination "$OutputDir\assets" -Recurse
}

# Copy i18n files (already embedded)
if (Test-Path "internal\i18n") {
    Copy-Item "internal\i18n" -Destination "$OutputDir\i18n" -Recurse
}

# If building with libmpv, copy the runtime DLL. The exe links the small
# import library (libmpv.a) at build time; at RUNTIME it needs the real
# libmpv-2.dll sitting next to it.
if ($WithMpv) {
    $mpvDll = "C:\mpv\lib\libmpv-2.dll"
    if (Test-Path $mpvDll) {
        Copy-Item $mpvDll -Destination "$OutputDir\libmpv-2.dll"
        $dllSize = [math]::Round((Get-Item "$OutputDir\libmpv-2.dll").Length / 1MB, 1)
        Write-Host "libmpv-2.dll: $dllSize MB" -ForegroundColor Green
    } else {
        Write-Warning "libmpv DLL not found at $mpvDll"
        Write-Warning "Download minimal mpv from https://mpv.io/installation/ or build from source"
    }
}

# Create portable package zip
$zipPath = "$OutputDir-biligo-portable.zip"
if (Test-Path $zipPath) { Remove-Item $zipPath }
Compress-Archive -Path "$OutputDir\*" -DestinationPath $zipPath -Force
$zipSize = [math]::Round((Get-Item $zipPath).Length / 1MB, 1)
Write-Host "Portable package: $zipSize MB" -ForegroundColor Green

Write-Host "`nBuild complete! Output: $OutputDir" -ForegroundColor Cyan
if ($WithMpv) {
    Write-Host "To run: libmpv-2.dll must sit next to biligo.exe" -ForegroundColor Yellow
}