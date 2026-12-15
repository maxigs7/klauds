# Installs klauds on Windows from a GitHub release (published as the release asset install.ps1):
#
#   irm https://github.com/maxigs7/klauds/releases/latest/download/install.ps1 | iex
#
# Downloads klauds_windows_<arch>.zip, checks it against SHA256SUMS, puts klauds.exe and its router hardlink
# klauds-route.exe in %LOCALAPPDATA%\Klauds\bin, adds that folder to the user PATH and starts `klauds setup`.
# Re-running it updates in place: a running klauds.exe / klauds-route.exe is renamed aside (*.old, removed on the
# next run) and the claude.exe shim, if `klauds integrate shim` made one, is relinked to the new router.
# Windows PowerShell 5.1 and PowerShell 7.
#
# Env: KLAUDS_VERSION (tag, default latest), KLAUDS_REPO (default maxigs7/klauds),
#      KLAUDS_BASE_URL (download URL or local folder, overrides both; for testing), KLAUDS_INSTALL_DIR,
#      KLAUDS_NO_SETUP=1 (skip the wizard), KLAUDS_NO_PATH=1 (leave the user PATH alone), KLAUDS_FORCE=1,
#      KLAUDS_APP (the Klauds app: 1, or its klauds-app.exe, installs or updates it per user with the release's
#      Klauds-windows-amd64-setup.exe; `klauds update` sets it), KLAUDS_APP_RELAUNCH=0 (leave a running app alone).
#      KLAUDS_DESKTOP is KLAUDS_APP as the 1.0.0 alphas send it.

& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest's progress bar makes 5.1 downloads crawl

    function Say([string]$msg) { Write-Host "klauds-install: $msg" }
    function Die([string]$msg) { throw "klauds-install: $msg" } # throw, not exit: under `irm | iex` exit closes the shell

    $repo = if ($env:KLAUDS_REPO) { $env:KLAUDS_REPO } else { 'maxigs7/klauds' }
    $version = if ($env:KLAUDS_VERSION) { $env:KLAUDS_VERSION } else { 'latest' }
    $base = if ($env:KLAUDS_BASE_URL) { $env:KLAUDS_BASE_URL }
            elseif ($version -eq 'latest') { "https://github.com/$repo/releases/latest/download" }
            else { "https://github.com/$repo/releases/download/$version" }
    # Where klauds looks for the shim too: LOCALAPPDATA, else the profile's AppData\Local.
    $local = if ($env:LOCALAPPDATA) { $env:LOCALAPPDATA } else { [Environment]::GetFolderPath('LocalApplicationData') }
    if (-not $local) { $local = Join-Path $env:USERPROFILE 'AppData\Local' }
    $dest = if ($env:KLAUDS_INSTALL_DIR) { $env:KLAUDS_INSTALL_DIR } else { Join-Path $local 'Klauds' }
    $bin = Join-Path $dest 'bin'

    $machine = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($machine) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { Die "no klauds build for $machine" } }
    $archive = "klauds_windows_$arch.zip"

    $existing = Get-Command klauds -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($existing -and -not $env:KLAUDS_FORCE) {
        $from = Split-Path -Parent $existing.Source
        if ($from.TrimEnd('\') -ne $bin.TrimEnd('\')) {
            Die "$($existing.Source) is another klauds; update that copy instead (or set KLAUDS_FORCE=1)"
        }
    }

    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("klauds-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null

    function Fetch([string]$name) {
        $out = Join-Path $tmp $name
        if (Test-Path -LiteralPath $base -PathType Container) {
            Copy-Item -LiteralPath (Join-Path $base $name) -Destination $out
        } elseif ($base -like 'file:*') {
            Copy-Item -LiteralPath (Join-Path ([Uri]$base).LocalPath $name) -Destination $out
        } else {
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $out
        }
        return $out
    }

    function Verified([string]$name) {
        Say "downloading $base/$name"
        $file = Fetch $name
        $want = $null
        foreach ($line in Get-Content -LiteralPath $sums) {
            $parts = $line -split '\s+', 2
            if ($parts.Count -eq 2 -and ($parts[1] -eq $name -or $parts[1] -eq "*$name")) { $want = $parts[0].ToLower() }
        }
        # .NET rather than Get-FileHash / Expand-Archive: Windows PowerShell started from PowerShell 7 inherits its
        # PSModulePath and cannot load those script modules.
        $stream = [IO.File]::OpenRead($file)
        try { $hash = [Security.Cryptography.SHA256]::Create().ComputeHash($stream) } finally { $stream.Dispose() }
        $got = -join ($hash | ForEach-Object { $_.ToString('x2') })
        if (-not $want -or $want -ne $got) { Die "checksum mismatch for $name (expected $want, got $got)" }
        return $file
    }

    # A running exe can be renamed but not overwritten or deleted: move it aside, put the new one in its place.
    function Replace([string]$path, [scriptblock]$create) {
        if (Test-Path -LiteralPath $path) {
            Remove-Item -LiteralPath "$path.old" -Force -ErrorAction SilentlyContinue
            Rename-Item -LiteralPath $path -NewName ((Split-Path -Leaf $path) + '.old')
        }
        & $create
    }

    function Link([string]$path, [string]$target) {
        Replace $path {
            try { New-Item -ItemType HardLink -Path $path -Value $target | Out-Null }
            catch { Copy-Item -LiteralPath $target -Destination $path } # another volume: a copy routes the same
        }
    }

    try {
        $sums = Fetch 'SHA256SUMS'
        $zip = Verified $archive
        $x = Join-Path $tmp 'x'
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [IO.Compression.ZipFile]::ExtractToDirectory($zip, $x)
        $exe = Join-Path $x 'klauds.exe'
        if (-not (Test-Path -LiteralPath $exe)) { Die 'unexpected archive layout' }

        New-Item -ItemType Directory -Force -Path $bin | Out-Null
        Get-ChildItem -LiteralPath $bin -Filter '*.old' | Remove-Item -Force -ErrorAction SilentlyContinue
        $klauds = Join-Path $bin 'klauds.exe'
        Replace $klauds { Copy-Item -LiteralPath $exe -Destination $klauds }
        Link (Join-Path $bin 'klauds-route.exe') $klauds
        foreach ($f in 'README.md', 'LICENSE', 'VERSION') {
            $src = Join-Path $x $f
            if (Test-Path -LiteralPath $src) { Copy-Item -LiteralPath $src -Destination (Join-Path $dest $f) -Force }
        }
        $installed = & $klauds version
        if ($LASTEXITCODE -ne 0) { Die 'the downloaded klauds does not run on this machine' }
        Say "installed klauds $installed in $dest"

        $shim = Join-Path $local 'Klauds\shims\claude.exe'
        if (Test-Path -LiteralPath $shim) {
            Get-ChildItem -LiteralPath (Split-Path -Parent $shim) -Filter '*.old' | Remove-Item -Force -ErrorAction SilentlyContinue
            Link $shim (Join-Path $bin 'klauds-route.exe')
            Say "relinked $shim"
        }

        $app = if ($env:KLAUDS_APP) { $env:KLAUDS_APP } else { $env:KLAUDS_DESKTOP }
        if ($app) {
            if ($arch -ne 'amd64') { Die "no Klauds app build for $machine yet" }
            $setup = Verified 'Klauds-windows-amd64-setup.exe'
            # One string: NSIS reads /D= unquoted to the end of the line, spaces included.
            $setupArgs = '/S'
            if ($app -ne '1') { $setupArgs += ' /D=' + (Split-Path -Parent $app) }
            $running = Get-Process -Name 'klauds-app' -ErrorAction SilentlyContinue
            $relaunch = $running -and $env:KLAUDS_APP_RELAUNCH -ne '0'
            if ($relaunch) { $running | Stop-Process -Force; $running | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue }
            $p = Start-Process -FilePath $setup -ArgumentList $setupArgs -Wait -PassThru
            if ($p.ExitCode -ne 0) { Die "the Klauds app installer failed ($($p.ExitCode))" }
            $exe = if ($app -ne '1') { $app } else { Join-Path $local 'Programs\Klauds\klauds-app.exe' }
            Say "installed the Klauds app in $(Split-Path -Parent $exe)"
            if ($relaunch) { Start-Process -FilePath $exe }
        }
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }

    if (-not $env:KLAUDS_NO_PATH) {
        # The registry value keeps %VAR% entries (REG_EXPAND_SZ); [Environment]::SetEnvironmentVariable would expand them.
        $key = Get-Item -LiteralPath 'HKCU:\Environment'
        $userPath = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
        $dirs = @($userPath -split ';' | Where-Object { $_.Trim() })
        if (-not ($dirs | Where-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') -eq $bin.TrimEnd('\') })) {
            Set-ItemProperty -LiteralPath 'HKCU:\Environment' -Name Path -Type ExpandString -Value (($dirs + $bin) -join ';')
            # Tell Explorer, so programs started from now on see the new PATH (WM_SETTINGCHANGE "Environment").
            if (-not ('KlaudsInstall.Env' -as [type])) {
                Add-Type -Namespace KlaudsInstall -Name Env -MemberDefinition @'
[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
'@
            }
            $result = [UIntPtr]::Zero
            [void][KlaudsInstall.Env]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result)
            Say "added $bin to your user PATH (open a new terminal to use it)"
        }
        if (-not (($env:Path -split ';') | Where-Object { $_.TrimEnd('\') -eq $bin.TrimEnd('\') })) {
            $env:Path = "$bin;$env:Path"
        }
    }

    $interactive = [Environment]::UserInteractive -and -not [Console]::IsOutputRedirected
    if (-not $env:KLAUDS_NO_SETUP -and $interactive) {
        & (Join-Path $bin 'klauds.exe') setup
    } elseif (-not $env:KLAUDS_NO_SETUP) {
        Say 'next: klauds setup'
    }
}
