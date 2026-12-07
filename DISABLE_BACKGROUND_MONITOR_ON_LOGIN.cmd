@echo off
setlocal
schtasks.exe /delete /TN "PAA Swagger Monitor" /F
exit /b %ERRORLEVEL%
