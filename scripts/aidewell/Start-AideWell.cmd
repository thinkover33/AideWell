@echo off
setlocal
if not defined USERPROFILE (
  echo USERPROFILE is not set. Launch AideWell from your Windows user account.
  exit /b 1
)
set "KANDEV_HOME_DIR=%USERPROFILE%\.aidewell"
set "KANDEV_DATABASE_PATH="
set "KANDEV_BACKEND_PID_FILE="
set "KANDEV_SERVICE_METADATA="
set "KANDEV_SERVER_HOST=127.0.0.1"
"%~dp0bin\kandev.exe" start %*
exit /b %ERRORLEVEL%
