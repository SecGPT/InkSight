# 会意 InkSight 平台部署包

每平台独立分发的部署树（`inksight-<版本>-<平台>.tar.gz`：bin 为本平台双二进制，libs 为本平台运行库）。模型与 onnxruntime 运行库可随包（已下载时）或部署后脚本补齐。

## 目录结构

```
bin/     本平台二进制（inksight-{server,web}-<平台>[.exe]）
web/     前端静态产物（由 inksight-web 托管）
configs/ 配置文件（config.json，前端目录已指向 ./web）
libs/    本平台 onnxruntime 运行库（libs/<平台-架构>/；缺失时部署后脚本补齐）
deploy/  本平台启停脚本 + docker-compose + 下载脚本（download_models.sh / download_libs.sh）
docs/    部署相关文档（快速上手/构建与部署/接口/配置）
.cache/  运行时目录（日志/数据/存储，首次运行自动创建）
```

## 快速启动

| 环境 | 命令 |
|------|------|
| Linux / macOS | `bash deploy/linux/start_all.sh`（停止: `stop_all.sh`） |
| Windows | `deploy\windows\start_all.bat`（停止: `stop_all.bat`） |
| 容器 | `docker compose -f deploy/docker-compose.yml up -d` |

- 后端 API：http://localhost:8006（版本探活 `/v1/inksight/version`）
- 前端页面：http://localhost:8007

## 模型与运行库

```bash
bash deploy/download_models.sh        # 全部：v4+v5+v6 模型
bash deploy/download_libs.sh          # 当前平台 onnxruntime 运行库（win amd64 等可指定平台）
```

模型未就绪时引擎自动 Mock 降级，接口可用；详见 `docs/04.构建与部署.md`。
