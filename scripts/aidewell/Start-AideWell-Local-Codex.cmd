@echo off
setlocal
rem Opt-in: use the bundled ACP bridge and the Codex CLI on this user's PATH.
where.exe node >nul 2>&1
if errorlevel 1 (
  echo Node.js is not on PATH. Install Node.js 24 or use Start-AideWell.cmd.
  exit /b 1
)
if not defined CODEX_PATH set "CODEX_PATH=codex"
where.exe "%CODEX_PATH%" >nul 2>&1
if errorlevel 1 (
  if not exist "%CODEX_PATH%" (
    echo Codex is not on PATH. Set CODEX_PATH to your installed Codex executable.
    exit /b 1
  )
)
if not exist "%~dp0local-codex-acp\codex-acp.cmd" (
  echo This package does not include the optional local Codex ACP bridge.
  exit /b 1
)
set "PATH=%~dp0local-codex-acp;%PATH%"
call "%~dp0Start-AideWell.cmd" %*
exit /b %ERRORLEVEL%
