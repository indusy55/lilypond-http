# ADR 决策记录

> ADR = Architecture Decision Record（架构决策记录）。
>
> 用途：把“为什么这么做、为什么不那么做、代价是什么”沉淀下来，避免后续只看代码看不出决策背景。

## 索引

1. `ADR-0001` 统一 API 响应信封与多页语义  
   文件：`docs/adr/ADR-0001-api-response-consistency.md`
2. `ADR-0002` 渲染并发治理（限流 + singleflight + 队列超时）  
   文件：`docs/adr/ADR-0002-render-concurrency-and-backpressure.md`
3. `ADR-0003` 文件缓存策略（版本感知键 + 原子写 + 淘汰）  
   文件：`docs/adr/ADR-0003-filesystem-cache-strategy.md`
4. `ADR-0004` 外部进程执行与超时回收策略  
   文件：`docs/adr/ADR-0004-process-execution-timeout-and-kill.md`
5. `ADR-0005` Docker 部署基线（多阶段构建 + 非 root 运行）  
   文件：`docs/adr/ADR-0005-docker-deployment-baseline.md`
6. `ADR-0006` 运行时文案统一英文（API / Log / Error）  
   文件：`docs/adr/ADR-0006-runtime-messages-in-english.md`
7. `ADR-0007` 注释语言与协作规范（注释中文、运行时英文）  
   文件：`docs/adr/ADR-0007-comment-language-and-collaboration-convention.md`

## 新增 ADR 建议模板

```md
# ADR-XXXX 标题

- 状态：Accepted | Proposed | Deprecated | Superseded
- 日期：YYYY-MM-DD
- 决策者：团队/项目

## 背景

## 决策

## 备选方案

## 影响与取舍

## 后续动作
```
