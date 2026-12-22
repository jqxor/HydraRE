@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start.ps1" %*
set "HYDRARE_EXIT=%ERRORLEVEL%"
if not "%HYDRARE_EXIT%"=="0" pause
exit /b %HYDRARE_EXIT%
