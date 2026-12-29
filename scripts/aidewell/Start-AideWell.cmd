@echo off
setlocal
if not defined LOCALAPPDATA (
  echo LOCALAPPDATA is not set. Launch AideWell from your Windows user account.
  exit /b 1
)
set "KANDEV_HOME_DIR=%LOCALAPPDATA%\AideWell"
set "KANDEV_SERVER_HOST=127.0.0.1"
"%~dp0bin\kandev.exe" start %*
exit /b %ERRORLEVEL%
