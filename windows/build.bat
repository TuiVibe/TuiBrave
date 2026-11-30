@echo off
setlocal
cd /d "%~dp0"
set CGO_ENABLED=0
go build -trimpath -ldflags "-H=windowsgui -s -w" -o tuibrave.exe .
if errorlevel 1 exit /b 1
echo Built %CD%\tuibrave.exe
