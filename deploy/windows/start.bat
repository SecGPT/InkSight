@echo off
REM 会意 InkSight 仅启动后端 API（前台运行；部署包内使用）
setlocal
cd /d "%~dp0..\.."
set ARCH=%PROCESSOR_ARCHITECTURE%
if "%ARCH%"=="ARM64" (set PLAT=windows-arm64) else (set PLAT=windows-amd64)
if not exist .cache\logs mkdir .cache\logs
bin\inksight-server-%PLAT%.exe -config configs\config.json
endlocal
