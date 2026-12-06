# Preferred build entry: `hoshi build` via .hoshi-build.yaml (https://github.com/Hoshivel/hoshi-build).
# This script is kept as a standalone Windows fallback when hoshi-build is not installed.
# Requires a compatible Go toolchain from go.mod. Compiled web assets are in git.
$ErrorActionPreference = 'Stop'
$original = @{}
foreach ($name in 'GOOS','GOARCH','CGO_ENABLED','GOAMD64','GOTOOLCHAIN') {
    $original[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $env:GOAMD64 = 'v1'
    $env:GOTOOLCHAIN = (Get-Content -Raw -Encoding UTF8 (Join-Path $PSScriptRoot 'release-versions.json') | ConvertFrom-Json).go
    New-Item -ItemType Directory -Force 'dist' | Out-Null
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o dist/multistream.exe ./cmd/multistream
    if ($LASTEXITCODE) { throw 'Windows build failed' }
    $hash = (Get-FileHash -LiteralPath 'dist/multistream.exe' -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText((Join-Path (Get-Location) 'dist/SHA256SUMS'), "$hash  multistream.exe`n")
    Write-Output "$hash  multistream.exe"
} finally {
    foreach ($name in $original.Keys) {
        [Environment]::SetEnvironmentVariable($name, $original[$name], 'Process')
    }
    Pop-Location
}
