@echo off
REM 会意 InkSight 停止（部署包内运行；按可执行文件真实路径精确匹配，避免误停其他项目）
setlocal
cd /d "%~dp0..\.."
set ARCH=%PROCESSOR_ARCHITECTURE%
if "%ARCH%"=="ARM64" (set PLAT=windows-arm64) else (set PLAT=windows-amd64)
set ROOT=%cd%
set HIT=0

for %%k in (server web) do (
  set "TARGET=%ROOT%\bin\inksight-%%k-%PLAT%.exe"
  for /f "usebackq delims=" %%p in (`powershell -NoProfile -Command "Get-Process -Name 'inksight-%%k-%PLAT%' -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $env:TARGET } | ForEach-Object { $_.Id }"`) do (
    echo 已停止 inksight-%%k-%PLAT%.exe ^(PID %%p^)
    set HIT=1
  )
)

if "%HIT%"=="0" echo 前后端服务未在运行
endlocal
