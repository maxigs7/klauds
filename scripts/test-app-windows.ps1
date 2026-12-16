# Installs the Klauds app from a local release and updates it, with the app open, to a newer one
# (see scripts/test-app-windows.sh, which builds both).
param(
    [Parameter(Mandatory)][string]$Releases,
    [Parameter(Mandatory)][string]$Old,
    [Parameter(Mandatory)][string]$New
)
$ErrorActionPreference = 'Stop'

$app = Join-Path $env:LOCALAPPDATA 'Programs\Klauds\klauds-app.exe'
$cli = Join-Path $env:LOCALAPPDATA 'Klauds\bin\klauds.exe'

function Assert([bool]$ok, [string]$what) {
    if (-not $ok) { throw "FAIL: $what" }
    Write-Host "ok: $what"
}

function FileUrl([string]$path) { 'file:///' + $path.Replace('\', '/') }

function AssertVersion([string]$want) {
    $bundled = (Get-Content -Raw -LiteralPath (Join-Path (Split-Path -Parent $app) 'klauds\VERSION')).Trim()
    Assert ($bundled -eq $want) "the app is $want (got $bundled)"
    $got = "$(& $cli version)".Trim()
    Assert ($got -eq $want) "the CLI is $want (got $got)"
}

# The app's only process, still the same one after a few seconds: it did not crash at start.
function RunningApp {
    for ($i = 0; $i -lt 30 -and -not (Get-Process -Name 'klauds-app' -ErrorAction SilentlyContinue); $i++) { Start-Sleep 1 }
    $first = @(Get-Process -Name 'klauds-app' -ErrorAction SilentlyContinue)
    Assert ($first.Count -eq 1) "one app is running (got $($first.Count))"
    Start-Sleep 10
    $now = @(Get-Process -Name 'klauds-app' -ErrorAction SilentlyContinue)
    Assert ($now.Count -eq 1 -and $now[0].Id -eq $first[0].Id) 'the app stays open'
    Assert ($now[0].Path -eq $app) "it runs from $app"
    return $now[0].Id
}

Assert (-not (Test-Path -LiteralPath $app) -and -not (Test-Path -LiteralPath $cli)) 'Klauds is not installed yet'
$env:KLAUDS_NO_SETUP = '1'

Write-Host "--- install $Old"
$env:KLAUDS_BASE_URL = FileUrl (Join-Path $Releases $Old)
$env:KLAUDS_APP = '1'
& powershell.exe -NoProfile -ExecutionPolicy Bypass -File (Join-Path $Releases "$Old\install.ps1")
Assert ($LASTEXITCODE -eq 0) 'install.ps1 succeeds'
AssertVersion $Old
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Klauds.lnk'
Assert (Test-Path -LiteralPath $shortcut) 'the Start menu has Klauds'

Write-Host '--- open it'
Start-Process -FilePath $app
$before = RunningApp

Write-Host "--- update to $New as the app's Update does"
$env:KLAUDS_API_URL = FileUrl (Join-Path $Releases 'api')
$env:KLAUDS_BASE_URL = FileUrl (Join-Path $Releases $New)
$env:KLAUDS_APP = $app
$env:KLAUDS_APP_RELAUNCH = '1'
$check = (& $cli update --check) -join "`n"
Assert ($check.Contains("Klauds app $Old -> $New")) "update --check offers the app: $check"
& $cli update
Assert ($LASTEXITCODE -eq 0) 'klauds update succeeds'
AssertVersion $New
$after = RunningApp
Assert ($after -ne $before) 'the new app replaced the open one'
$check = (& $cli update --check) -join "`n"
Assert ($check.Contains("Klauds app $New is up to date")) "nothing is left to update: $check"
