# lilypond-http

将 LilyPond 渲染能力封装为 HTTP 服务，支持输出 `svg/png/pdf/ps`，并提供二进制下载与 JSON（Base64）两种返回方式。

> 开发方式：Vibe Coding（以快速迭代、边做边验证为主）。

> 学习记录（AI 生成）：`docs/LEARNING.md`

> Docker 部署文档：`docs/DOCKER.md`

> ADR 决策记录：`docs/adr/README.md`

> 归档总览：`docs/ARCHIVE_SUMMARY.md`

> 故障排查：`docs/TROUBLESHOOTING.md`

> API 示例：`docs/API_EXAMPLES.md`

> 已知限制：`docs/LIMITATIONS.md`

> Vibe 过程 Q&A：`docs/VIBE_QA.md`

## 架构概览

```text
cmd/server
  -> internal/transport/http/router
      -> internal/transport/http/handler
          -> internal/render
              -> pkg/executil
```

- `internal/render`：渲染核心（调用 LilyPond、缓存、并发控制、输出聚合）
- `internal/transport/http/handler`：HTTP 输入校验、错误映射、响应组装
- `internal/transport/http/router`：路由注册与限流中间件
- `internal/transport/http/dto`：HTTP DTO 与统一响应结构
- `internal/config`：环境变量配置与默认值
- `internal/logger`：日志抽象与 zap 实现

## 目录结构

```text
.
├── cmd/server/main.go
├── internal
│   ├── config
│   ├── logger
│   ├── render
│   └── transport/http
│       ├── dto
│       ├── handler
│       └── router
└── pkg/executil
```

## API

### `POST /api/v1/render`

- 输入：`{"source":"...", "format":"svg|png|pdf|ps"}`
- 输出（二进制）：
  - 单页：直接返回目标文件（如 `image/svg+xml`）
  - 多页：返回 `application/zip`

### `POST /api/v1/render/json`

- 输入：同上
- 输出（统一 JSON）：

```json
{
  "success": true,
  "data": {
    "format": "svg",
    "page_count": 1,
    "pages": [
      {
        "name": "input.svg",
        "data": "<base64>",
        "size": 1234
      }
    ]
  }
}
```

### OpenAPI 文档

- 规范文件：`GET /openapi.yaml`
- 可视化页面：`GET /docs`

## 统一响应约定

- 成功：

```json
{
  "success": true,
  "data": {}
}
```

- 失败：

```json
{
  "success": false,
  "error": {
    "code": 400,
    "message": "..."
  }
}
```

## 关键环境变量

### 基础

- `SERVER_PORT`（默认 `3000`）
- `LILYPOND_PATH`（默认 `lilypond`）
- `LILYPOND_ARGS`（默认空）
- `LILYPOND_JAIL`（默认空）
- `LOG_LEVEL`（默认 `info`）
- `DEVELOPMENT`（默认 `true`）

### 限制与超时

- `BODY_LIMIT`（默认 `2MB`）
- `COMMAND_TIMEOUT`（默认 `30s`）
- `READ_TIMEOUT`（默认 `10s`）
- `WRITE_TIMEOUT`（默认 `60s`）
- `IDLE_TIMEOUT`（默认 `60s`）
- `MAX_SOURCE_BYTES`（默认 `256KB`）
- `MAX_OUTPUT_BYTES`（默认 `10MB`）
- `MAX_CONCURRENT_RENDERS`（默认 `2`）
- `RENDER_QUEUE_TIMEOUT`（默认 `5s`）

### 缓存

- `CACHE_DIR`（默认 `./cache`）
- `TEMP_DIR`（默认 `./tmp`）
- `CACHE_TTL`（默认 `24h`）
- `CACHE_MAX_BYTES`（默认 `256MB`）
- `CACHE_MAX_ITEMS`（默认 `500`）
- `CACHE_CLEANUP_INTERVAL`（默认 `10m`，`0` 表示关闭定时清理）

### 代理与真实 IP（用于限流）

- `TRUST_PROXY`（默认 `true`）
- `PROXY_HEADER`（默认 `X-Forwarded-For`）
- `ENABLE_IP_VALIDATION`（默认 `true`）
- `TRUSTED_PROXIES`（默认空，支持逗号/分号/空白分隔多个 IP/CIDR）
- `TRUST_PROXY_PRIVATE`（默认 `true`）
- `TRUST_PROXY_LOOPBACK`（默认 `true`）
- `TRUST_PROXY_LINK_LOCAL`（默认 `false`）

### 限流

- `RATE_LIMIT_MAX`（默认 `600`）
- `RATE_LIMIT_WINDOW`（默认 `1m`）

## 本地运行

```bash
go test ./...
go run ./cmd/server
```

## Docker 部署

### 使用 `docker run`

```bash
docker build -t lilypond-http:latest .

docker run -d \
  --name lilypond-http \
  --restart unless-stopped \
  -p 3000:3000 \
  -e DEVELOPMENT=false \
  -e LOG_LEVEL=info \
  -e CACHE_DIR=/app/cache \
  -e TEMP_DIR=/app/tmp \
  -e CACHE_CLEANUP_INTERVAL=10m \
  -v lilypond-cache:/app/cache \
  -v lilypond-tmp:/app/tmp \
  lilypond-http:latest
```

### 使用 `docker compose`（推荐）

```bash
docker compose up -d --build
```

更多参数与维护命令见：`docs/DOCKER.md`

## 设计说明

- SVG 默认关闭 point-and-click（防止泄露宿主机路径）
- 缓存键包含 LilyPond 版本与参数，避免配置变化导致脏缓存
- 缓存清理支持“写入触发 + 可配置定时任务”双机制
- `render/json` 始终返回 `pages[]`，调用方不需要处理单页/多页分支
