[CmdletBinding()]
param(
    [string]$Executable = (Join-Path $PSScriptRoot 'multistream.exe'),
    [string]$ReportFile = (Join-Path $env:TEMP 'multistream-clean-report.json'),
    [ValidateSet('Development','Hosted','WindowsSandbox','CleanInstall')]
    [string]$EnvironmentType = 'Development'
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Net.Http
$exePath = (Get-Item -LiteralPath $Executable).FullName
function Get-ExecutableArchitecture([string]$Path) {
    $file = [IO.BinaryReader]::new([IO.File]::OpenRead($Path))
    try {
        if ($file.ReadUInt16() -ne 0x5a4d) { throw 'Not an executable' }
        $file.BaseStream.Position = 0x3c
        $file.BaseStream.Position = $file.ReadUInt32()
        if ($file.ReadUInt32() -ne 0x4550) { throw 'Invalid PE header' }
        switch ($file.ReadUInt16()) {
            34404 { return 'amd64' }
            43620 { return 'arm64' }
            default { throw 'Not a supported Windows executable' }
        }
    } finally { $file.Dispose() }
}
$target = Get-ExecutableArchitecture $exePath
$outPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($ReportFile)
if ([IO.Path]::GetExtension($outPath) -ne '.json' -or -not [IO.Directory]::Exists([IO.Path]::GetDirectoryName($outPath))) {
    throw 'A JSON file in an existing results directory is required'
}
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
$start.EnvironmentVariables['LOCALAPPDATA'] = $testDir
$start.EnvironmentVariables['PATH'] = Join-Path $env:SystemRoot 'System32'
$appProcess = New-Object Diagnostics.Process
$appProcess.StartInfo = $start
$report = [ordered]@{
    schema='multistream.windows-runtime/v2'; passed=$false
    runId=[guid]::NewGuid().ToString('N'); startedUTC=[DateTime]::UtcNow.ToString('o')
    environmentType=$EnvironmentType; applicationArchitecture=$target
    os=[Environment]::OSVersion.VersionString; sha256=(Get-FileHash -LiteralPath $isolatedExe -Algorithm SHA256).Hash
    isolatedSingleFile=$false; moduleSnapshots=[ordered]@{}
    loopbackOnly=$false; listenersReleased=$false
}
$transport = [Net.Http.HttpClientHandler]::new()
$transport.UseProxy = $false
$transport.AllowAutoRedirect = $false
$session = [Net.Http.HttpClient]::new($transport)
$session.Timeout = [TimeSpan]::FromSeconds(8)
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
    $report.productType = [int]$windowsVersion.ProductType
    $report.osVersion = $windowsVersion.Version
    $report.osSku = [int]$windowsVersion.OperatingSystemSKU
    $report.inspectorArchitecture = $env:PROCESSOR_ARCHITECTURE
    # Store only tool names. Neither the absence of a command nor a declared
    # environment type proves that the underlying image is clean.
    $report.developerTools = @(foreach ($tool in 'go.exe','node.exe','git.exe','cl.exe','msbuild.exe','gcc.exe','clang.exe','dotnet.exe','python.exe') {
        $cmd = Get-Command $tool -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($cmd -and $cmd.Source -notlike '*\Microsoft\WindowsApps\*') { $tool }
    })
    if (@(Get-ChildItem -LiteralPath $singleFileDir -Force).Count -ne 1) { throw 'Test directory is not isolated' }
    $report.isolatedSingleFile = $true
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
    $session.DefaultRequestHeaders.Add('Origin', $origin)
    function Invoke-TestAPI([string]$Path, [string]$Method='GET', $Payload=$null) {
        $request = [Net.Http.HttpRequestMessage]::new([Net.Http.HttpMethod]::new($Method),$origin+$Path)
        $response = $null
        try {
            if ($null -ne $Payload) {
                $body = ConvertTo-Json $Payload -Compress -Depth 12
                $request.Content = [Net.Http.StringContent]::new($body,[Text.Encoding]::UTF8,'application/json')
            }
            $response = $session.SendAsync($request).GetAwaiter().GetResult()
            $null = $response.EnsureSuccessStatusCode()
            $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
            if ($raw) { return ConvertFrom-Json -InputObject $raw }
        } catch {
            throw "Local API request failed: $Method $Path"
        } finally {
            if ($response) { $response.Dispose() }
            $request.Dispose()
        }
    }
    $token = $ticket.Fragment.Substring('#token='.Length)
    $bootstrap = Invoke-TestAPI '/api/bootstrap' 'POST' @{token=$token}
    $session.DefaultRequestHeaders.Add('X-CSRF-Token',$bootstrap.csrf)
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
    $sockets = @(Get-NetTCPConnection -State Listen -OwningProcess $appProcess.Id)
    if ($sockets.Count -ne 2 -or @($sockets | Where-Object { $_.LocalAddress -ne '127.0.0.1' -or $_.LocalPort -notin $ports }).Count -or
        @($sockets.LocalPort | Sort-Object -Unique).Count -ne 2) { throw 'Expected exactly two listeners on IPv4 loopback' }
    $report.loopbackOnly = $true
    $report.listenerCount = $sockets.Count
    Test-LoadedModules 'rtmpListening'
    # Exercise the real Exit path with both listeners open, counting HTTP time.
    $clock.Restart()
    $null = Invoke-TestAPI '/api/exit' 'POST' @{}
    $remaining = 10000 - [int]$clock.ElapsedMilliseconds
    if ($remaining -le 0 -or -not $appProcess.WaitForExit($remaining) -or $appProcess.ExitCode) { throw 'Unclean exit' }
    $ip = [Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties()
    if (@($ip.GetActiveTcpListeners() | Where-Object { $_.Port -in $ports -and $_.Address.ToString() -in '127.0.0.1','0.0.0.0','::' }).Count) {
        throw 'Expected HTTP and RTMP listeners to be released'
    }
    $report.shutdownMs = $clock.ElapsedMilliseconds
    if ($report.shutdownMs -gt 10000) { throw 'Exit exceeded the ten-second budget' }
    $report.listenersReleased = $true
    $report.passed = $true
} finally {
    $session.Dispose()
    try { if ($appProcess.Id -and -not $appProcess.HasExited) { $appProcess.Kill(); $appProcess.WaitForExit() } } catch [InvalidOperationException] {}
    $appProcess.Dispose()
    try {
        Remove-TestDirectory $testDir
    } catch {
        $report.cleanupError = 'Temporary directory cleanup failed'
        $previouslyPassed = $report.passed
        $report.passed = $false
        if ($previouslyPassed) { throw }
    } finally {
        $report | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath $outPath -Encoding UTF8
    }
}
$report | ConvertTo-Json -Depth 6
