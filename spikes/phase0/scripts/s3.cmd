@echo off
rem S3 (cmd.exe): exit codes and PATH shim through the router.
rem usage: s3.cmd <bin dir>   — prints RESULT lines, always exits 0.
setlocal
set "BIN=%~1"
for %%c in (0 1 42) do (
  set STUB_EXIT=%%c
  call :run_exit %%c
)
set STUB_EXIT=
set "TMPD=%TEMP%\klauds-s3-cmd-%RANDOM%"
mkdir "%TMPD%\shims" "%TMPD%\real"
copy /y "%BIN%\router.exe" "%TMPD%\shims\claude.exe" >nul
copy /y "%BIN%\claude-stub.exe" "%TMPD%\real\claude.exe" >nul
set "PATH=%TMPD%\shims;%TMPD%\real;%PATH%"
claude --x 2> "%TMPD%\err.txt" >nul
findstr /c:"--x" "%TMPD%\err.txt" | findstr /c:"real" >nul
if errorlevel 1 (echo RESULT {"spike":"S3","shell":"cmd","probe":"path-shim-resolves-real","ok":false}) else (echo RESULT {"spike":"S3","shell":"cmd","probe":"path-shim-resolves-real","ok":true})
rmdir /s /q "%TMPD%"
exit /b 0

:run_exit
"%BIN%\router.exe" "%BIN%\claude-stub.exe" 2>nul
if "%ERRORLEVEL%"=="%1" (echo RESULT {"spike":"S3","shell":"cmd","probe":"exit-%1","ok":true}) else (echo RESULT {"spike":"S3","shell":"cmd","probe":"exit-%1","ok":false,"detail":"got %ERRORLEVEL%"})
exit /b 0
