# Validate independent reports against a local binary. This is a consistency
# check, not a signature or an attestation about how a guest was provisioned.
[CmdletBinding()]
param(
    [Parameter(Mandatory=$true)][string]$Executable,
    [Parameter(Mandatory=$true)][string]$Windows10,
    [Parameter(Mandatory=$true)][string]$Windows11
)
$ErrorActionPreference = 'Stop'
$hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $Executable).Hash
function Read-ClientResult([string]$Path, [int]$Generation) {
    $file = Get-Item -LiteralPath $Path
    if ($file.PSIsContainer -or $file.Length -gt 512KB) { throw 'Invalid report size' }
    $r = Get-Content -LiteralPath $file.FullName -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($r -is [array] -or $r.schema -cne 'multistream.windows-runtime/v2' -or
        $r.runId -cnotmatch '^[a-f0-9]{32}$' -or !$r.startedUTC) {
        throw "Windows $Generation report has an invalid format"
    }
    if ($r.sha256 -ne $hash -or $r.applicationArchitecture -notin 'amd64','arm64') { throw 'Unexpected binary' }
    if ($r.environmentType -notin 'CleanInstall','WindowsSandbox' -or $r.developerTools -isnot [array] -or $r.developerTools.Count) {
        throw 'The report requires a clean Windows installation or offline Windows Sandbox without development tools'
    }
    $build = [int]$r.osBuild
    if ($r.productType -ne 1 -or $r.osVersion -ne "10.0.$build" -or
        ($Generation -eq 10 -and ($build -lt 10240 -or $build -gt 19045)) -or
        ($Generation -eq 11 -and $build -lt 22000)) {
        throw "Expected a Windows $Generation client build"
    }
    foreach ($test in 'passed','isolatedSingleFile','loopbackOnly','listenersReleased') {
        if ($r.$test -isnot [bool] -or !$r.$test) { throw "Windows $Generation check failed ($test)" }
    }
    if ($r.listenerCount -ne 2 -or $r.cleanupError -or $r.startupMs -notmatch '^\d+$' -or
        $r.shutdownMs -notmatch '^\d+$' -or [long]$r.shutdownMs -gt 10000) {
        throw 'Listener, cleanup or timing check failed'
    }
    foreach ($stage in 'console','rtmpListening') {
        $snapshot = $r.moduleSnapshots.$stage
        if ($snapshot.outsideSystem -isnot [array] -or $snapshot.outsideSystem.Count -or
            $snapshot.system -isnot [array] -or !$snapshot.system.Count) { throw "Unexpected modules at $stage" }
        $names = foreach ($item in $snapshot.system) {
            if ($item -isnot [string] -or $item -notmatch '^(System32|SysWOW64|SysArm32|WinSxS)\\[^:\\/]+(\\[^:\\/]+)*$' -or
                $item -match '(^|\\)\.{1,2}(\\|$)') { throw 'Invalid system module path' }
            [IO.Path]::GetFileName($item)
        }
        if ($names -notcontains 'ntdll.dll' -or $names -notcontains 'kernel32.dll') { throw "Incomplete module list at $stage" }
    }
    return $r
}
$ten = Read-ClientResult $Windows10 10
$eleven = Read-ClientResult $Windows11 11
if ($ten.runId -eq $eleven.runId -or $ten.applicationArchitecture -ne $eleven.applicationArchitecture) {
    throw 'Two independent tests of the same executable are required'
}
[ordered]@{
    schema='multistream.windows-comparison/v1'
    reportsConsistent=$true; sha256=$hash; applicationArchitecture=$ten.applicationArchitecture
    results=@($ten,$eleven | Select-Object osBuild,environmentType,startedUTC,startupMs,shutdownMs)
} | ConvertTo-Json -Depth 4
