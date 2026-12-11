[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
# Never run on a workstation or self-hosted runner. The ONLY test trust is a
# short-lived, non-CA leaf on a fresh Windows client VM. There is no PFX.
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or
    $env:GITHUB_EVENT_NAME -notin 'push','workflow_dispatch' -or $env:GITHUB_REF -ne 'refs/heads/main' -or
    $env:RUNNER_ARCH -ne 'ARM64' -or -not $env:GITHUB_RUN_ID -or -not $env:RUNNER_TEMP -or -not $env:GITHUB_STEP_SUMMARY) {
    throw 'MSIX acceptance is restricted to a disposable GitHub-hosted Windows client VM on main.'
}
$vm = Get-CimInstance Win32_ComputerSystem
$os = Get-CimInstance Win32_OperatingSystem
if ($vm.Manufacturer -ne 'Microsoft Corporation' -or $vm.Model -ne 'Virtual Machine' -or $os.ProductType -ne 1 -or (Get-Process -Id $PID).SessionId -eq 0) {
    throw 'Expected an interactive Microsoft-hosted Windows client VM.'
}
$base = Join-Path $env:RUNNER_TEMP ('msix-smoke-' + [guid]::NewGuid().ToString('N'))
[IO.Directory]::CreateDirectory($base) | Out-Null
$version = '10.0.26100.9457'
$archive = Join-Path $base 'sdk.nupkg'
$kit = Join-Path $base 'sdk'
curl.exe --fail --silent --show-error --location --retry 2 --max-time 180 --output $archive "https://api.nuget.org/v3-flatcontainer/microsoft.windows.sdk.buildtools/$version/microsoft.windows.sdk.buildtools.$version.nupkg"
if ($LASTEXITCODE -or (Get-FileHash -LiteralPath $archive).Hash -ne '4C2E0D85F3490E7F7C065C35B4C47FE913B1BC9627E9711AE349B2CDC7EDC791') {
    throw 'Windows SDK tool archive checksum mismatch.'
}
Add-Type -AssemblyName System.IO.Compression.FileSystem
[IO.Compression.ZipFile]::ExtractToDirectory($archive, $kit)
$sdk = Join-Path $kit 'bin\10.0.26100.0\arm64'
$sign = Join-Path $sdk 'signtool.exe'
[xml]$manifest = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'AppxManifest.xml'))
$identity = $manifest.Package.Identity.Name
$publisher = $manifest.Package.Identity.Publisher
if ($identity -ne 'yuhan2680.OBSMultiDanmakuPlugin' -or $publisher -ne 'CN=MultistreamLocalPreview' -or (Get-AppxPackage -Name $identity)) {
    throw 'Unexpected identity or an existing package. No installation attempted.'
}

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class MSIXActivation {
    [ComImport, Guid("2E941141-7F97-4756-BA1D-9DECDE894A3D"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    private interface IApplicationActivationManager {
        [PreserveSig] int ActivateApplication([MarshalAs(UnmanagedType.LPWStr)] string id,
            [MarshalAs(UnmanagedType.LPWStr)] string args, uint options, out uint pid);
    }
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode, ExactSpelling=true)]
    private static extern int GetPackageFamilyName(IntPtr process, ref uint length, StringBuilder family);
    public static int Start(string family) {
        var activation = (IApplicationActivationManager)Activator.CreateInstance(
            Type.GetTypeFromCLSID(new Guid("45BA127D-10A8-46EA-8AB7-56EA9078943C")));
        try {
            uint pid;
            Marshal.ThrowExceptionForHR(activation.ActivateApplication(
                family + "!Multistream", "-no-browser -ui-port 0", 0, out pid));
            return (int)pid;
        } finally { Marshal.FinalReleaseComObject(activation); }
    }
    public static bool HasIdentity(IntPtr process, string expected) {
        uint length = 256;
        var family = new StringBuilder((int)length);
        return GetPackageFamilyName(process, ref length, family) == 0 && family.ToString() == expected;
    }
}
'@

function Test-PackageActivation($Package) {
    $started = [Diagnostics.Stopwatch]::StartNew()
    $appId = [MSIXActivation]::Start($Package.PackageFamilyName)
    $process = Get-Process -Id $appId
    if (-not [MSIXActivation]::HasIdentity($process.Handle, $Package.PackageFamilyName)) {
        throw 'The new process did not have the expected package identity.'
    }
    try {
        do {
            if ($process.HasExited) { throw 'Installed app exited before opening its console.' }
            $listen = @(Get-NetTCPConnection -OwningProcess $appId -State Listen -ErrorAction SilentlyContinue)
            if ($listen.Count -eq 1) { break }
            Start-Sleep -Milliseconds 120
        } while ($started.Elapsed.TotalSeconds -lt 15)
        if ($listen.Count -ne 1 -or $listen[0].LocalAddress -ne '127.0.0.1') {
            throw 'Installed app did not start on IPv4 loopback.'
        }
        $page = Invoke-WebRequest -UseBasicParsing -TimeoutSec 8 -Uri ('http://127.0.0.1:' + $listen[0].LocalPort + '/')
        if ($page.StatusCode -ne 200 -or $page.Content -notmatch 'room-connect-form') {
            throw 'Installed console failed its HTTP check.'
        }
        Write-Host "Verified active package identity and console for $($Package.Architecture) $($Package.Version)"
    } finally {
        # Only stop the process activated and identified above. No user files
        # or credentials exist in this disposable guest.
        if (-not $process.HasExited) { $process.Kill(); $process.WaitForExit() }
        $process.Dispose()
    }
}

