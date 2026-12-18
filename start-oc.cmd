@echo off
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy RemoteSigned -File "%~dp0start-oc.ps1" -Action Start %*
if errorlevel 1 (
    echo LoadTest Start failed. See the error above.
    if "%~1"=="" pause
    exit /b 1
)
exit /b 0
