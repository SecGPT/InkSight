# 会意 InkSight — 构建入口
# 布局：backend/ · frontend/ · configs/ · deploy/ · docs/ · models/ · libs/<os>-<arch>/
#       build/（产物树） · .cache/（运行时） · .pack/（发布包）
# 约定：裸目标 = 当前平台；make inksight [os] [arch] = 指定平台

.DEFAULT_GOAL := help

# ---------- 基础配置 ----------
GO        ?= go
APP       ?= inksight
BUILD     ?= build
PACK      ?= .pack
CACHE     ?= .cache
PLATFORMS ?= linux-amd64 linux-arm64 windows-amd64 windows-arm64 darwin-amd64 darwin-arm64

VERSION ?= $(shell sed -n 's/^\tVersion = "\(.*\)"$$/\1/p' backend/pkg/version/version.go 2>/dev/null | head -1)
VERSION := $(or $(VERSION),1.0.0)

COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BRANCH ?= $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null || echo unknown)
BTIME  ?= $(shell TZ=Asia/Shanghai date +%Y-%m-%dT%H:%M:%S%:z)

LDFLAGS ?= -s -w -buildid= \
  -X inksight/backend/pkg/version.Version=$(VERSION) \
  -X inksight/backend/pkg/version.Commit=$(COMMIT) \
  -X inksight/backend/pkg/version.Branch=$(BRANCH) \
  -X inksight/backend/pkg/version.BuildTime=$(BTIME)

# ---------- 平台解析 ----------
norm_os   = $(if $(filter win windows,$(1)),windows,$(if $(filter mac darwin,$(1)),darwin,$(1)))
norm_arch = $(if $(filter x86_64 x64,$(1)),amd64,$(if $(filter aarch64,$(1)),arm64,$(1)))

COMMANDS := build inksight web web-build web-deps web-dev web-preview all pack build-all \
            start stop restart run models libs test lint fmt tidy clean version help
ARGS := $(filter-out $(COMMANDS),$(MAKECMDGOALS))

HOST_OS   := $(shell $(GO) env GOHOSTOS 2>/dev/null)
HOST_ARCH := $(shell $(GO) env GOHOSTARCH 2>/dev/null)
HOST      := $(HOST_OS)-$(HOST_ARCH)

ifeq ($(firstword $(MAKECMDGOALS)),inksight)
T_OS   := $(if $(word 1,$(ARGS)),$(call norm_os,$(word 1,$(ARGS))),$(HOST_OS))
T_ARCH := $(if $(word 2,$(ARGS)),$(call norm_arch,$(word 2,$(ARGS))),$(HOST_ARCH))
else
T_OS   := $(HOST_OS)
T_ARCH := $(HOST_ARCH)
endif

T_PLAT := $(T_OS)-$(T_ARCH)
T_EXT  := $(if $(filter windows,$(T_OS)),.exe)
HOST_EXT := $(if $(filter windows,$(HOST_OS)),.exe)
PACK_VERSION := $(or $(word 1,$(ARGS)),$(VERSION))

# 交叉 C 编译器：本机不需要。优先级：CC（全局）> USE_ZIG=1（zig cc 交叉，linux/windows/darwin）> CC_<os>_<arch>（默认可覆盖）
CC_linux_amd64   ?= x86_64-linux-gnu-gcc
CC_linux_arm64   ?= aarch64-linux-gnu-gcc
CC_windows_amd64 ?= x86_64-w64-mingw32-gcc
CC_windows_arm64 ?= aarch64-w64-mingw32-gcc
CC_darwin_amd64  ?= o64-clang
CC_darwin_arm64  ?= oa64-clang
ZIG      ?= zig
ZIG_DARWIN ?= zig-0.11
# USE_ZIG=1：linux/windows 用 zig cc（0.12+ 可）；darwin 经 scripts/darwin-zig-cc.sh 走
# zig 0.10/0.11（lld macho，ZIG_DARWIN= 指定二进制）+ scripts/darwin-stubs tbd 桩——
# zig 0.12+ 自研 macho 链接器无法链接 Go 对象（covctrs），darwin 构建为实验性（无真机冒烟）
ZIG_TARGET_linux-amd64   = x86_64-linux-gnu
ZIG_TARGET_linux-arm64   = aarch64-linux-gnu
ZIG_TARGET_windows-amd64 = x86_64-windows-gnu
ZIG_TARGET_windows-arm64 = aarch64-windows-gnu
CC_USER := $(if $(filter command line environment,$(origin CC)),$(CC))
CROSS_CC = $(if $(filter $(HOST),$(T_PLAT)),,$(if $(CC_USER),$(CC_USER),$(if $(filter 1 true,$(USE_ZIG)),$(if $(filter darwin,$(T_OS)),$(CURDIR)/scripts/darwin-zig-cc.sh,$(ZIG) cc -target $(ZIG_TARGET_$(T_PLAT))),$(CC_$(T_OS)_$(T_ARCH)))))

