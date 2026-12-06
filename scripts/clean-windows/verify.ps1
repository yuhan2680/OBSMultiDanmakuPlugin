[CmdletBinding()]
param(
    [string]$Executable = (Join-Path $PSScriptRoot 'multistream.exe'),
    [string]$ReportFile = (Join-Path $env:TEMP 'multistream-clean-report.json')
)
$ErrorActionPreference = 'Stop'
$exePath = (Get-Item -LiteralPath $Executable).FullName
$testDir = Join-Path ([IO.Path]::GetTempPath()) ('multistream-clean-' + [guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($testDir) | Out-Null
$singleFileDir = [IO.Directory]::CreateDirectory((Join-Path $testDir 'app')).FullName
$isolatedExe = Join-Path $singleFileDir 'multistream.exe'
[IO.File]::Copy($exePath, $isolatedExe)
$start = New-Object Diagnostics.ProcessStartInfo
$start.FileName = $isolatedExe
$start.WorkingDirectory = $singleFileDir
$start.Arguments = '-no-browser -ui-port 0'
$start.UseShellExecute = $false
$start.CreateNoWindow = $true
$start.RedirectStandardOutput = $true
$start.RedirectStandardInput = $true
$start.EnvironmentVariables['APPDATA'] = $testDir
$start.EnvironmentVariables['PATH'] = Join-Path $env:SystemRoot 'System32'
$appProcess = New-Object Diagnostics.Process
$appProcess.StartInfo = $start
$report = [ordered]@{ passed=$false; os=[Environment]::OSVersion.VersionString; sha256=(Get-FileHash -LiteralPath $isolatedExe).Hash; moduleSnapshots=[ordered]@{} }
function Remove-TestDirectory([string]$Directory) {
    $full = [IO.Path]::GetFullPath($Directory)
    $tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')
    if ([IO.Path]::GetDirectoryName($full) -ne $tempRoot -or [IO.Path]::GetFileName($full) -notmatch '^multistream-clean-[a-f0-9]{32}$') {
        throw 'Unexpected acceptance directory; cleanup stopped.'
    }
    # On Windows ARM the emulation layer may hold an exited x64 image briefly.
    $elapsed = [Diagnostics.Stopwatch]::StartNew()
    while ($true) {
        try {
            Remove-Item -LiteralPath $full -Recurse -Force -ErrorAction Stop
            return
        } catch {
            $cause = $_.Exception.GetBaseException()
            $win32 = $cause.HResult -band 0xffff
            if ($cause -isnot [UnauthorizedAccessException] -and $win32 -notin 5,32,33,145) { throw }
            if ($elapsed.Elapsed.TotalSeconds -ge 15) { throw "Acceptance directory cleanup timed out after 15 seconds (Windows error $win32)." }
            Start-Sleep -Milliseconds 200
        }
    }
}
function Test-LoadedModules([string]$Stage) {
    $appProcess.Refresh()
    $windowsRoot = [IO.Path]::GetFullPath($env:SystemRoot).TrimEnd('\')
    $windowsPrefix = $windowsRoot + '\'
    $systemModules = @()
    $unexpected = @()
    $mainSeen = $false
    foreach ($module in $appProcess.Modules) {
        $file = [IO.Path]::GetFullPath($module.FileName)
        if ($file -eq $isolatedExe) { $mainSeen = $true; continue }
        if ($file.StartsWith($windowsPrefix, [StringComparison]::OrdinalIgnoreCase)) {
            $relative = $file.Substring($windowsPrefix.Length)
            if ($relative -match '^(System32|SysWOW64|SysArm32|WinSxS)\\') {
                $systemModules += $relative
                continue
            }
        }
        # Reports can be shared; omit account names and other directories.
        $unexpected += [IO.Path]::GetFileName($file)
    }
    $names = @($systemModules | ForEach-Object { [IO.Path]::GetFileName($_) })
    $report.moduleSnapshots[$Stage] = [ordered]@{ system=@($systemModules | Sort-Object -Unique); outsideSystem=@($unexpected | Sort-Object -Unique) }
    if (-not $mainSeen -or $names -notcontains 'ntdll.dll' -or $names -notcontains 'kernel32.dll') { throw "Incomplete process module enumeration at $Stage" }
    if ($unexpected.Count) { throw "Unexpected module outside Windows runtime directories at $Stage (see report)" }
}
try {
    $windowsVersion = Get-CimInstance Win32_OperatingSystem
    $report.osCaption = $windowsVersion.Caption
    $report.osBuild = $windowsVersion.BuildNumber
    $report.inspectorArchitecture = $env:PROCESSOR_ARCHITECTURE
    $clock = [Diagnostics.Stopwatch]::StartNew()
    if (-not $appProcess.Start()) { throw 'Executable did not start' }
    $appProcess.StandardInput.Close()
    $ticket = $null
    while ($clock.Elapsed.TotalSeconds -lt 10) {
        $line = $appProcess.StandardOutput.ReadLineAsync()
        if (-not $line.Wait(10000) -or $null -eq $line.Result) { break }
        if ($line.Result -match '^http://127\.0\.0\.1:[0-9]+/#token=') { $ticket = [uri]$line.Result; break }
    }
    if (-not $ticket) { throw 'Local browser ticket was not produced' }
    $origin = $ticket.GetLeftPart([UriPartial]::Authority)
    $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $headers = @{Origin=$origin}
    function Invoke-TestAPI([string]$Path, [string]$Method='GET', $Payload=$null) {
        $argsMap = @{Uri=$origin+$Path; Method=$Method; WebSession=$session; Headers=$headers; TimeoutSec=8; UseBasicParsing=$true}
        if ($null -ne $Payload) { $argsMap.Body = [Text.Encoding]::UTF8.GetBytes((ConvertTo-Json $Payload -Compress -Depth 12)); $argsMap.ContentType='application/json' }
        try { Invoke-RestMethod @argsMap } catch { throw "Local API request failed: $Method $Path" }
    }
    $token = $ticket.Fragment.Substring('#token='.Length)
    $bootstrap = Invoke-TestAPI '/api/bootstrap' 'POST' @{token=$token}
    $headers['X-CSRF-Token'] = $bootstrap.csrf
    if ((Invoke-TestAPI '/api/status').input.state -ne 'IDLE') { throw 'Unexpected initial state' }
    $report.startupMs = $clock.ElapsedMilliseconds
    Test-LoadedModules 'console'
    $settings = Invoke-TestAPI '/api/config'
    $free = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
    $free.Start()
    try { $settings.port = $free.LocalEndpoint.Port } finally { $free.Stop() }
    $null = Invoke-TestAPI '/api/config' 'PUT' $settings
    $null = Invoke-TestAPI '/api/ingest/rotate' 'POST' @{sessionOnly=$true}
    $null = Invoke-TestAPI '/api/session/start' 'POST' @{}
    if ((Invoke-TestAPI '/api/status').input.state -ne 'LISTENING') { throw 'RTMP listener did not start' }
    $ports = @($ticket.Port, [int]$settings.port)
    $sockets = @(Get-NetTCPConnection -State Listen -OwningProcess $appProcess.Id | Where-Object { $ports -contains $_.LocalPort })
    if ($sockets.Count -ne 2 -or @($sockets | Where-Object LocalAddress -ne '127.0.0.1').Count) { throw 'Both listeners must use IPv4 loopback' }
    Test-LoadedModules 'rtmpListening'
    $null = Invoke-TestAPI '/api/session/stop' 'POST' @{}
    $clock.Restart()
    $null = Invoke-TestAPI '/api/exit' 'POST' @{}
    if (-not $appProcess.WaitForExit(10000) -or $appProcess.ExitCode) { throw 'Unclean exit' }
    $report.shutdownMs = $clock.ElapsedMilliseconds
    $report.passed = $true
} finally {
    try { if ($appProcess.Id -and -not $appProcess.HasExited) { $appProcess.Kill(); $appProcess.WaitForExit() } } catch [InvalidOperationException] {}
    $appProcess.Dispose()
    try {
        Remove-TestDirectory $testDir
    } catch {
        $report.cleanupError = $_.Exception.Message
        $previouslyPassed = $report.passed
        $report.passed = $false
        if ($previouslyPassed) { throw }
    } finally {
        $report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $ReportFile -Encoding UTF8
    }
}
$report | ConvertTo-Json -Depth 6
