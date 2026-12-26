@echo off
setlocal
cd /d "%~dp0"

set "GOPATH=%~dp0.tools\gopath"
set "GOCACHE=%~dp0.tools\gocache"
set "GOBIN=%~dp0.tools\bin"
set "PATH=%GOBIN%;%PATH%"
if exist "%~dp0.tools\go\bin\go.exe" set "PATH=%~dp0.tools\go\bin;%PATH%"

where go >nul 2>&1
if errorlevel 1 (
    echo Go is required. Install Go or put it in .tools\go.
    exit /b 1
)
where npm.cmd >nul 2>&1
if errorlevel 1 (
    echo Node.js and npm are required.
    exit /b 1
)

if not exist "%GOBIN%\wails.exe" (
    echo Installing Wails CLI v2.12.0...
    go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
    if errorlevel 1 exit /b 1
)

cd /d "%~dp0src\frontend"
if not exist "node_modules\.bin\vite.cmd" (
    call npm.cmd ci
    if errorlevel 1 exit /b 1
)
if not exist "dist\wails\index.html" (
    call npm.cmd run build:wails
    if errorlevel 1 exit /b 1
)

cd /d "%~dp0src"
for /f "usebackq delims=" %%H in (`powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0dev-plugin.ps1" -ProjectRoot "%~dp0"`) do set "PLUGIN_HASH=%%H"
if not defined PLUGIN_HASH (
    echo Development plugin build failed.
    exit /b 1
)
if not exist "%~dp0src\build\bin\LazyFM27.dll" (
    echo Plugin hash was returned but DLL is missing beside the expected Wails executable.
    exit /b 1
)

echo Starting development app. Press Ctrl+C to stop.
echo Frontend changes reload live; Go changes rebuild and restart the app.
echo BepInEx plugin DLL changes require a separate build and game restart.

rem Wails generates its own Windows resources in dev mode. Temporarily move
rem the release resource file out of the Go package to avoid duplicate .rsrc.
set "DEV_ICON=%~dp0src\icon_windows_amd64.syso"
set "DEV_ICON_BACKUP=%~dp0.tools\icon_windows_amd64.syso.dev-backup"
if exist "%DEV_ICON%" (
    if exist "%DEV_ICON_BACKUP%" (
        echo Found stale dev icon backup: "%DEV_ICON_BACKUP%"
        echo Restore or move it before starting development.
        exit /b 1
    )
    move "%DEV_ICON%" "%DEV_ICON_BACKUP%" >nul
    if errorlevel 1 exit /b 1
)

"%GOBIN%\wails.exe" dev %*
set "RESULT=%ERRORLEVEL%"
if exist "%DEV_ICON_BACKUP%" move "%DEV_ICON_BACKUP%" "%DEV_ICON%" >nul
exit /b %RESULT%
