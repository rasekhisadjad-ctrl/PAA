@echo off
setlocal
cd /d "%~dp0"
title Product Analysis Agent - Diagnostics
set "PAA_HOME=%LOCALAPPDATA%\ProductAnalysisAgent"
if defined PAA_DATA_HOME set "PAA_HOME=%PAA_DATA_HOME%"
echo Product Analysis Agent 2.0.7
if exist ProductAnalysisAgent.exe (echo EXE: present) else (echo EXE: missing)
where curl.exe >nul 2>&1
if not errorlevel 1 curl.exe --noproxy "*" --silent --show-error --max-time 3 http://127.0.0.1:8765/api/health
echo Data directory: "%PAA_HOME%"
echo Log file: "%PAA_HOME%\logs\app.log"
pause
