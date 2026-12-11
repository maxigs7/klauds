# S1 / S6 on a Windows runner with the real Claude Code (no sign-in, no secrets):
# where it stores credentials for a custom CLAUDE_CONFIG_DIR, what it writes there, sessions/<pid>.json.
# usage: pwsh -File s1_s6.ps1 <spikes/phase0 dir>   — prints RESULT lines, always exits 0.
param([string]$Here)
$ErrorActionPreference = 'Continue'
function Res($spike, $probe, $data) {
  $o = [ordered]@{ spike = $spike; probe = $probe } + $data
  Write-Output ("RESULT " + ($o | ConvertTo-Json -Compress -Depth 6))
}
function Snapshot($dir) {
  if (-not (Test-Path $dir)) { return @() }
  Get-ChildItem -Force -Recurse $dir | ForEach-Object { $_.FullName.Substring($dir.Length) }
}

$claude = (Get-Command claude -ErrorAction SilentlyContinue).Source
if (-not $claude) { $claude = Join-Path $env:USERPROFILE '.local\bin\claude.exe' }
Res 'S1' 'install' @{ path = $claude; exists = (Test-Path $claude); version = "$(& $claude --version 2>&1)" }

$cfg = Join-Path $env:RUNNER_TEMP 'cc-account'
New-Item -ItemType Directory -Force $cfg | Out-Null
$env:CLAUDE_CONFIG_DIR = $cfg
$credBefore = (cmdkey /list) -join "`n"

$status = & $claude auth status --json 2>&1 | Out-String
Res 'S1' 'auth-status-unsigned' @{ output = $status.Trim(); exit = $LASTEXITCODE }

# Start an interactive claude for a while (it waits at onboarding / sign-in) and look for sessions/<pid>.json.
$p = Start-Process -FilePath $claude -PassThru -WindowStyle Hidden
$seen = $null
for ($i = 0; $i -lt 40 -and -not $seen; $i++) {
  Start-Sleep -Milliseconds 500
  $f = Get-ChildItem -ErrorAction SilentlyContinue (Join-Path $cfg 'sessions') -Filter '*.json' | Select-Object -First 1
  if ($f) { $seen = $f }
}
$during = Snapshot $cfg
$sessionJson = if ($seen) { Get-Content -Raw $seen.FullName } else { $null }
$exited = $p.HasExited
if (-not $exited) { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
Start-Sleep 2
Res 'S6' 'session-file' @{
  claudePid = $p.Id; exitedOnItsOwn = $exited; exitCode = $(if ($exited) { $p.ExitCode } else { $null })
  sessionFile = $(if ($seen) { $seen.Name } else { $null }); sessionKeys = $(if ($sessionJson) { ($sessionJson | ConvertFrom-Json).PSObject.Properties.Name } else { @() })
  procStart = $(if ($sessionJson) { ($sessionJson | ConvertFrom-Json).procStart } else { $null })
  pidDomain = $(if ($sessionJson) { ($sessionJson | ConvertFrom-Json).pidDomain } else { $null })
  processStartTime = $(try { (Get-Process -Id $p.Id -ErrorAction Stop).StartTime.ToUniversalTime().ToString('o') } catch { $null })
  filesWhileRunning = @($during)
}
Res 'S6' 'after-kill' @{ files = @(Snapshot $cfg) }

$credAfter = (cmdkey /list) -join "`n"
Res 'S1' 'credential-manager-diff' @{ changed = ($credBefore -ne $credAfter); after = ($credAfter -split "`n" | Where-Object { $_ -match 'Target:' } | ForEach-Object { $_.Trim() }) }

# Rename the account dir while a claude runs in it: does Windows refuse (open handles)?
$p2 = Start-Process -FilePath $claude -PassThru -WindowStyle Hidden
Start-Sleep 4
$renameError = $null
$aliveAtRename = -not $p2.HasExited
try { Rename-Item $cfg ($cfg + '-moved') -ErrorAction Stop } catch { $renameError = "$_" }
if (-not $p2.HasExited) { Stop-Process -Id $p2.Id -Force -ErrorAction SilentlyContinue }
Res 'S6' 'rename-while-running' @{ aliveAtRename = $aliveAtRename; renameError = $renameError; renamed = (Test-Path ($cfg + '-moved')) }

# Strings of the Windows build around the credential store (same extractor as on macOS).
$real = (Get-Item $claude).Target; if (-not $real) { $real = $claude }
foreach ($pat in 'windows-credman', 'Credential Manager or the credentials file', 'Claude Code-credentials', 'tooLongForWindows') {
  $txt = python -I (Join-Path $Here 'static\extract.py') $real $pat --before 400 --after 400 --max 2 2>&1 | Out-String
  Res 'S1' "strings:$pat" @{ found = ($txt -match '== '); excerpt = $(if ($txt.Length -gt 1600) { $txt.Substring(0, 1600) } else { $txt }) }
}
exit 0
