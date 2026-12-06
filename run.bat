@echo off
cd /d "%~dp0"
if not exist build\bin\lanbeam.exe (
  echo lanbeam is not built yet. Running setup.bat first...
  call setup.bat || exit /b 1
)
start "" build\bin\lanbeam.exe
