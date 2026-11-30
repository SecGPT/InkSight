#!/usr/bin/env bash
# 下载 onnxruntime 运行库到 libs/<os>-<arch>/（运行库自治下载，与模型脚本无关）
# 用法: bash libs/download_libs.sh [os] [arch]（缺省 = 当前平台；os=linux|win，arch=amd64|arm64）
#   例: bash libs/download_libs.sh                # 当前平台
#       bash libs/download_libs.sh win amd64     # 指定平台（win/mac 等别名自动归一）
# 源: GitHub microsoft/onnxruntime releases v1.28.2；本机 Linux 可复用 Go 模块缓存 sherpa-onnx 附带库
# 范围: 仅 linux/windows（引擎探测 libonnxruntime.so / onnxruntime.dll）
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VER="1.28.2"

# 平台参数归一化（win/windows→windows、x86_64/x64→amd64、aarch64/arm64/ARM64→arm64）
norm_os() {
  case "$1" in
    win|windows) echo windows ;;
    linux)       echo linux ;;
    *)           echo "$1" ;;
  esac
}
norm_arch() {
  case "$1" in
    x86_64|x64)          echo amd64 ;;
    aarch64|arm64|ARM64) echo arm64 ;;
    *)                   echo "$1" ;;
  esac
}

# 宿主平台探测（Git Bash / WSL / Linux）
UNAME_S="$(uname -s)"; UNAME_M="$(uname -m)"
case "$UNAME_S" in
  MINGW*|MSYS*|CYGWIN*) HOST_OS=windows ;;
  *)                    HOST_OS=linux ;;
esac
case "$UNAME_M" in
  aarch64|arm64|ARM64) HOST_ARCH=arm64 ;;
  *)                   HOST_ARCH=amd64 ;;
esac

OS="$(norm_os "${1:-$HOST_OS}")"
ARCH="$(norm_arch "${2:-$HOST_ARCH}")"

case "$OS-$ARCH" in
  linux-amd64)   LIBDIR=libs/linux-amd64;   ORT_PKG=onnxruntime-linux-x64;     LIBNAME=libonnxruntime.so; EXT=tgz ;;
  linux-arm64)   LIBDIR=libs/linux-arm64;   ORT_PKG=onnxruntime-linux-aarch64; LIBNAME=libonnxruntime.so; EXT=tgz ;;
  windows-amd64) LIBDIR=libs/windows-amd64; ORT_PKG=onnxruntime-win-x64;       LIBNAME=onnxruntime.dll;   EXT=zip ;;
  windows-arm64) LIBDIR=libs/windows-arm64; ORT_PKG=onnxruntime-win-arm64;     LIBNAME=onnxruntime.dll;   EXT=zip ;;
  *) echo "ERROR: 不支持的平台 $OS-$ARCH（仅 linux/windows 的 amd64/arm64；引擎探测 .so/.dll）"; exit 1 ;;
esac

if [ -s "$ROOT/$LIBDIR/$LIBNAME" ]; then
  echo "==> $LIBDIR/$LIBNAME 已存在，跳过"
  exit 0
fi

# 本机 Linux 平台优先复用 Go 模块缓存中 sherpa-onnx 附带库（免下载）
if [ "$OS-$ARCH" = "$HOST_OS-$HOST_ARCH" ] && [ "$HOST_OS" = linux ]; then
  FOUND=$(ls "$(go env GOMODCACHE 2>/dev/null || echo "$HOME/go/pkg/mod")"/github.com/k2-fsa/sherpa-onnx-go-*@*/lib/*-unknown-linux-gnu/libonnxruntime.so 2>/dev/null | sort -r | head -1 || true)
  if [ -n "$FOUND" ]; then
    echo "==> 复用 Go 模块缓存中的 onnxruntime: $FOUND"
    mkdir -p "$ROOT/$LIBDIR" && cp "$FOUND" "$ROOT/$LIBDIR/"
    echo "✅ 就绪: $LIBDIR/$LIBNAME"
    exit 0
  fi
fi

echo "==> 从 GitHub Releases 下载 onnxruntime v$VER → $LIBDIR/"
mkdir -p "$ROOT/$LIBDIR" /tmp/ort_dl
URL="https://github.com/microsoft/onnxruntime/releases/download/v${VER}/${ORT_PKG}-${VER}.${EXT}"
if [ "$EXT" = zip ]; then
  curl -fSL --retry 3 --connect-timeout 20 "$URL" -o /tmp/ort_dl/ort.zip
  # Git Bash 无 unzip 时回退 PowerShell 展开
  if command -v unzip >/dev/null 2>&1; then
    unzip -q -o /tmp/ort_dl/ort.zip -d /tmp/ort_dl
  else
    powershell -NoProfile -Command "Expand-Archive -LiteralPath '$(cygpath -w /tmp/ort_dl/ort.zip)' -DestinationPath '$(cygpath -w /tmp/ort_dl)' -Force"
  fi
  cp "/tmp/ort_dl/${ORT_PKG}-${VER}/lib/onnxruntime.dll" "$ROOT/$LIBDIR/"
else
  curl -fSL --retry 3 --connect-timeout 20 "$URL" -o /tmp/ort_dl/ort.tgz
  tar -xzf /tmp/ort_dl/ort.tgz -C /tmp/ort_dl
  cp "/tmp/ort_dl/${ORT_PKG}-${VER}/lib/libonnxruntime.so" "$ROOT/$LIBDIR/"
fi

echo "✅ 就绪: $LIBDIR/$LIBNAME"
