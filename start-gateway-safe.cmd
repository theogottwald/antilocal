@echo off
setlocal
REM Safe foreground launcher for AntiLocal gateway (local models only).
REM - Disables global HKCU\Environment mutations (AGY_BYOM_NO_USER_ENV=1)
REM - Disables automatic GitHub update checks (AGY_BYOM_NO_UPDATE_CHECK=1)
REM - Keeps all config, local certs, and telemetry isolated inside .\config
REM - Runs in the foreground without Windows Startup persistence; press Ctrl+C to stop.

set "AGY_BYOM_NO_USER_ENV=1"
set "AGY_BYOM_NO_UPDATE_CHECK=1"
set "AGY_BYOM_CONFIG_DIR=%~dp0config"

if not exist "%AGY_BYOM_CONFIG_DIR%" mkdir "%AGY_BYOM_CONFIG_DIR%"

echo Starting AntiLocal gateway in isolated foreground mode...
echo Config dir: %AGY_BYOM_CONFIG_DIR%
echo Press Ctrl+C in this window to stop the gateway cleanly.
echo.

"%~dp0dist\antilocal.exe" serve --config "%AGY_BYOM_CONFIG_DIR%\config.json" %*
endlocal
