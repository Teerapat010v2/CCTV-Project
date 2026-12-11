@echo off
rem Guru IT Vision - Windows setup launcher (asks for administrator rights by itself)
chcp 65001 >nul
net session >/dev/null 2>&1
if %errorlevel% neq 0 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
cd /d "%~dp0"
if exist "%~dp0Setup.ps1" (
  powershell -NoProfile -ExecutionPolicy Bypass -STA -File "%~dp0Setup.ps1"
) else (
  powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0install.ps1"
  pause
)
