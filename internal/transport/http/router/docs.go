package router

import (
	"embed"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

//go:embed openapi.yaml swagger.html
var docsFS embed.FS

func registerDocs(app *fiber.App) {
	// 直接把 OpenAPI 文件作为静态内容返回，便于本地和容器环境统一访问。
	app.Get("/openapi.yaml", func(c fiber.Ctx) error {
		spec, err := docsFS.ReadFile("openapi.yaml")
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "Failed to load OpenAPI document")
		}
		c.Set(fiber.HeaderContentType, "application/yaml; charset=utf-8")
		return c.Status(http.StatusOK).Send(spec)
	})

	// /docs 是 Swagger UI 页面，页面内再去请求 /openapi.yaml。
	app.Get("/docs", func(c fiber.Ctx) error {
		html, err := docsFS.ReadFile("swagger.html")
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, "Failed to load documentation page")
		}
		c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
		return c.Status(http.StatusOK).Send(html)
	})
}
