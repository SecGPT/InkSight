#!/usr/bin/env bash
# darwin zig 交叉编译包装（USE_ZIG=1 时由 Makefile 作为 CC 调用）：
# 1) 由 GOOS/GOARCH 推导 zig target（darwin: x86_64/aarch64-macos）
# 2) 版本护栏：必须使用带 lld macho 链接器的 zig（0.10/0.11）——zig 0.12+ 改用自研
#    macho 链接器，无法解析 Go>=1.20 对象（报 _runtime.covctrs 错误），不放行并给指引
# 3) 剥离 cmd/link 因 -ldflags "-s -w" 注入的 -Wl,-S / -Wl,-x（仅这两个精确参数；
#    编译步的 -x c 等原样透传）
# 4) 运行时符号由 Makefile 注入的 CGO_LDFLAGS="-Wl,-undefined,dynamic_lookup -F/-L
#    darwin-stubs" 推迟到真实 macOS 的 dyld 解析（framework/libresolv 走系统自带库；
#    桩 tbd 仅提供 install-name 生成正确的 LC_LOAD_DYLIB）
# 可用 ZIG_DARWIN=<zig路径> 指定二进制（默认 zig-0.11）
set -e
ZB="${ZIG_DARWIN:-zig-0.11}"
command -v "$ZB" >/dev/null 2>&1 || {
  echo "❌ 找不到 $ZB：darwin 交叉需 zig 0.10/0.11（lld macho）。下载 https://ziglang.org/download/0.11.0/ 后用 ZIG_DARWIN=<zig路径> 指定"; exit 1; }
V=$("$ZB" version 2>/dev/null | head -1)
case "$V" in
  0.10*|0.11*) ;;
  *) echo "❌ $ZB 版本 $V 不适用：zig 0.12+ 自研 macho 链接器无法链接 Go 对象（covctrs）；请改用 0.10/0.11 并用 ZIG_DARWIN=<zig路径> 指定"; exit 1 ;;
esac
case "${GOOS}-${GOARCH}" in
  darwin-amd64) T=x86_64-macos ;;
  darwin-arm64) T=aarch64-macos ;;
  *) echo "❌ darwin-zig-cc 包装仅支持 GOOS=darwin（当前 ${GOOS:-unset}-${GOARCH:-unset}）"; exit 1 ;;
esac
args=()
for a in "$@"; do
  case "$a" in
    -Wl,-S|-Wl,-x) ;;
    *) args+=("$a") ;;
  esac
done
exec "$ZB" cc -target "$T" "${args[@]}"
