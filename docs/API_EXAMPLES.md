# API 调用示例

> 注：AI 生成（学习参考）。
>
> 假设服务地址：`http://localhost:3000`

## 1. JSON 接口（推荐调试）

### 1.1 基本请求（SVG）

```bash
curl -sS http://localhost:3000/api/v1/render/json \
  -H 'Content-Type: application/json' \
  -d '{
    "source":"\\version \"2.24.0\" c'\'' d'\'' e'\'' f'\''",
    "format":"svg"
  }'
```

### 1.2 成功响应示例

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

### 1.3 错误响应示例（格式不支持）

```bash
curl -sS http://localhost:3000/api/v1/render/json \
  -H 'Content-Type: application/json' \
  -d '{"source":"c'\''","format":"jpg"}'
```

```json
{
  "success": false,
  "error": {
    "code": 400,
    "message": "Unsupported output format: jpg"
  }
}
```

## 2. 二进制接口（文件下载/预览）

### 2.1 单页输出（直接文件）

```bash
curl -sS http://localhost:3000/api/v1/render \
  -H 'Content-Type: application/json' \
  -d '{"source":"c'\'' d'\'' e'\'' f'\''","format":"svg"}' \
  -o output.svg
```

### 2.2 多页输出（zip）

```bash
curl -sS http://localhost:3000/api/v1/render \
  -H 'Content-Type: application/json' \
  -d '{"source":"<multi-page lilypond source>","format":"svg"}' \
  -o output.zip
```

## 3. OpenAPI 文档

```bash
curl -sS http://localhost:3000/openapi.yaml | head
```

浏览器访问：

- `http://localhost:3000/docs`

## 4. 常见错误触发示例

### 4.1 输入过大（413）

```bash
python - <<'PY'
import json, requests
payload = {"source": "c' " * 500000, "format": "svg"}
r = requests.post("http://localhost:3000/api/v1/render/json", json=payload, timeout=20)
print(r.status_code)
print(r.text[:200])
PY
```

### 4.2 限流（429）

```bash
for i in {1..20}; do
  curl -s -o /dev/null -w "%{http_code}\n" \
    http://localhost:3000/api/v1/render/json \
    -H 'Content-Type: application/json' \
    -d '{"source":"c'\''","format":"svg"}'
done
```

## 5. 调用方实践建议

1. 始终先判断 `success`
2. 失败统一读 `error.code` 与 `error.message`
3. JSON 模式按 `pages[]` 遍历，不做单页特判
4. 二进制模式根据 `Content-Type` 判断文件类型
