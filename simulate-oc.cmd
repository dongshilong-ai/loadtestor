@echo off
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy RemoteSigned -File "%~dp0start-oc.ps1" -Action Simulate %*
if errorlevel 1 (
    echo LoadTest Simulate failed. See the error above.
    if "%~1"=="" pause
    exit /b 1
)
if "%~1"=="" pause
exit /b 0
