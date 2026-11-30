# libs — 平台架构运行库

第三方动态库按平台架构分目录存放，**内容不入 git**，由本目录 `download_libs.sh` 自行下载。

## 目录约定（下载后）

```
libs/<os>-<arch>/
├── linux-amd64/     libonnxruntime.so
├── linux-arm64/     libonnxruntime.so
├── windows-amd64/   onnxruntime.dll
└── windows-arm64/   onnxruntime.dll   （多平台可并存，与 GOOS-GOARCH 一致）
```

## 下载

```bash
bash libs/download_libs.sh              # 当前平台 onnxruntime v1.28.2（已存在跳过）
bash libs/download_libs.sh win amd64    # 指定平台（linux|win + amd64|arm64，别名自动归一）
```

- 源：GitHub `microsoft/onnxruntime` releases v1.28.2（完整地址清单以 `download_libs.sh` 为准，唯一权威）。
- 本机 Linux 优先复用 Go 模块缓存中 sherpa-onnx 附带库（免下载）。
- Windows 在 Git Bash 中执行同一命令（缺 unzip 时自动回退 PowerShell 展开）。
- 仅 linux/windows（引擎探测 `libonnxruntime.so` / `onnxruntime.dll`）。

## 引擎探测顺序

`config.json` 的 `ocr.onnx_lib`（显式指定）→ `libs/<平台-架构>/` → Go 模块缓存中 sherpa-onnx 附带库 → 系统库路径（`LD_LIBRARY_PATH` / PATH）。
