@echo off
setlocal
REM Safe per-process Antigravity launcher for AntiLocal local gateway.
REM Scopes gateway environment variables strictly to this Antigravity launch
REM without modifying HKCU\Environment or enabling --unlock-orchestrator.

set "BYOM_BASE=http://127.0.0.1:24180"
set "BYOM_BUNDLE=%~dp0config\certs\ca-bundle.pem"

set "CLOUD_CODE_URL=%BYOM_BASE%"
set "GOOGLE_GEMINI_BASE_URL=%BYOM_BASE%"
set "AICODE_ENDPOINT_URL=%BYOM_BASE%"
if "%GEMINI_API_KEY%"=="" set "GEMINI_API_KEY=agy-byom-local"
if exist "%BYOM_BUNDLE%" (
  if "%SSL_CERT_FILE%"=="" set "SSL_CERT_FILE=%BYOM_BUNDLE%"
) else (
  echo Note: %BYOM_BUNDLE% not found yet. Start start-gateway-safe.cmd first so local TLS certs are generated.
)

set "AGY_EXE="
if exist "D:\00_RPGM\01_Antigravity\Antigravity.exe" set "AGY_EXE=D:\00_RPGM\01_Antigravity\Antigravity.exe"
if "%AGY_EXE%"=="" if exist "%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe" set "AGY_EXE=%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe"
if "%AGY_EXE%"=="" if exist "%LOCALAPPDATA%\Antigravity\Antigravity.exe" set "AGY_EXE=%LOCALAPPDATA%\Antigravity\Antigravity.exe"
if "%AGY_EXE%"=="" if exist "%ProgramFiles%\Antigravity\Antigravity.exe" set "AGY_EXE=%ProgramFiles%\Antigravity\Antigravity.exe"
if "%AGY_EXE%"=="" if exist "%LOCALAPPDATA%\Programs\Antigravity IDE\Antigravity IDE.exe" set "AGY_EXE=%LOCALAPPDATA%\Programs\Antigravity IDE\Antigravity IDE.exe"
if "%AGY_EXE%"=="" if exist "%ProgramFiles%\Antigravity IDE\Antigravity IDE.exe" set "AGY_EXE=%ProgramFiles%\Antigravity IDE\Antigravity IDE.exe"

if not "%AGY_EXE%"=="" (
  echo Launching "%AGY_EXE%" routed through %BYOM_BASE%...
  start "" "%AGY_EXE%" %*
) else (
  echo Neither Antigravity.exe nor Antigravity IDE.exe was found under %LOCALAPPDATA%\Programs, %LOCALAPPDATA%, or %ProgramFiles%.
  echo Launch Antigravity manually from this shell with CLOUD_CODE_URL=%BYOM_BASE%
  pause
)
endlocal
