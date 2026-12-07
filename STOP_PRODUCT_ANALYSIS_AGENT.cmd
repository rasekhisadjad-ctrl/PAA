@echo off
setlocal
cd /d "%~dp0"
title Product Analysis Agent - Stop
for /f "tokens=5" %%P in ('netstat -ano -p TCP ^| findstr /R /C:"127\.0\.0\.1:8765 .*LISTENING"') do (
  taskkill /F /PID %%P /FI "IMAGENAME eq ProductAnalysisAgent.exe"
  if errorlevel 1 exit /b 1
)
exit /b 0
