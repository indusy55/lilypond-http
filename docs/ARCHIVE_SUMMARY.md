# 项目归档总览

> 注：AI 生成（学习参考）。

## 1. 项目目标

将 LilyPond 渲染能力封装为 HTTP 服务，提供：

- 二进制输出接口：`POST /api/v1/render`
- JSON(Base64) 输出接口：`POST /api/v1/render/json`
- OpenAPI 文档：`/openapi.yaml` 与 `/docs`

## 2. 最终架构

```text
cmd/server
  -> transport/http/router
      -> transport/http/handler
          -> render/service
              -> executil/runner
```

- `handler`：参数校验、错误映射、响应组装
- `render`：并发控制、缓存、LilyPond 调用、输出收集
- `executil`：子进程超时与强制回收

## 3. 关键设计决策

1. 统一响应信封：`success/data/error`
2. JSON 接口始终返回 `pages[]`（单页也数组）
3. 文件接口：单页返回文件，多页返回 zip
4. 并发治理：限流 + `singleflight` + semaphore + 队列超时
5. 缓存策略：版本感知缓存键 + 原子写 + 淘汰机制 + 可配置定时清理
6. 运行时文案英文、学习注释中文

详细见：`docs/adr/README.md`

## 4. 已完成内容

- 项目分层重构（router/handler/service/dto）
- OpenAPI 可访问文档
- 关键路径测试（handler、router）
- Dockerfile 与 Compose 部署方案
- 学习记录与 ADR 决策文档

## 5. 当前边界

- 无鉴权（按当前场景非目标）
- 单机文件缓存（非分布式缓存）
- 未引入外部任务队列

详细见：`docs/LIMITATIONS.md`

## 6. 复用价值

- 可作为“工具型 Go HTTP 服务”参考模板
- 可作为“接口一致性 + 并发治理 + 子进程治理”教学样例

## 7. 快速入口

- 学习主文档：`docs/LEARNING.md`
- Docker 部署：`docs/DOCKER.md`
- 故障排查：`docs/TROUBLESHOOTING.md`
- API 示例：`docs/API_EXAMPLES.md`
