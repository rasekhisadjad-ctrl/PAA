@echo off
setlocal
cd /d "%~dp0"
set "PAA_HOME=%LOCALAPPDATA%\ProductAnalysisAgent"
if defined PAA_DATA_HOME set "PAA_HOME=%PAA_DATA_HOME%"
echo WARNING: This operation starts a new EMPTY workspace. It does NOT delete the old workspace.
echo Current data: %PAA_HOME%
echo Encrypted backups need their original backup-key.bin to be restored.
set /p C=Type RESET to continue: 
if /I not "%C%"=="RESET" exit /b 1
call STOP_PRODUCT_ANALYSIS_AGENT.cmd
if errorlevel 1 exit /b 2
if not exist "%PAA_HOME%\" exit /b 0
set "PAA_RESET_BACKUP=%PAA_HOME%.before-reset-%RANDOM%-%RANDOM%"
if exist "%PAA_RESET_BACKUP%\" exit /b 2
move "%PAA_HOME%" "%PAA_RESET_BACKUP%"
if errorlevel 1 (echo Reset staging failed. Previous data was not deleted. & pause & exit /b 2)
echo Start PAA to create a clean database.
pause
