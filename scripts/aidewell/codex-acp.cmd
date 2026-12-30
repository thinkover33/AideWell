@echo off
setlocal
if not defined CODEX_PATH (
  echo CODEX_PATH must name an installed Codex CLI. 1>&2
  exit /b 1
)
node "%~dp0bridge.mjs" %*
exit /b %ERRORLEVEL%
