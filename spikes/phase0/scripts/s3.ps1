# S3 (PowerShell): exit codes, stdin piping and PATH shim through the router.
# usage: pwsh -File s3.ps1 <bin dir>   — prints RESULT lines, always exits 0.
param([string]$Bin)
$router = Join-Path $Bin 'router.exe'; $stub = Join-Path $Bin 'claude-stub.exe'
function Res($probe, $ok, $detail) {
  $o = [ordered]@{ spike = 'S3'; shell = 'pwsh'; probe = $probe; ok = [bool]$ok; detail = "$detail" }
  Write-Output ("RESULT " + ($o | ConvertTo-Json -Compress))
}
foreach ($code in 0, 1, 42) {
  $env:STUB_EXIT = "$code"; & $router $stub 2>$null | Out-Null
  Res "exit-$code" ($LASTEXITCODE -eq $code) "got $LASTEXITCODE"
}
Remove-Item Env:STUB_EXIT
$env:STUB_MODE = 'echo'; $out = 'hello' | & $router $stub; Remove-Item Env:STUB_MODE
Res 'stdin-pipe' ("$out".Trim() -eq 'hello') "got $out"

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("klauds-s3-" + [guid]::NewGuid())
New-Item -ItemType Directory "$tmp\shims", "$tmp\real" | Out-Null
Copy-Item $router "$tmp\shims\claude.exe"; Copy-Item $stub "$tmp\real\claude.exe"
$oldPath = $env:PATH; $env:PATH = "$tmp\shims;$tmp\real;$oldPath"
$cmdInfo = Get-Command claude
$line = (claude --x 2>&1 | Where-Object { "$_" -like 'STUB *' } | Select-Object -First 1)
$env:PATH = $oldPath
Res 'path-shim-resolves-real' (("$line" -like '*--x*') -and ("$line" -like '*real*') -and ($cmdInfo.Source -like '*shims*')) "$($cmdInfo.Source) | $line"
Remove-Item -Recurse -Force $tmp
