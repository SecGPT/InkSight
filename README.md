# 会意 InkSight — 智能文字识别系统

> **命名**：InkSight = Ink（墨迹/文字）+ Sight（领会）——从文字中读出意思；中文取六书之「会意」（由字形领会含义）。
> 标识符：Go module / 服务名统一为 `inksight`，面向用户展示「会意 InkSight」。

基于 ONNX Runtime 的纯 Golang 本地 OCR 服务，同时支持 **PP-OCR v4 / v5 / v6** 三代离线模型（检测→方向分类→识别完整流水线，纯 Go 实现，无 Python/OpenCV 依赖）。前后端分离布局（backend/ + frontend/），部署为统一包（bin/web/configs/libs/deploy），支持同步与 SSE 流式识别、扫描型 PDF 逐页识别、SHA256 秒传、结果缓存、批量操作、识别历史与人工修正，全部数据本地处理。

当前版本：**v1.0.0**（`backend/internal/version` 定义、构建时由 Makefile 经 ldflags 注入，`/v1/inksight/version`（兼作存活探针）与 `/v1/inksight/system-info` 同步返回）

## 文档索引

| 文档 | 内容 |
|------|------|
| [00.架构与实现](docs/00.架构与实现.md) | 总体架构、技术栈、目录结构、识别流水线、可靠性设计 |
| [01.方案设计](docs/01.方案设计.md) | 需求边界、总体方案、关键技术决策（含备选否决）、非功能设计 |
| [02.详细设计](docs/02.详细设计.md) | 领域模型与端口、识别管线、整图分析、引擎与空闲释放、持久化/缓存/SSE/前端详细设计 |
| [03.快速上手](docs/03.快速上手.md) | 30 秒启动、命令行验证、常见问题 |
| [04.构建与部署](docs/04.构建与部署.md) | 环境要求、模型下载、前端构建、Makefile 多平台交叉编译与打包、Windows 部署 |
| [05.接口文档](docs/05.接口文档.md) | 全部 REST API 与 SSE 事件、请求/响应示例 |
| [06.配置说明](docs/06.配置说明.md) | configs/config.json 全项说明、模型目录布局、运行库探测链 |
| [07.测试方案](docs/07.测试方案.md) | 测试范围与策略、单元测试清单与覆盖面、测试执行命令 |
| [08.测试报告](docs/08.测试报告.md) | 单元测试结果、冒烟与接口用例执行记录 |

## 核心功能

| 功能 | 说明 |
|------|------|
| 多版本模型 | v4/v5/v6 三代模型并存，请求级选择（`auto` = v6 > v5 > v4），运行时可切换默认版本 |
| 文字识别（同步） | `POST /v1/inksight/ocr`，返回全文 + 行级结果（四边形坐标/外接矩形/置信度） |
| 文字识别（SSE流式） | `POST /v1/inksight/ocr/stream`，逐页逐行推送，长图/多页不必等全部完成 |
| PDF 文档识别 | 扫描型提取页面图像逐页 OCR；文本型/数字版直提文字层（毫秒级无损），行级结果带页码 |
| 180°方向校正 | 可选 PP-LCNet 方向分类模型，自动纠正倒置文本行 |
| 整图分析 | 识别前 PULC 模型整图方向转正（0/90/180/270 顺时针摆正文字）+ 清晰度评估（P(clear)，低于阈值告警），结果随识别/历史返回并落库（`ocr.image_analysis` 可关） |
| 阅读顺序排序 | 行聚类算法（行内从左到右、行间从上到下），输出符合人类阅读习惯的全文 |
| 秒传 | 图片按 SHA256 去重，传 hash 免上传、复用服务器已有图片直接识别 |
| 识别缓存 | 相同图片+版本+参数复用结果；`force=1` 强制重识别 |
| 批量操作 | 批量识别（`POST /v1/inksight/ocr/batch`）、历史/文件批量删除 |
| 历史与修正 | 识别历史、人工修正文本、文件改名/备注 |
| 列表与查看 | 文件/历史列筛选（数值/大小表达式、日期范围）、识别记录主从抽屉、行级搜索、图片灯箱查看器（旋转/缩放/拖动/全屏） |
| 首页看板 | 累计/今日识别量、文本行数、近7日趋势、模型就绪状态、最近记录 |
| 系统设置 | 运行时 KV 设置（默认版本、缓存开关，即时生效并持久化） |
| Mock 降级 | 模型缺失时自动降级 Mock 引擎（返回模拟数据），保证服务可用 |

