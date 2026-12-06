param([string]$Duration = '4h', [ValidateRange(0,500)][int]$ChurnCycles = 0, [string]$OutputDirectory = (Join-Path ([IO.Path]::GetTempPath()) ("multistream-soak-" + [guid]::NewGuid())))
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$previousDuration = $env:MULTISTREAM_SOAK
$previousGoProcs = $env:GOMAXPROCS
$previousChurn = $env:MULTISTREAM_CHURN
try {
    $out = (New-Item -ItemType Directory -Force $OutputDirectory).FullName
    $exe = Join-Path $out 'media.test.exe'
    go test -c -o $exe ./internal/media
    if ($LASTEXITCODE) { throw 'Cannot build media test' }
    $env:MULTISTREAM_SOAK = $Duration
    $env:GOMAXPROCS = '4'
    $testPattern = '-test.run=^TestSoak$'
    if ($ChurnCycles -gt 0) {
        $testPattern = '-test.run=^TestRelayChurn$'
        $env:MULTISTREAM_CHURN = "$ChurnCycles"
    }
    $p = Start-Process -FilePath $exe -ArgumentList $testPattern,'-test.v','-test.timeout=5h' -WorkingDirectory (Resolve-Path 'internal/media') -WindowStyle Hidden -PassThru -RedirectStandardOutput (Join-Path $out 'test.log') -RedirectStandardError (Join-Path $out 'stderr.log')
    $p.ProcessorAffinity = [IntPtr]15
    Write-Output "Sample directory $out"
    $csv = Join-Path $out 'process.csv'
    'elapsed_s,cpu_s,working_set_bytes,handles,threads' | Set-Content $csv
    $timer=[Diagnostics.Stopwatch]::StartNew()
    while (!$p.WaitForExit(1000)) {
        $p.Refresh()
        if ($p.HasExited) { break }
        [string]::Format([cultureinfo]::InvariantCulture,'{0:F3},{1:F3},{2},{3},{4}', $timer.Elapsed.TotalSeconds,$p.TotalProcessorTime.TotalSeconds,$p.WorkingSet64,$p.HandleCount,$p.Threads.Count) | Add-Content $csv
    }
    Get-Content (Join-Path $out 'test.log')
    if ($p.ExitCode) { throw "Soak failed with exit code $($p.ExitCode)" }
} finally {
    $env:MULTISTREAM_SOAK = $previousDuration
    $env:GOMAXPROCS = $previousGoProcs
    $env:MULTISTREAM_CHURN = $previousChurn
    Pop-Location
}
