[CmdletBinding()]
param(
    [switch]$FanoutOnly,
    [ValidateSet('1m','4h')][string]$Duration = '1m'
)
$ErrorActionPreference = 'Stop'
$tests = @('WGCWindow','DXGIDisplay','WGCDisplay','WGCWindowDefault','D3DGame','Borderless','TopmostBorderless','Exclusive','D3DFlip','FlipBorderless','FlipTopmostBorderless','FlipExclusive')
function Write-Skipped([string]$reason) {
    if ($FanoutOnly) { throw $reason }
    Write-Host "::notice::OBS capture coverage skipped: $reason"
    "### OBS synthetic capture coverage" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
    foreach ($name in $tests) { "- SKIPPED $name ($reason)" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY }
}
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or -not $env:GITHUB_RUN_ID -or -not $env:GITHUB_STEP_SUMMARY) {
    throw 'This test runs only in a dedicated GitHub-hosted Windows VM.'
}
$vm = Get-CimInstance Win32_ComputerSystem
if ($vm.Manufacturer -ne 'Microsoft Corporation' -or $vm.Model -ne 'Virtual Machine' -or (Get-Process -Id $PID).SessionId -eq 0) {
    Write-Skipped 'A dedicated interactive Microsoft VM was not available'
    return
}
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class CapturePreflight {
    [DllImport("user32")] public static extern int GetSystemMetrics(int index);
    [DllImport("user32")] public static extern IntPtr OpenInputDesktop(uint flags, bool inherit, uint access);
    [DllImport("user32")] public static extern bool CloseDesktop(IntPtr desktop);
}
'@
$inputDesktop = [CapturePreflight]::OpenInputDesktop(0,$false,0x101)
if ($inputDesktop -ne [IntPtr]::Zero) { [void][CapturePreflight]::CloseDesktop($inputDesktop) }
if ($inputDesktop -eq [IntPtr]::Zero -or [CapturePreflight]::GetSystemMetrics(80) -ne 1) {
    Write-Skipped 'A single active monitor and a switchable input desktop are required'
    return
}
$digests = @{
    X64='18a68c325adbda6f6082d5281021a8d1e35a6432842800618e8690b71925c107'
    ARM64='be4796536a182f2c04c719b6edd7aa704ea4c083d5e511913d380ccfea00facf'
}
$expected = $digests[$env:RUNNER_ARCH]
if (-not $expected) { throw 'Missing official OBS archive digest for this architecture.' }
$archive = Join-Path $env:RUNNER_TEMP 'obs-capture-33.0.3.zip'
$install = Join-Path $env:RUNNER_TEMP 'obs-capture-33.0.3'
$architecture = $env:RUNNER_ARCH.ToLowerInvariant()
$url = "https://github.com/obsproject/obs-studio/releases/download/33.0.3/OBS-Studio-33.0.3-Windows-$architecture.zip"
curl.exe --location --fail --silent --show-error --retry 2 --max-time 150 --output $archive $url
if ($LASTEXITCODE -or (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) { throw 'Failed to verify the official OBS 33.0.3 archive.' }
[IO.Directory]::CreateDirectory($install) | Out-Null
tar.exe -xf $archive -C $install
if ($LASTEXITCODE) { throw 'Could not extract the verified OBS archive.' }
$exes = @(Get-ChildItem -LiteralPath $install -Filter 'obs64.exe' -Recurse -File)
if ($exes.Count -ne 1) { throw 'Expected one portable OBS executable.' }
$env:MULTISTREAM_TEST_OBS = $exes[0].FullName
function Test-ObsFanout {
    if ($env:RUNNER_ARCH -ne 'X64') { throw 'Fanout requires a Windows x64 runner.' }
    $env:MULTISTREAM_OBS_FFMPEG = (Get-Command ffmpeg.exe -ErrorAction Stop).Source
    $env:MULTISTREAM_OBS_FANOUT = $Duration
    $env:MULTISTREAM_OBS_CHAT_FIXTURE = '1'
    $timeout = if ($Duration -eq '4h') { '4h15m' } else { '4m' }
    $verified = $false
    $sessions = $false
    $measurements = @()
    $cardSamples = 0
    $cardPairs = 0
    $peakTenths = 0
    go test -tags obscheck -count=1 -json -run '^(TestInstalledStudio|TestLocalPlatformSessions)$' -timeout $timeout ./scripts/obscheck | ForEach-Object {
        $event = $_ | ConvertFrom-Json
        if ($event.Output) {
            $line = $event.Output.TrimEnd()
            Write-Host $line
            if ($event.Test -eq 'TestInstalledStudio' -and $line -match 'recording check ffmpeg=true pairs=(\d+) median=-?[\d.]+ms peak=(\d+)\.(\d)ms') {
                $cardSamples++
                $cardPairs += [int]$Matches[1]
                $peakTenths = [Math]::Max($peakTenths, (10 * [int]$Matches[2] + [int]$Matches[3]))
            }
            if ($event.Test -eq 'TestInstalledStudio' -and $line -match 'RTMP two-track reconnect|simultaneous audio/video|isolated_auto=|manual restart confirmed|publish P95=|decoded flash/tone pairs|local chat sessions closed|local token refresh|all sinks have audio and video') {
                $measurements += $line.Trim()
            }
        }
        if ($event.Test -eq 'TestInstalledStudio' -and $event.Action -eq 'pass') { $verified = $true }
        if ($event.Test -eq 'TestLocalPlatformSessions' -and $event.Action -eq 'pass') { $sessions = $true }
    }
    if ($LASTEXITCODE -or -not $verified -or -not $sessions -or $measurements.Count -ne 15) {
        throw 'OBS three-sink A/V, reconnect or simulated chat test failed or incomplete.'
    }
    "### OBS to three loopback sinks ($Duration)" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
    if ($env:MULTISTREAM_OBS_SYNC_CARD -eq 'ffmpeg') {
        if ($cardSamples -lt 7) { throw 'Missing remuxed A/V measurements.' }
        $peak = ($peakTenths / 10.0).ToString('F1', [Globalization.CultureInfo]::InvariantCulture)
        "- Matched $cardPairs flash/tone pairs in $cardSamples locally remuxed test card recordings. Peak absolute offset $peak ms." | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
    }
    "- Passed local OAuth callback, key retrieval, chat, revocation and project cleanup tests with simulated platforms." | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
    foreach ($line in $measurements) { "- $line" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY }
}
if ($FanoutOnly) {
    Test-ObsFanout
    return
}
$env:MULTISTREAM_HOSTED_CAPTURE = '1'
if (Get-Command cmake -ErrorAction SilentlyContinue) {
    $build = Join-Path $env:RUNNER_TEMP 'SyntheticD3D'
    $platform = if ($env:RUNNER_ARCH -eq 'ARM64') { 'ARM64' } else { 'x64' }
    cmake -S "$PSScriptRoot/d3d" -B $build -A $platform
    if ($LASTEXITCODE) {
        Write-Host '::notice::The Windows SDK compiler was unavailable for the Direct3D game sample.'
    } else {
        cmake --build $build --config Release
        if ($LASTEXITCODE) { throw 'The Direct3D sample did not compile.' }
        $env:MULTISTREAM_GAME_EXE = Join-Path $build 'Release/SyntheticD3D.exe'
    }
}
$outcomes = @{}
go test -tags obscheck -count=1 -json -run '^TestHostedStudioCapture$' -timeout 7m ./scripts/obscheck | ForEach-Object {
    $item = $_ | ConvertFrom-Json
    if ($item.Output) { Write-Host $item.Output.TrimEnd() }
    if ($item.Test -like 'TestHostedStudioCapture/*' -and $item.Action -in 'pass','skip','fail') {
        $outcomes[$item.Test.Split('/')[-1]] = $item.Action
    }
}
$result = $LASTEXITCODE
"### OBS 33.0.3 synthetic capture coverage ($architecture)" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
foreach ($name in $tests) {
    $label = switch ($outcomes[$name]) { 'pass' {'VERIFIED'} 'skip' {'SKIPPED'} 'fail' {'FAILED'} default {'NOT RUN'} }
    "- $label $name" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
}
if ($result) { throw 'OBS capture test failed. See the test output above.' }

# The x64 smoke step provisions an FFmpeg build with libx264. The Windows
# client ARM runner intentionally has no external encoder dependency.
if ($env:RUNNER_ARCH -eq 'X64') {
    Test-ObsFanout
}
