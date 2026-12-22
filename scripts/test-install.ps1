# Run only on a disposable, hosted Windows runner.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted') {
    throw 'This test requires a hosted GitHub runner.'
}
$app = (Resolve-Path .\mouse.exe).Path
$version = (& $app --version).Split(' ')[1]
$arch = (go env GOARCH)
$asset = "mouse-windows-$arch.exe"
$digest = (Get-FileHash -LiteralPath $app -Algorithm SHA256).Hash
$installer = (Get-Content scripts/install.ps1 -Raw).Replace('@VERSION@', $version).Replace("@$asset@", $digest)
$env:LOCALAPPDATA = Join-Path $env:RUNNER_TEMP 'Mouse test home'
$installed = Join-Path $env:LOCALAPPDATA 'Programs\Mouse'
$archive = Join-Path $env:RUNNER_TEMP 'PortableGit.7z.exe'

# Supply the not-yet-published executable. Download the real pinned Bash archive.
function Invoke-WebRequest {
    param([switch]$UseBasicParsing, [string]$Uri, [string]$OutFile)
    if ($Uri -eq "https://github.com/LEO2822/mouse/releases/download/v$version/$asset") {
        Copy-Item -LiteralPath $app -Destination $OutFile
    } elseif ($Uri.StartsWith('https://github.com/git-for-windows/git/releases/download/')) {
        if (!(Test-Path -LiteralPath $archive)) {
            Microsoft.PowerShell.Utility\Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $archive
        }
        Copy-Item -LiteralPath $archive -Destination $OutFile
    } else {
        throw "Unexpected download URL: $Uri"
    }
}

$wrong = '0' * 64
try {
    Invoke-Expression ($installer.Replace($digest, $wrong))
    throw 'Accepted a corrupted download'
} catch {
    if ($_.Exception.Message -notlike 'Checksum mismatch*') { throw }
}
if (Test-Path $installed) { throw 'Left a partial installation' }
Invoke-Expression $installer
Invoke-Expression $installer
if ((Get-Command mouse.exe).Source -ne "$installed\mouse.exe") { throw 'Mouse is missing from PATH' }
if ((mouse.exe --version) -ne "mouse $version") { throw 'Wrong installed version' }
if (@([Environment]::GetEnvironmentVariable('Path', 'User').Split(';') | Where-Object { $_ -eq $installed }).Count -ne 1) {
    throw 'Expected a single user PATH entry'
}
& "$installed\runtime\cmd\git.exe" --version
if ($LASTEXITCODE -ne 0) { throw 'Private Git failed' }
go test -c -o "$installed\shell.test.exe" ./internal/agent
if ($LASTEXITCODE -ne 0) { throw 'Could not build shell checks' }
& "$installed\shell.test.exe" '-test.run' 'Test(Bash|ShellEnvironment|ReadSavedLog)' '-test.v'
if ($LASTEXITCODE -ne 0) { throw 'Private Bash checks failed' }
try {
    Invoke-Expression $installer
    throw 'Unexpectedly overwrote another program'
} catch {
    if ($_.Exception.Message -notlike 'Move the existing*') { throw }
}
if (!(Test-Path -LiteralPath "$installed\shell.test.exe")) { throw 'Unrelated content lost' }
