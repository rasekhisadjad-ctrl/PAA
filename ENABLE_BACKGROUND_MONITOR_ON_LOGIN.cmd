@echo off
setlocal DisableDelayedExpansion
if not exist "%~dp0ProductAnalysisAgent.exe" (
  echo ProductAnalysisAgent.exe was not found.
  exit /b 2
)
schtasks.exe /create /TN "PAA Swagger Monitor" /TR "\"%~dp0ProductAnalysisAgent.exe\" --background" /SC ONLOGON /RU "%USERDOMAIN%\%USERNAME%" /IT /RL LIMITED /F
if errorlevel 1 exit /b 1
exit /b 0