## 快速开始

```bash
make models        # 下载模型与 onnxruntime 运行库（models/ 与 libs/）
make start         # 编译后端 + 构建前端（Node 18+ 仅构建时需要）并启动 :8006 / :8007
make stop          # 停止服务（运行时日志/数据落 .cache/）
make pack 1.0.0    # 全平台打包，每平台独立压缩包 → .pack/inksight-1.0.0-<平台>.tar.gz
```

浏览器打开 http://localhost:8007。详细步骤与 Windows 部署见 [03.快速上手](docs/03.快速上手.md) / [04.构建与部署](docs/04.构建与部署.md)。

## 依赖一览（刻意保持精简）

- **后端 Go 直接依赖 7 个**：gin（HTTP）、gorm + glebarez/sqlite（纯Go SQLite）、yalue/onnxruntime_go（推理，**v1.32.1 锁定**，匹配 ORT C API 28）、x/image（bmp/tiff/webp 解码）、pdfcpu（PDF 页面图像提取，**v0.9.1 锁定**，go1.23 兼容；新版会抬高 Go 工具链要求）、dslipak/pdf（PDF 文本层提取，零传递依赖）
- 请求/任务 ID 用标准库 `crypto/rand`，配置用 `encoding/json`，日志用 `log/slog`——零额外依赖
- **前端 4 个**：vue / vue-router / vite / plugin-vue；产物 gzip 后约 58KB，生产由 Go 静态服务托管（**运行时无需 Node**）
- **运行时零外部依赖**：不需要 Python、OpenCV、外部数据库、消息队列、容器，不调用任何命令行工具（poppler/ghostscript 等）；onnxruntime 库与模型由脚本下载并自动探测
- 构建：Go **1.23+** 与 gcc（CGO）；Node 18+ 仅前端构建时需要

完整依赖清单与逐项说明见 [04.构建与部署 · 依赖总览](docs/04.构建与部署.md)。

## 构建一览（Makefile）

```bash
make help                  # 全部目标（分组说明）
make build                 # 构建本机后端 → build/bin/inksight-{server,web}-<平台> + build/libs/
make inksight [os] [arch]  # 构建指定平台后端二进制（省略=当前平台）
make start / make stop     # 本机一键起停前后端（运行时日志/数据统一 .cache/）
make all                   # 后端 + 前端构建并汇编完整构建树 build/
make pack 1.0.0            # 每平台独立部署包 .pack/inksight-1.0.0-<平台>.tar.gz
make build-all PLATFORMS="linux-amd64 windows-amd64"  # 按需交叉编译
```

所有路径均为仓库内相对路径，clone 到任意位置可直接运行。详见 [04.构建与部署](docs/04.构建与部署.md)。

## License

本项目代码采用 [MIT License](LICENSE)。

第三方组件与模型（由 `models/download_models.sh` 与 `libs/download_libs.sh` 下载，不入仓库）：
- ONNX Runtime 运行库（MIT）与 Go 绑定 yalue/onnxruntime_go（MIT）；gin / gorm / glebarez/sqlite（MIT）；golang.org/x/image、dslipak/pdf（BSD-3）；pdfcpu（Apache-2.0）；前端 vue / vue-router / vite（MIT）——逐项声明见 [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md)
- PP-OCR v4/v5/v6 检测/识别/方向模型与 PULC 整图方向/清晰度模型（Apache-2.0，PaddleOCR / PaddleClas / RapidOCR 提供）：来源、台账与商用自检清单见 [models/README.md](models/README.md)
