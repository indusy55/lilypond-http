package dto

// RenderRequest 是前端发给后端的请求体：
// - source: LilyPond 源码文本
// - format: 目标输出格式（svg/png/pdf/ps）
type RenderRequest struct {
	Source string `json:"source" form:"source" xml:"source"`
	Format string `json:"format" form:"format" xml:"format"`
}

// RenderResponse 是渲染成功后的业务数据。
// 注意 pages 永远是数组：即使只有 1 页，也不会变成对象。
// 这是为了让前端渲染逻辑保持一致（永远按数组处理）。
type RenderResponse struct {
	Format    string       `json:"format"`
	PageCount int          `json:"page_count"`
	Pages     []RenderPage `json:"pages"`
}

type RenderPage struct {
	Name string `json:"name"`
	Data string `json:"data"` // Base64 编码，前端可解码后预览或下载
	Size int64  `json:"size"`
}
