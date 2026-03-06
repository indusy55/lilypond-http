package router

import (
	"lilypond-http/internal/config"
	"lilypond-http/internal/transport/http/dto"
	"lilypond-http/internal/transport/http/handler"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

func Register(app *fiber.App, cfg *config.Config, renderHandler *handler.RenderHandler) {
	registerDocs(app)

	api := app.Group("/api/v1")
	// 网关/服务内限流是行业常见保护手段：
	// 防止突发流量把渲染进程压垮，也能降低恶意请求成本。
	api.Use(limiter.New(limiter.Config{
		Max:        cfg.RateLimitMax,
		Expiration: cfg.RateLimitWindow,
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(
				dto.NewErrorResponse(fiber.StatusTooManyRequests, "Too many requests, please retry later"),
			)
		},
	}))
	api.Post("/render", renderHandler.RenderFile)      // 直接返回二进制文件（单页文件或多页 zip）
	api.Post("/render/json", renderHandler.RenderJSON) // 返回统一 JSON（pages 数组 + Base64）
}
