@echo off
REM 会意 InkSight 一键启动（部署包内运行；仓库内开发请用 make start）
REM 用法: deploy\windows\start_all.bat   停止: deploy\windows\stop_all.bat
setlocal
cd /d "%~dp0..\.."

REM 宿主架构 → 包内二进制
set ARCH=%PROCESSOR_ARCHITECTURE%
if "%ARCH%"=="ARM64" (set PLAT=windows-arm64) else (set PLAT=windows-amd64)
set SERVER=bin\inksight-server-%PLAT%.exe
set WEB=bin\inksight-web-%PLAT%.exe
if not exist "%SERVER%" (echo ERROR: 缺少 %SERVER%（部署包不完整，请重新 make pack） & exit /b 1)
if not exist "%WEB%" (echo ERROR: 缺少 %WEB%（部署包不完整，请重新 make pack） & exit /b 1)

if not exist .cache mkdir .cache
if not exist .cache\logs mkdir .cache\logs
set GODEBUG=madvdontneed=1
start /b "" %SERVER% -config configs\config.json >> .cache\logs\server.log 2>&1
start /b "" %WEB% -config configs\config.json >> .cache\logs\web.log 2>&1
echo 后端API : http://localhost:8006  (版本探活 /v1/inksight/version)
echo 前端页面: http://localhost:8007
echo 日志    : .cache\logs\server.log ^| .cache\logs\web.log
echo 停止    : deploy\windows\stop_all.bat
endlocal
