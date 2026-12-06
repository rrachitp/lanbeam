@echo off
setlocal
cd /d "%~dp0"
call setup.bat || exit /b 1
if exist dist rmdir /s /q dist
mkdir dist\lanbeam
copy /y build\bin\lanbeam.exe dist\lanbeam >nul
copy /y build\bin\lanbeam-cli.exe dist\lanbeam >nul
copy /y LICENSE dist\lanbeam >nul
copy /y THIRD_PARTY_NOTICES.md dist\lanbeam >nul
echo Portable build ready in dist\lanbeam
