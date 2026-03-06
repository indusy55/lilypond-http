package dto

// APIError 对应统一错误结构里的 error 字段。
// 前端可以稳定读取 error.code / error.message 来展示提示。
type APIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// APIResponse 是整个服务统一的“响应信封”（envelope）：
// - success=true 时看 data
// - success=false 时看 error
// 这样前端只处理一种顶层结构，不用按接口分别写解析逻辑。
type APIResponse struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Error   *APIError `json:"error,omitempty"`
}

// NewSuccessResponse 构造成功响应。
func NewSuccessResponse(data any) APIResponse {
	return APIResponse{
		Success: true,
		Data:    data,
	}
}

// NewErrorResponse 构造失败响应。
func NewErrorResponse(code int, message string) APIResponse {
	return APIResponse{
		Success: false,
		Error: &APIError{
			Code:    code,
			Message: message,
		},
	}
}
