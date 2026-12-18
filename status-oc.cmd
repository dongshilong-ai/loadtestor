@echo off
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy RemoteSigned -File "%~dp0start-oc.ps1" -Action Status %*
if errorlevel 1 (
    echo LoadTest Status failed. See the error above.
    if "%~1"=="" pause
    exit /b 1
)
if "%~1"=="" pause
exit /b 0
