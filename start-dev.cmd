@echo off
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\dev.ps1" -Action Start %*
if errorlevel 1 (
    echo LoadTest failed. See the error above.
    pause
    exit /b 1
)
