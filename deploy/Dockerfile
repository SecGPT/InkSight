# 会意 InkSight 镜像（骨架：前端构建 → Go cgo 编译 → 运行时镜像；按实际环境调整）
# 构建上下文为仓库根: docker build -f deploy/Dockerfile .
FROM node:20-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json ./
RUN npm install --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.23-bookworm AS backend
RUN apt-get update && apt-get install -y --no-install-recommends gcc libc6-dev && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend/ ./backend/
RUN CGO_ENABLED=1 go build -trimpath -o out/inksight-server ./backend/cmd/inksight-server \
 && CGO_ENABLED=1 go build -trimpath -o out/inksight-web ./backend/cmd/inksight-web

FROM debian:bookworm-slim
WORKDIR /app
COPY --from=backend /src/out/ bin/
COPY --from=web /src/build/web/ build/web/
COPY configs/ configs/
RUN mkdir -p .cache/logs libs models
EXPOSE 8006 8007
ENV GODEBUG=madvdontneed=1
CMD ["/app/bin/inksight-server", "-config", "configs/config.json"]
