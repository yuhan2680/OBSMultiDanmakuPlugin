# Contract tests for the report reader. Fixtures are synthetic and disposable.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$fixture = [IO.Directory]::CreateDirectory((Join-Path ([IO.Path]::GetTempPath()) ('multistream-report-fixture-' + [guid]::NewGuid().ToString('N')))).FullName
$example = Join-Path $fixture 'example.txt'
$win10 = Join-Path $fixture 'fixture10.json'
$win11 = Join-Path $fixture 'fixture11.json'
$check = Join-Path $PSScriptRoot 'compare.ps1'
function New-Sample([string]$Build) {
    $snapshot = @{system=@('System32\ntdll.dll','System32\kernel32.dll','WinSxS\test\dummy.dll');outsideSystem=@()}
    return @{
        schema='multistream.windows-runtime/v2'; startedUTC='2000-01-01T00:00:00Z'; runId=[guid]::NewGuid().ToString('N')
        sha256=$digest; applicationArchitecture='amd64'; environmentType='WindowsSandbox'; developerTools=@()
        osBuild=$Build; productType=1; osVersion="10.0.$Build"; passed=$true; listenerCount=2
        isolatedSingleFile=$true; loopbackOnly=$true; listenersReleased=$true; shutdownMs=19; startupMs=100
        moduleSnapshots=@{console=$snapshot;rtmpListening=$snapshot}
    }
}
function Invoke-Comparison($Sample) {
    $Sample | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $win11 -Encoding UTF8
    return (& $check -Executable $example -Windows10 $win10 -Windows11 $win11 | ConvertFrom-Json)
}
try {
    [IO.File]::WriteAllText($example,'This is a synthetic report parser test.')
    $digest = (Get-FileHash -LiteralPath $example).Hash
    $first = New-Sample '19045'
    $first | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $win10 -Encoding UTF8
    $result = Invoke-Comparison (New-Sample '26100')
    if (!$result.reportsConsistent -or $result.results.Count -ne 2 -or $result.sha256 -ne $digest) { throw 'Positive fixture failed' }
    $cases = [ordered]@{
        duplicate={ $r.runId=$first.runId }
        badHash={ $r.sha256='0' * 64 }
        wrongVersion={ $r.osBuild='19045'; $r.osVersion='10.0.19045' }
        server={ $r.productType=3 }
        development={ $r.environmentType='Development' }
        hosted={ $r.environmentType='Hosted' }
        detectedTools={ $r.developerTools=@('git.exe') }
        missingChecks={ $r.Remove('developerTools') }
        failed={ $r.passed=$false }
        falseString={ $r.passed='false' }
        extraListeners={ $r.listenerCount=3 }
        publicListener={ $r.loopbackOnly=$false }
        openPort={ $r.listenersReleased=$false }
        overBudget={ $r.shutdownMs=10001 }
        missingSnapshot={ $r.moduleSnapshots.Remove('console') }
        unexpectedDLL={ $r.moduleSnapshots.console.outsideSystem=@('injected.dll') }
        untrustedPath={ $r.moduleSnapshots.console.system+='System32\..\..\app.dll' }
        incomplete={ $r.moduleSnapshots.rtmpListening.system=@('System32\ntdll.dll') }
        mismatchedArchitecture={ $r.applicationArchitecture='arm64' }
    }
    foreach ($case in $cases.GetEnumerator()) {
        $r = New-Sample '26100'
        & $case.Value
        $rejected = $false
        try { $null = Invoke-Comparison $r } catch { $rejected = $true }
        if (!$rejected) { throw "Accepted an invalid fixture: $($case.Key)" }
    }
    Write-Output "Report parser passed one valid and $($cases.Count) invalid synthetic cases"
} finally {
    foreach ($name in 'fixture10.json','fixture11.json','example.txt') { [IO.File]::Delete((Join-Path $fixture $name)) }
    [IO.Directory]::Delete($fixture)
}
