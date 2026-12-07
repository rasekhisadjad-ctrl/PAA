@echo off
setlocal
cd /d "%~dp0"
if not exist "ProductAnalysisAgent.exe" (
 echo ProductAnalysisAgent.exe was not found
 pause
 exit /b 2
)
start "" "%~dp0ProductAnalysisAgent.exe"
exit /b 0
