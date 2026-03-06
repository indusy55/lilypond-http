# Docker 部署

## 方案 A：直接 `docker run`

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

可选：`CACHE_CLEANUP_INTERVAL=0` 可关闭定时清理（仍保留写入后触发清理）。

## 方案 B：`docker compose`（推荐）

项目已提供 `docker-compose.yml`：

```bash
docker compose up -d --build
```

停止与清理：

```bash
docker compose down
```

## 部署后验证

```bash
curl -sS http://localhost:3000/docs | head
curl -sS http://localhost:3000/openapi.yaml | head
```

## 常用维护命令

```bash
docker compose logs -f lilypond-http
docker compose restart lilypond-http
docker compose ps
```
