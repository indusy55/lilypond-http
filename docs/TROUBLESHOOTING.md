# 故障排查手册

> 注：AI 生成（学习参考）。

## 1. 常见症状速查

| 现象 | 常见原因 | 先做什么 |
|---|---|---|
| 500: `Failed to render score...` | LilyPond 源码错误、命令失败 | 查服务日志中的 `stderr` |
| 503: `Render queue is busy...` | 渲染并发槽位满 + 排队超时 | 提高 `MAX_CONCURRENT_RENDERS` 或 `RENDER_QUEUE_TIMEOUT` |
| 413: `LilyPond source is too large` | 输入超过 `MAX_SOURCE_BYTES` | 调整上限或缩短源码 |
| 413: `Rendered output is too large` | 输出总量超 `MAX_OUTPUT_BYTES` | 调整上限或简化乐谱 |
| 429: `Too many requests...` | 限流触发 | 调整 `RATE_LIMIT_MAX/WINDOW` |
| `/docs` 打不开 | 文档静态资源读取失败 | 检查镜像内文件是否包含 `openapi.yaml` 与 `swagger.html` |

## 2. 排查步骤（建议顺序）

1. 看接口返回码（4xx/5xx）
2. 看日志关键字段：`path`、`status`、`duration`
3. 定位是否命中限制项（source/output/queue/rate）
4. 用最小输入复现
5. 调整单个参数验证，不要一次改多个

## 3. 常用定位命令

```bash
# 本地运行
go run ./cmd/server

# 单测回归
go test ./...

# Docker 日志
docker compose logs -f lilypond-http

# 查看 OpenAPI 是否可达
curl -sS http://localhost:3000/openapi.yaml | head
```

## 4. LilyPond 相关问题

### 4.1 `lilypond: not found`

- 原因：`LILYPOND_PATH` 配置错误或容器镜像未安装 LilyPond
- 处理：
  1. 容器内执行 `which lilypond`
  2. 确认 `LILYPOND_PATH` 与二进制位置一致

### 4.2 渲染超时

- 原因：输入复杂、系统资源紧张、超时设置过小
- 处理：
  1. 增加 `COMMAND_TIMEOUT`
  2. 降低并发或增大容器资源
  3. 用简单样例对比定位是“输入问题”还是“环境问题”

## 5. 并发与限流问题

### 5.1 高峰期大量 503

- 常见组合：`MAX_CONCURRENT_RENDERS` 太小 + `RENDER_QUEUE_TIMEOUT` 太短
- 建议：
  - 先小幅提高并发（例如 2 -> 4）
  - 再观察 CPU 与 RT，再决定是否继续上调

### 5.2 高峰期大量 429

- 常见原因：全局限流阈值与实际 QPS 不匹配
- 建议：
  - 基于真实峰值调整 `RATE_LIMIT_MAX`
  - 若有反向代理，确认真实 IP 透传配置正确

## 6. 缓存问题

### 6.1 缓存目录持续膨胀

- 检查：
  - `CACHE_TTL`
  - `CACHE_MAX_BYTES`
  - `CACHE_MAX_ITEMS`
  - `CACHE_CLEANUP_INTERVAL`（是否为 `0` 导致未启用定时清理）

### 6.2 怀疑缓存脏数据

- 处理：
  1. 清空缓存目录验证：`cache/`
  2. 确认 LilyPond 版本或参数是否变化
  3. 复测同输入是否稳定复现

## 7. 学习型复盘模板

遇到问题后，建议记录：

1. 现象（返回码/日志）
2. 根因（配置/代码/环境）
3. 修复动作
4. 如何预防（测试/告警/文档）
