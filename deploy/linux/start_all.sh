#!/usr/bin/env bash
# 会意 InkSight 一键启动（部署包内运行；仓库内开发请用 make start）
# 用法: bash deploy/linux/start_all.sh   停止: bash deploy/linux/stop_all.sh
set -e
cd "$(dirname "$0")/../.."

# 宿主平台 → 包内二进制（bin/inksight-{server,web}-<平台>）
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)              PLAT=linux-amd64 ;;
  Linux-aarch64|Linux-arm64) PLAT=linux-arm64 ;;
  Darwin-x86_64)             PLAT=darwin-amd64 ;;
  Darwin-arm64)              PLAT=darwin-arm64 ;;
  *) echo "ERROR: 不支持的平台: $(uname -s)-$(uname -m)"; exit 1 ;;
esac
SERVER="bin/inksight-server-$PLAT"
WEB="bin/inksight-web-$PLAT"
for f in "$SERVER" "$WEB"; do
  [ -x "$f" ] || { echo "ERROR: 缺少 $f（部署包不完整，请重新 make pack）"; exit 1; }
done

# 运行库/模型提示（未就绪时引擎自动 Mock 降级，接口仍可用）
case "$PLAT" in
  windows-*) LIB_GLOB='onnxruntime.dll' ;;
  *)         LIB_GLOB='libonnxruntime.so' ;;
esac
ls libs/"$PLAT"/"$LIB_GLOB" >/dev/null 2>&1 || echo "提示: libs/$PLAT 无运行库，可执行 bash deploy/download_libs.sh 补齐"
ls models/v*/det.onnx >/dev/null 2>&1 || echo "提示: models/ 无 OCR 模型，可执行 bash deploy/download_models.sh 下载（未就绪前 Mock 降级）"

mkdir -p .cache/logs
for f in .cache/server.pid .cache/web.pid; do
  if [ -f "$f" ] && kill -0 "$(cat "$f" 2>/dev/null)" 2>/dev/null; then
    echo ">> 服务已在运行（$f=$(cat "$f")），如需重启请先 bash deploy/linux/stop_all.sh"
    exit 0
  fi
  rm -f "$f"
done

# GODEBUG=madvdontneed=1：Go 堆扫还归还即时离 RES
GODEBUG=madvdontneed=1 nohup "$SERVER" -config configs/config.json >> .cache/logs/server.log 2>&1 & echo $! > .cache/server.pid
GODEBUG=madvdontneed=1 nohup "$WEB" -config configs/config.json >> .cache/logs/web.log 2>&1 & echo $! > .cache/web.pid
printf ">> 启动中"
n=0; ready=0
while [ "$n" -lt 120 ]; do
  if ! kill -0 "$(cat .cache/server.pid)" 2>/dev/null; then
    echo ""; echo "ERROR: 后端进程退出，最近日志:"; tail -5 .cache/logs/server.log; exit 1
  fi
  if command -v curl >/dev/null 2>&1 && curl -sf http://localhost:8006/v1/inksight/version >/dev/null 2>&1; then ready=1; break; fi
  [ $((n % 5)) -eq 4 ] && printf "."
  sleep 1; n=$((n+1))
done
echo ""
[ "$ready" -eq 1 ] && echo ">> 服务已就绪" || echo ">> 后端仍在加载模型（不影响使用，稍后访问 /v1/inksight/version 确认）"
echo "后端API : http://localhost:8006  (版本探活 /v1/inksight/version)"
echo "前端页面: http://localhost:8007"
echo "日志    : .cache/logs/server.log · .cache/logs/web.log"
echo "停止    : bash deploy/linux/stop_all.sh"
