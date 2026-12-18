@echo off
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\dev.ps1" -Action Stop
if errorlevel 1 (
    echo Unable to stop LoadTest. See the error above.
    pause
    exit /b 1
)
