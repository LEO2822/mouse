# Release builds pin the application and the unmodified Git for Windows runtime.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    $version = '@VERSION@'
    $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    switch ($arch) {
        'AMD64' {
            $asset = 'mouse-windows-amd64.exe'
            $appHash = '@mouse-windows-amd64.exe@'
            $gitUrl = 'https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/PortableGit-2.56.1.2-64-bit.7z.exe'
            $gitHash = '61c3b2828a05e801c8b0f70abfd6df3d8af8c25dfd117d96aadb28f6f326f391'
        }
        'ARM64' {
            $asset = 'mouse-windows-arm64.exe'
            $appHash = '@mouse-windows-arm64.exe@'
            $gitUrl = 'https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/PortableGit-2.56.1.2-arm64.7z.exe'
            $gitHash = '6f417e0941afd7fb2db81ffea2984bb77b8df23e595cb183bc38fb3b6d43e30e'
        }
        default { throw 'Mouse requires x64 or ARM64 Windows.' }
    }
    if ($appHash -notmatch '^[0-9a-f]{64}$') { throw 'Use install.ps1 from a published release.' }
    function Get-VerifiedFile($url, $file, $digest) {
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $file
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $digest) {
            throw "Checksum mismatch for $url. The download was not installed."
        }
    }
    function Move-InstallFolder($from, $to) {
        # Windows can hold a new executable briefly after the version check exits.
        for ($attempt = 0; ; $attempt++) {
            try {
                [IO.Directory]::Move($from, $to)
                return
            } catch [IO.IOException], [UnauthorizedAccessException] {
                if ($attempt -ge 20 -or (Test-Path -LiteralPath $to) -or !(Test-Path -LiteralPath $from)) { throw }
                Start-Sleep -Milliseconds 250
            }
        }
    }

    $parent = Join-Path $env:LOCALAPPDATA 'Programs'
    $target = Join-Path $parent 'Mouse'
    $work = Join-Path $parent ("mouse-setup-" + [guid]::NewGuid())
    $stage = Join-Path $work 'app'
    $old = Join-Path $work 'previous'
    $marker = '.mouse-install'
    $updating = Test-Path -LiteralPath $target
    if ($updating) {
        $other = Get-ChildItem -LiteralPath $target -Force | Where-Object {
            $_.Name -notin @($marker, 'mouse.exe', 'runtime') -or ($_.Attributes -band [IO.FileAttributes]::ReparsePoint)
        }
        if ($other -or ((Get-Item -LiteralPath $target).Attributes -band [IO.FileAttributes]::ReparsePoint) -or
            !(Test-Path -LiteralPath "$target\$marker" -PathType Leaf) -or
            !(Test-Path -LiteralPath "$target\mouse.exe" -PathType Leaf) -or
            ((Get-FileHash -LiteralPath "$target\mouse.exe").Hash -ne (Get-Content -LiteralPath "$target\$marker" -Raw).Trim())) {
            throw "Move the existing $target aside before installing."
        }
    }
    [void][IO.Directory]::CreateDirectory($stage)
    try {
        Get-VerifiedFile "https://github.com/LEO2822/mouse/releases/download/v$version/$asset" "$stage\mouse.exe" $appHash
        Get-VerifiedFile $gitUrl "$work\PortableGit.7z.exe" $gitHash
        $unpack = Start-Process -FilePath "$work\PortableGit.7z.exe" -WorkingDirectory $work -ArgumentList '-y -gm2' -Wait -PassThru
        if ($unpack.ExitCode -ne 0) { throw 'Could not extract the Bash runtime.' }
        Move-InstallFolder "$work\PortableGit" "$stage\runtime"
        if (!(Test-Path -LiteralPath "$stage\runtime\cmd\git.exe" -PathType Leaf)) { throw 'Missing Git runtime.' }
        $bashVersion = & "$stage\runtime\usr\bin\bash.exe" --noprofile --norc --version
        if ($LASTEXITCODE -ne 0 -or !($bashVersion -match 'GNU bash')) { throw 'Bash failed to start.' }
        if ((& "$stage\mouse.exe" --version) -ne "mouse $version") { throw 'Mouse failed the version check.' }
        Set-Content -LiteralPath "$stage\$marker" -Value $appHash -Encoding Ascii
        if ($updating) { Move-InstallFolder $target $old }
        try {
            Move-InstallFolder $stage $target
        } catch {
            if (Test-Path -LiteralPath $old) { Move-InstallFolder $old $target }
            throw
        }
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if (($userPath -split ';') -notcontains $target) {
            [Environment]::SetEnvironmentVariable('Path', ($userPath + ';' + $target).TrimStart(';'), 'User')
        }
        if (($env:PATH -split ';') -notcontains $target) { $env:PATH = "$target;" + $env:PATH }
        Write-Host "Installed Mouse $version. Run mouse in your project folder."
    } finally {
        if ((Test-Path -LiteralPath $old) -and (Test-Path -LiteralPath $stage)) {
            Write-Warning "Your old installation is in $old."
        } else {
            Remove-Item -LiteralPath $work -Recurse -Force
        }
    }
}
