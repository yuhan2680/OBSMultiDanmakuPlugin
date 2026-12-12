# Convenience launcher for an unpacked, single-architecture Windows package.
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)]
    [ValidateSet('CleanInstall','Sandbox','Compare')][string]$Mode,
    [string]$Executable
)
$ErrorActionPreference = 'Stop'
if (!$Executable) {
    $root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
    $candidates = @(Get-ChildItem -LiteralPath $root -File -Filter 'multistream-windows-*.exe')
    if ($candidates.Count -ne 1) { throw 'Please specify a single program with -Executable.' }
    $Executable = $candidates[0].FullName
}
if ($Mode -eq 'Sandbox') {
    $configuration = & (Join-Path $PSScriptRoot 'prepare.ps1') -Executable $Executable
    Write-Host 'Open this configuration on a host with Windows Sandbox enabled:'
    Write-Host $configuration
    Write-Host 'After the check, look for result\acceptance.json next to the configuration.'
    return
}
$folder = (Get-Item -LiteralPath $Executable).DirectoryName
$ten = Join-Path $folder 'windows-10.json'
$eleven = Join-Path $folder 'windows-11.json'
if ($Mode -eq 'Compare') {
    & (Join-Path $PSScriptRoot 'compare.ps1') -Executable $Executable -Windows10 $ten -Windows11 $eleven
    return
}
$os = Get-CimInstance Win32_OperatingSystem
if ($os.ProductType -ne 1 -or $os.Version -notlike '10.0.*') { throw 'Requires a Windows 10 or 11 client.' }
$report = if ([int]$os.BuildNumber -ge 22000) { $eleven } else { $ten }
if (Test-Path -LiteralPath $report) { throw 'An earlier report exists. Move it before running a new check.' }
Write-Host 'This mode is only for a fresh Windows installation without development tools.'
Write-Host 'No account, OBS or Internet connection is needed.'
& (Join-Path $PSScriptRoot 'verify.ps1') -Executable $Executable -ReportFile $report -EnvironmentType CleanInstall | Out-Null
$record = Get-Content -LiteralPath $report -Encoding UTF8 -Raw | ConvertFrom-Json
Write-Host "Report saved: $report"
if ($record.developerTools.Count) {
    throw 'Development tools detected. The result cannot count as a clean installation.'
}
Write-Host "Single-file startup passed. Exit and port release: $($record.shutdownMs) ms."
