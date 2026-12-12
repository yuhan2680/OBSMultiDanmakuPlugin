[CmdletBinding()]
param([Parameter(Mandatory=$true)][string]$Executable)
$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('multistream-sandbox-' + [guid]::NewGuid().ToString('N'))
$inputDir = [IO.Directory]::CreateDirectory((Join-Path $root 'input')).FullName
$outputDir = [IO.Directory]::CreateDirectory((Join-Path $root 'result')).FullName
[IO.File]::Copy((Get-Item -LiteralPath $Executable).FullName, (Join-Path $inputDir 'multistream.exe'))
[IO.File]::Copy((Join-Path $PSScriptRoot 'verify.ps1'), (Join-Path $inputDir 'verify.ps1'))
$inputXml = [Security.SecurityElement]::Escape($inputDir)
$outputXml = [Security.SecurityElement]::Escape($outputDir)
$configuration = @"
<Configuration>
  <Networking>Disable</Networking>
  <ClipboardRedirection>Disable</ClipboardRedirection>
  <AudioInput>Disable</AudioInput>
  <VideoInput>Disable</VideoInput>
  <PrinterRedirection>Disable</PrinterRedirection>
  <MappedFolders>
    <MappedFolder><HostFolder>$inputXml</HostFolder><SandboxFolder>C:\Fixture</SandboxFolder><ReadOnly>true</ReadOnly></MappedFolder>
    <MappedFolder><HostFolder>$outputXml</HostFolder><SandboxFolder>C:\Results</SandboxFolder><ReadOnly>false</ReadOnly></MappedFolder>
  </MappedFolders>
  <LogonCommand><Command>powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File C:\Fixture\verify.ps1 -ReportFile C:\Results\acceptance.json -EnvironmentType WindowsSandbox</Command></LogonCommand>
</Configuration>
"@
$wsb = Join-Path $root 'clean-windows.wsb'
[IO.File]::WriteAllText($wsb, $configuration)
Write-Output $wsb