function Set-FixtureSignature([string]$File) {
    & $sign sign /s My /sha1 $cert.Thumbprint /fd SHA256 $File
    if ($LASTEXITCODE) { throw 'Fixture signing failed.' }
    if ($File.EndsWith('.msix')) {
        # A test leaf is trusted by the MSIX installer, not by every generic
        # Authenticode provider. Check the embedded signature and let
        # Add-AppxPackage independently validate the complete package.
        Add-Type -AssemblyName System.Security
        $zip = [IO.Compression.ZipFile]::OpenRead($File)
        try {
            $stream = $zip.GetEntry('AppxSignature.p7x').Open()
            $bytes = [IO.MemoryStream]::new()
            try { $stream.CopyTo($bytes); $p7x = $bytes.ToArray() }
            finally { $stream.Dispose(); $bytes.Dispose() }
            if ([Text.Encoding]::ASCII.GetString($p7x,0,4) -ne 'PKCX') { throw 'Missing MSIX signature header.' }
            $cms = [Security.Cryptography.Pkcs.SignedCms]::new()
            $cms.Decode([byte[]]$p7x[4..($p7x.Length - 1)])
            $cms.CheckSignature($true)
            if ($cms.SignerInfos.Count -ne 1 -or $cms.SignerInfos[0].Certificate.Thumbprint -ne $cert.Thumbprint) {
                throw 'Unexpected package signer.'
            }
        } finally { $zip.Dispose() }
    } elseif ((Get-AuthenticodeSignature -LiteralPath $File).SignerCertificate.Thumbprint -ne $cert.Thumbprint) {
        throw 'Unexpected executable signer.'
    }
}

$cert = New-SelfSignedCertificate -Type Custom -Subject $publisher -CertStoreLocation 'Cert:\CurrentUser\My' -KeyUsage DigitalSignature -KeyExportPolicy NonExportable -HashAlgorithm SHA256 -NotAfter (Get-Date).AddHours(3) -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3','2.5.29.19={text}')
$leaf = Join-Path 'Cert:\LocalMachine\TrustedPeople' $cert.Thumbprint
$personal = Join-Path 'Cert:\CurrentUser\My' $cert.Thumbprint
$added = $false
try {
    if (Test-Path -LiteralPath $leaf) { throw 'Unexpected pre-existing test certificate.' }
    $cer = Join-Path $base 'preview.cer'
    Export-Certificate -Cert $cert -FilePath $cer | Out-Null
    Import-Certificate -FilePath $cer -CertStoreLocation 'Cert:\LocalMachine\TrustedPeople' | Out-Null
    $added = $true
    foreach ($arch in 'arm64','amd64') {
        $type = if ($arch -eq 'arm64') { 'arm64' } else { 'x64' }
        $program = Join-Path $base "app-$arch.exe"
        Copy-Item -LiteralPath (Join-Path $env:RUNNER_TEMP "windows\multistream-$arch.exe") -Destination $program
        Set-FixtureSignature $program
        $family = $null
        try {
            foreach ($v in '0.1.0.0','0.1.1.0') {
                & (Join-Path $PSScriptRoot 'build.ps1') -Executable $program -SdkBin $sdk -OutputDirectory $base -Version $v -Unsigned | Out-Null
                $file = Join-Path $base "fixture-$v-$type.msix"
                Copy-Item -LiteralPath (Join-Path $base "multistream-$v-$type-unsigned.msix") -Destination $file
                Set-FixtureSignature $file
                Add-AppxPackage -Path $file -ErrorAction Stop
                $installed = @(Get-AppxPackage -Name $identity)
                if ($installed.Count -ne 1 -or $installed[0].Version -ne $v -or $installed[0].Publisher -ne $publisher -or $installed[0].Architecture -ne $type) {
                    throw "Installed package version or architecture mismatch ($v, $type)."
                }
                $pkg = $installed[0]
                if ($family -and $family -ne $pkg.PackageFamilyName) { throw 'Upgrade changed package family.' }
                $family = $pkg.PackageFamilyName
                $exe = Join-Path $pkg.InstallLocation 'multistream.exe'
                if ((Get-FileHash -LiteralPath $program).Hash -ne (Get-FileHash -LiteralPath $exe).Hash) {
                    throw 'Installed binary did not match signed input.'
                }
                Test-PackageActivation $pkg
            }
        } finally {
            foreach ($p in @(Get-AppxPackage -Name $identity)) {
                if ($p.Publisher -eq $publisher -and $p.Version -in '0.1.0.0','0.1.1.0') {
                    Remove-AppxPackage -Package $p.PackageFullName -ErrorAction Stop
                }
            }
        }
        if (Get-AppxPackage -Name $identity) { throw 'Uninstall failed.' }
        "- VERIFIED ephemeral MSIX signature, install, activation, upgrade and uninstall ($type)" | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY
    }
} finally {
    try {
        if ($added -and (Test-Path -LiteralPath $leaf)) { Remove-Item -LiteralPath $leaf -Force }
    } finally {
        if (Test-Path -LiteralPath $personal) { Remove-Item -LiteralPath $personal -DeleteKey -Force }
    }
    if ($added -and ((Test-Path -LiteralPath $leaf) -or (Test-Path -LiteralPath $personal))) {
        throw 'Temporary certificate cleanup failed.'
    }
}