.PHONY: $(COMMANDS) _build assemble
.DELETE_ON_ERROR:

# ---------- 后端 ----------
build inksight: _build

_build:
	@set -e; cc='$(CROSS_CC)'; \
	 if [ -n "$$cc" ] && ! command -v "$${cc%% *}" >/dev/null 2>&1; then \
	 echo "❌ 缺少 C 交叉编译器 $$cc（cgo 需要）；可 CC=<编译器> / CC_$(T_OS)_$(T_ARCH)=<编译器> 指定，或 USE_ZIG=1 用 zig 交叉（linux/windows/darwin）"; exit 1; \
	 fi; \
	 echo "==> 拉取 Go 依赖"; $(GO) mod download; \
	 echo "==> 编译 $(APP) $(T_PLAT)（v$(VERSION)）"; \
	 mkdir -p $(BUILD)/bin; \
	 if [ -n "$$cc" ]; then export CC="$$cc"; fi; \
	 if [ "$(T_OS)" = darwin ]; then \
	   export ZIG_DARWIN="$(ZIG_DARWIN)"; \
	   export CGO_LDFLAGS="-Wl,-undefined,dynamic_lookup -F$(CURDIR)/scripts/darwin-stubs -L$(CURDIR)/scripts/darwin-stubs"; fi; \
	 gobuild() { CGO_ENABLED=1 GOOS=$(T_OS) GOARCH=$(T_ARCH) \
	   $(GO) build -trimpath -buildvcs=false -ldflags '$(LDFLAGS)' -o "$$1" "$$2"; \
	   if [ "$(T_OS)" = linux ] && command -v objcopy >/dev/null 2>&1; then \
	     objcopy --remove-section .comment "$$1" 2>/dev/null || true; fi; }; \
	 gobuild $(BUILD)/bin/$(APP)-server-$(T_PLAT)$(T_EXT) ./backend/cmd/inksight-server; \
	 gobuild $(BUILD)/bin/$(APP)-web-$(T_PLAT)$(T_EXT) ./backend/cmd/inksight-web; \
	 if ls libs/$(T_PLAT)/* >/dev/null 2>&1; then \
	   mkdir -p $(BUILD)/libs/$(T_PLAT); cp -f libs/$(T_PLAT)/* $(BUILD)/libs/$(T_PLAT)/; \
	   echo "==> 同步运行库 $(BUILD)/libs/$(T_PLAT)"; \
	 else \
	   echo "⚠️  libs/$(T_PLAT) 为空（make libs 补齐；缺失时引擎降级 Mock）"; \
	 fi; \
	 echo "✅ 构建完成: $(BUILD)/bin/$(APP)-{server,web}-$(T_PLAT)$(T_EXT)"

# ---------- 前端 ----------
web: ## 构建前端产物（build/web，含依赖安装）
	@cd frontend && npm install --no-fund --no-audit --loglevel=error && npm run build
	@echo "✅ 前端构建完成: $(BUILD)/web"

web-build: web

web-deps:
	@cd frontend && npm install --no-fund --no-audit --loglevel=error

web-dev:
	@cd frontend && npm run dev

web-preview:
	@cd frontend && npm run preview

# ---------- 运行 ----------
run: build
	@./$(BUILD)/bin/$(APP)-server-$(HOST)$(HOST_EXT) -config configs/config.json

start: build web
	@mkdir -p $(CACHE)/logs; \
	 for pid in $$(cat $(CACHE)/server.pid $(CACHE)/web.pid 2>/dev/null); do \
	   if kill -0 "$$pid" 2>/dev/null; then echo ">> 已在运行（PID $$pid），请先 make stop"; exit 0; fi; \
	 done; \
	 GODEBUG=madvdontneed=1 nohup ./$(BUILD)/bin/$(APP)-server-$(HOST)$(HOST_EXT) -config configs/config.json \
	   >> $(CACHE)/logs/server.log 2>&1 & echo $$! > $(CACHE)/server.pid; \
	 GODEBUG=madvdontneed=1 nohup ./$(BUILD)/bin/$(APP)-web-$(HOST)$(HOST_EXT) -config configs/config.json \
	   >> $(CACHE)/logs/web.log 2>&1 & echo $$! > $(CACHE)/web.pid; \
	 printf ">> 启动中"; i=0; \
	 while [ $$i -lt 120 ]; do \
	   kill -0 "$$(cat $(CACHE)/server.pid)" 2>/dev/null || { \
	     echo; echo "ERROR: 后端退出"; tail -5 $(CACHE)/logs/server.log; exit 1; }; \
	   if command -v curl >/dev/null 2>&1 && \
	      curl -sf http://localhost:8006/v1/inksight/version >/dev/null 2>&1; then \
	     echo " ✅"; echo ">> 后端 :8006 · 前端 :8007 · 停止 make stop"; exit 0; fi; \
	   [ $$((i % 5)) -eq 4 ] && printf "."; sleep 1; i=$$((i+1)); \
	 done; \
	 echo; echo ">> 后端仍在加载模型，稍后访问 /v1/inksight/version 确认"

# 只停止可执行文件位于本项目 build/bin/ 的进程，避免误杀其他工程
stop: ## 停止前后端服务（仅当前项目）
ifeq ($(HOST_OS),windows)
	@for k in server web; do \
	   pid=$$(cat $(CACHE)/$$k.pid 2>/dev/null); [ -n "$$pid" ] || continue; \
	   want=$$(cygpath -w "$(CURDIR)/$(BUILD)/bin/$(APP)-$$k-windows-$(HOST_ARCH).exe" 2>/dev/null); \
	   got=$$(powershell -NoProfile -Command "(Get-Process -Id $$pid -ErrorAction SilentlyContinue).Path" 2>/dev/null | tr -d '\r'); \
	   if [ "$$got" = "$$want" ]; then \
	     taskkill //PID $$pid //F >/dev/null 2>&1 && echo ">> 已停止 $$k (PID $$pid)"; \
	   else echo ">> 跳过非本项目进程: PID $$pid"; fi; \
	   rm -f $(CACHE)/$$k.pid; \
	 done
else
	@bin="$(CURDIR)/$(BUILD)/bin/$(APP)"; pids=""; \
	 exe() { [ -e /proc/$$1/exe ] && readlink -f /proc/$$1/exe 2>/dev/null || \
	   lsof -a -p $$1 -d txt -Fn 2>/dev/null | sed -n 's/^n//p' | head -1; }; \
	 for pid in $$(cat $(CACHE)/server.pid $(CACHE)/web.pid 2>/dev/null; \
	               pgrep -f '$(APP)-(server|web)-' 2>/dev/null); do \
	   kill -0 "$$pid" 2>/dev/null || continue; \
	   case "$$(exe $$pid)" in "$$bin"-*) pids="$$pids $$pid";; esac; \
	 done; \
	 rm -f $(CACHE)/server.pid $(CACHE)/web.pid; \
	 [ -n "$$pids" ] || { echo ">> 服务未在运行"; exit 0; }; \
	 echo ">> 停止:$$pids"; kill $$pids 2>/dev/null; sleep 1; kill -9 $$pids 2>/dev/null; \
	 echo ">> stop 完成"
endif

restart: stop start

models:
	@bash models/download_models.sh

libs:
	@bash libs/download_libs.sh

# ---------- 打包与质量 ----------
all: build web assemble
	@echo "✅ 构建树就绪: $(BUILD)/"

assemble:
	@rm -rf $(BUILD)/docs && mkdir -p $(BUILD)/configs $(BUILD)/docs $(BUILD)/deploy $(BUILD)/libs
	@sed 's#\./build/web#./web#' configs/config.json > $(BUILD)/configs/config.json
	@cp -r deploy/. $(BUILD)/deploy/ && rm -f $(BUILD)/deploy/package-readme.md
	@cp models/download_models.sh $(BUILD)/deploy/download_models.sh
	@cp libs/download_libs.sh $(BUILD)/deploy/download_libs.sh
	@cp deploy/package-readme.md $(BUILD)/README.md
	@cp docs/README.md docs/0[3-6].*.md $(BUILD)/docs/
	@cp models/*.sh models/*.md $(BUILD)/models/ 2>/dev/null || true
	@cp libs/*.sh libs/*.md $(BUILD)/libs/ 2>/dev/null || true
	@ls $(BUILD)/web/index.html >/dev/null 2>&1 || echo ">> 提示: 未构建前端（make web）"

build-all:
	@mkdir -p $(BUILD)/bin; rm -f $(BUILD)/bin/*
	@for p in $(PLATFORMS); do \
	   $(MAKE) --no-print-directory inksight $${p%%-*} $${p#*-} VERSION='$(VERSION)' || exit 1; \
	 done

pack: VERSION := $(PACK_VERSION)
pack: build-all web assemble
	@rm -rf $(PACK)/stage && mkdir -p $(PACK)/stage
	@for p in $(PLATFORMS); do \
	   stage="$(PACK)/stage/$(APP)-$(PACK_VERSION)-$$p"; \
	   mkdir -p "$$stage/bin" "$$stage/libs"; \
	   ext=''; [ "$${p%%-*}" = windows ] && ext='.exe'; \
	   for k in server web; do \
	     src="$(BUILD)/bin/$(APP)-$$k-$$p$$ext"; \
	     [ -f "$$src" ] || { echo "❌ 缺少 $$src；先 make build-all（或核对 PLATFORMS）"; exit 1; }; \
	     cp "$$src" "$$stage/bin/"; \
	   done; \
	   [ -d "$(BUILD)/libs/$$p" ] && cp -r "$(BUILD)/libs/$$p" "$$stage/libs/"; \
	   if [ -d "$(BUILD)/web" ]; then cp -r "$(BUILD)/web" "$$stage/web"; \
	     else echo "⚠️  无前端产物（make web），包内缺 web/"; fi; \
	   cp -r $(BUILD)/configs $(BUILD)/deploy $(BUILD)/docs "$$stage/"; \
	   if [ "$${p%%-*}" = windows ]; then rm -rf "$$stage/deploy/linux"; \
	     else rm -rf "$$stage/deploy/windows"; fi; \
	   [ -f $(BUILD)/README.md ] && cp $(BUILD)/README.md "$$stage/"; \
	   [ -d $(BUILD)/models ] && cp -r $(BUILD)/models "$$stage/"; \
	   tar -czf "$(PACK)/$(APP)-$(PACK_VERSION)-$$p.tar.gz" -C $(PACK)/stage "$(APP)-$(PACK_VERSION)-$$p"; \
	   echo "✅ 打包: $(PACK)/$(APP)-$(PACK_VERSION)-$$p.tar.gz"; \
	 done
	@rm -rf $(PACK)/stage

test:
	@CGO_ENABLED=1 $(GO) test ./...

lint:
	@$(GO) vet ./...

fmt:
	@$(GO) fmt ./...

tidy:
	@$(GO) mod tidy

clean:
	@rm -rf $(BUILD) $(PACK) frontend/dist

version:
	@echo $(VERSION)

# ---------- 帮助 ----------
help:
	@printf '%s\n' \
	'会意 InkSight 构建命令（裸目标=当前平台，make inksight <os> <arch>=指定平台）：' \
	'' \
	'  后端' \
	'    make build                本机双二进制 → build/bin/inksight-{server,web}-<平台> + build/libs/' \
	'    make inksight [os] [arch] 指定平台双二进制（省略=当前平台）' \
	'' \
	'  前端' \
	'    make web                  构建前端 → build/web（含依赖安装）' \
	'    make web-deps             仅安装前端依赖' \
	'    make web-dev              开发服务（:8007 热更新）' \
	'    make web-preview          预览前端构建产物' \
	'' \
	'  运行' \
	'    make start                构建并启动前后端（:8006 / :8007），轮询 /version 就绪' \
	'    make stop                 停止本项目前后端' \
	'    make restart              重启前后端' \
	'    make run                  前台运行后端（Ctrl+C 退出）' \
	'    make models               下载 OCR 模型（已存在跳过）' \
	'    make libs                 下载 onnxruntime 运行库（已存在跳过）' \
	'' \
	'  打包' \
	'    make all                  后端 + 前端 → 完整构建树 build/' \
	'    make pack [版本]          每平台独立部署包 → .pack/inksight-<版本>-<平台>.tar.gz（PLATFORMS= 可裁剪）' \
	'    make build-all            全平台二进制（PLATFORMS= 可裁剪）' \
	'    make test / lint / fmt    测试 / 静态检查 / 格式化' \
	'    make tidy / clean         整理依赖 / 清理 build/ 与 .pack/' \
	'    make version              打印版本号' \
	'' \
	'  平台：os=linux|win|mac  arch=amd64|arm64（win/mac/x86_64/aarch64 自动归一）' \
	'  版本：make inksight linux arm64 VERSION=1.1.0 / make pack 1.1.0' \
	'  交叉编译：CC=<编译器> 全局 / CC_<os>_<arch>=<编译器> 按平台 / USE_ZIG=1 用 zig cc 交叉（darwin 需 zig-0.11，实验性）'

# 吸收位置参数（linux arm64、1.0.0 等），避免 No rule 报错
%:
	@:
