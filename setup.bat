@echo off
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
  echo Go was not found. Install it with:  winget install GoLang.Go
  echo Then open a new terminal and run setup.bat again.
  exit /b 1
)
where npm >nul 2>nul
if errorlevel 1 (
  echo Node.js was not found. Install it with:  winget install OpenJS.NodeJS.LTS
  echo Then open a new terminal and run setup.bat again.
  exit /b 1
)

echo Installing the Wails build tool...
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1 || exit /b 1
for /f "delims=" %%p in ('go env GOPATH') do set "WAILS=%%p\bin\wails.exe"

echo Building lanbeam (this takes a minute the first time)...
"%WAILS%" build -clean -trimpath -ldflags "-s -w" || exit /b 1
go build -trimpath -ldflags "-s -w" -o build\bin\lanbeam-cli.exe .\cmd\lanbeam-cli || exit /b 1

echo.
echo Done. Start lanbeam with run.bat
echo The first time it runs, allow it through Windows Firewall on private networks so other devices can reach it.
