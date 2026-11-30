#!/usr/bin/env bash
# 会意 InkSight 仅启动后端 API（前台运行，Ctrl+C 退出；部署包内使用）
set -e
cd "$(dirname "$0")/../.."
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)              PLAT=linux-amd64 ;;
  Linux-aarch64|Linux-arm64) PLAT=linux-arm64 ;;
  Darwin-x86_64)             PLAT=darwin-amd64 ;;
  Darwin-arm64)              PLAT=darwin-arm64 ;;
  *) echo "ERROR: 不支持的平台: $(uname -s)-$(uname -m)"; exit 1 ;;
esac
mkdir -p .cache/logs
exec "bin/inksight-server-$PLAT" -config configs/config.json
