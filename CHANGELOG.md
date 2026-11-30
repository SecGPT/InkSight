# 更新日志

本项目遵循语义化版本，版本号由 `backend/internal/version` 定义、构建时经 Makefile ldflags 注入。

## 1.0.0 - 2026-11-19

首个正式版本。

### 功能

- PP-OCR v4 / v5 / v6 三代模型并存，请求级选择（`auto` = v6 > v5 > v4），运行时可切换默认版本
- 同步识别 `POST /v1/inksight/ocr` 与 SSE 流式识别 `POST /v1/inksight/ocr/stream`（逐页逐行推送）
- 扫描型 PDF 提取页面图像逐页 OCR；文本型/数字版直提文字层（毫秒级无损），行级结果带页码
- 180° 文本行方向校正（PP-LCNet 方向分类模型，可选）
- 整图分析：PULC 模型整图方向转正（0/90/180/270 顺时针摆正）+ 清晰度评估（P(clear) 低于阈值告警），结果随识别/历史返回并落库
- 阅读顺序排序：行聚类算法（行内从左到右、行间从上到下），输出符合人类阅读习惯的全文
- 图片 SHA256 秒传；识别缓存（相同图片+版本+参数复用结果，`force=1` 强制重识别）
- 批量识别 `POST /v1/inksight/ocr/batch`（单批 ≤100）与历史/文件批量删除
- 识别历史、人工修正文本、文件改名/备注；文件/历史列表筛选（数值/大小表达式、日期范围）、主从抽屉、行级搜索、图片灯箱查看器（旋转/缩放/拖动/全屏）
- 首页看板：累计/今日识别量、文本行数、近 7 日趋势、模型就绪状态、最近记录
- 运行时 KV 系统设置（默认版本、缓存开关，即时生效并持久化）
- 模型/运行库缺失时自动 Mock 降级（返回模拟数据），保证服务可用

### 工程

- 纯 Golang 本地实现：ONNX Runtime（yalue/onnxruntime_go，v1.32.1 锁定）推理，无 Python/OpenCV/外部数据库/消息队列依赖，不调用外部命令行工具
- 后端 Go 直接依赖 7 个、前端 4 个（vue/vue-router/vite/plugin-vue），前端产物生产环境由 Go 静态服务托管（运行时无需 Node）
- 统一响应信封 `{code, message, payload}` 与业务错误码分段；`/v1/inksight/version` 兼作存活探针
- Makefile 一键构建/起停（`make build`、`make start`/`make stop`）、六平台交叉编译（`make inksight [os] [arch]`）与分平台部署包（`make pack <版本>`，每平台独立压缩包 `.pack/inksight-<版本>-<平台>.tar.gz`）
- 文档体系 `docs/00–08` 编号系列 + 测试方案/测试报告；第三方组件与模型许可台账见 `THIRD-PARTY-NOTICES.md` 与 `models/README.md`
