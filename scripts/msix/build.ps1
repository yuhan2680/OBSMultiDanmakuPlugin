[CmdletBinding(DefaultParameterSetName='Preview')]
param(
    [Parameter(Mandatory=$true)][version]$Version,
    [Parameter(Mandatory=$true, ParameterSetName='Preview')][switch]$Unsigned,
    [Parameter(Mandatory=$true, ParameterSetName='Release')][ValidatePattern('^[0-9a-fA-F]{40}$')][string]$Thumbprint,
    [Parameter(Mandatory=$true, ParameterSetName='Release')][uri]$TimestampUrl,
    [string]$SdkBin,
    [string]$Executable = (Join-Path $PSScriptRoot '../../dist/multistream.exe'),
    [string]$OutputDirectory = (Join-Path $PSScriptRoot '../../dist')
)
$ErrorActionPreference = 'Stop'
$signed = $PSCmdlet.ParameterSetName -eq 'Release'
if ($Version.Revision -lt 0 -or ($Version.ToString().Split('.') | Where-Object { [int]$_ -gt 65535 })) {
    throw 'Supply four version components in the range 0..65535.'
}
if ($signed -and $TimestampUrl.Scheme -ne 'https') { throw 'An HTTPS RFC 3161 timestamp service is required.' }
function Find-SdkTool([string]$name) {
    if ($SdkBin) { return (Get-Item -LiteralPath (Join-Path $SdkBin $name)).FullName }
    return (Get-Command $name -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
}
$makeAppx = Find-SdkTool 'makeappx.exe'
if ($signed) {
    $signTool = Find-SdkTool 'signtool.exe'
    $cert = Get-Item -LiteralPath "Cert:\CurrentUser\My\$Thumbprint"
    if (-not $cert.HasPrivateKey) { throw 'The selected code-signing certificate needs an accessible private key.' }
}
function Sign-Artifact([string]$path) {
    & $signTool sign /s My /sha1 $Thumbprint /fd SHA256 /tr $TimestampUrl.AbsoluteUri /td SHA256 $path
    if ($LASTEXITCODE) { throw 'SignTool signing or timestamping failed.' }
    & $signTool verify /pa /all $path
    if ($LASTEXITCODE) { throw 'Authenticode verification failed.' }
}
$inputFile = (Get-Item -LiteralPath $Executable).FullName
$reader = [IO.BinaryReader]::new([IO.File]::OpenRead($inputFile))
try {
    if ($reader.ReadUInt16() -ne 0x5A4D) { throw 'Expected a Windows executable.' }
    $reader.BaseStream.Position = 0x3c
    $reader.BaseStream.Position = $reader.ReadUInt32()
    if ($reader.ReadUInt32() -ne 0x4550) { throw 'Expected a PE image.' }
    $architecture = switch ($reader.ReadUInt16()) {
        0x8664 { 'x64' }
        0xAA64 { 'arm64' }
        default { throw 'Expected an x64 or ARM64 Windows executable.' }
    }
} finally { $reader.Dispose() }
$outDir = [IO.Directory]::CreateDirectory($OutputDirectory).FullName
$suffix = if ($signed) { '' } else { '-unsigned' }
$dest = Join-Path $outDir "multistream-$Version-$architecture$suffix.msix"
if ([IO.File]::Exists($dest)) { throw "Package already exists at $dest" }
$workspace = Join-Path $outDir ('.msix-' + [guid]::NewGuid().ToString('N'))
$assets = [IO.Directory]::CreateDirectory((Join-Path $workspace 'content/Assets')).FullName
try {
    $payload = Split-Path $assets
    $program = Join-Path $payload 'multistream.exe'
    [IO.File]::Copy($inputFile, $program)
    [xml]$manifest = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'AppxManifest.xml'))
    $manifest.Package.Identity.SetAttribute('Version', $Version.ToString())
    $manifest.Package.Identity.SetAttribute('ProcessorArchitecture', $architecture)
    if ($signed) {
        Sign-Artifact $program
        $manifest.Package.Identity.SetAttribute('Publisher', $cert.Subject)
    }
    $manifest.Save((Join-Path $payload 'AppxManifest.xml'))
    Add-Type -AssemblyName System.Drawing
    $icon = [Drawing.Image]::FromFile((Resolve-Path (Join-Path $PSScriptRoot '../../internal/localui/assets/icon.png')))
    try {
        foreach ($item in @{ StoreLogo=50; SmallLogo=44; TileLogo=150 }.GetEnumerator()) {
            $bitmap = [Drawing.Bitmap]::new($icon, $item.Value, $item.Value)
            try { $bitmap.Save((Join-Path $assets ($item.Key+'.png')), [Drawing.Imaging.ImageFormat]::Png) }
            finally { $bitmap.Dispose() }
        }
    } finally { $icon.Dispose() }
    $package = Join-Path $workspace 'staged.msix'
    & $makeAppx pack /d $payload /p $package /no
    if ($LASTEXITCODE) { throw 'MakeAppx validation or packaging failed.' }
    if ($signed) { Sign-Artifact $package }
    [IO.File]::Move($package, $dest)
    Get-FileHash -LiteralPath $dest -Algorithm SHA256
} finally {
    $candidate = [IO.Path]::GetFullPath($workspace)
    if ([IO.Path]::GetDirectoryName($candidate) -eq $outDir -and [IO.Path]::GetFileName($candidate) -match '^\.msix-[0-9a-f]{32}$') {
        Remove-Item -LiteralPath $candidate -Recurse -Force
    }
}
