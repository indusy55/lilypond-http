package main

import (
	"errors"
	"log"

	"lilypond-http/internal/config"
	"lilypond-http/internal/logger"
	"lilypond-http/internal/render"
	"lilypond-http/internal/transport/http/dto"
	"lilypond-http/internal/transport/http/handler"
	"lilypond-http/internal/transport/http/router"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	logger, err := logger.New(cfg.LogLevel, cfg.Development)
	if err != nil {
		log.Fatalf("failed to initialize logger: %v", err)
	}
	defer func() {
		if err := logger.Sync(); err != nil {
			log.Printf("failed to sync logger: %v", err)
		}
	}()

	lilySvc := render.NewService(cfg, logger)
	renderHandler := handler.NewRenderHandler(lilySvc, logger)

	app := fiber.New(fiber.Config{
		BodyLimit:    cfg.BodyLimit,
		Concurrency:  cfg.ServerConcurrency,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
		// 生产环境通常放在反向代理后（Nginx/Traefik/Cloudflare），
		// 这里通过 TrustProxy 系列配置决定如何识别真实客户端 IP。
		TrustProxy:         cfg.TrustProxy,
		ProxyHeader:        cfg.ProxyHeader,
		EnableIPValidation: cfg.EnableIPValidation,
		TrustProxyConfig: fiber.TrustProxyConfig{
			Proxies:   cfg.TrustedProxies,
			Private:   cfg.TrustProxyPrivate,
			Loopback:  cfg.TrustProxyLoopback,
			LinkLocal: cfg.TrustProxyLinkLocal,
		},
	})

	app.Use(func(c fiber.Ctx) error {
		err := c.Next()
		if err != nil {
			// 统一错误出口（error envelope）是行业常见 API 设计：
			// 前端只需要处理一种错误结构，降低对接复杂度。
			code := fiber.StatusInternalServerError
			message := "Internal Server Error"
			var fe *fiber.Error
			if errors.As(err, &fe) {
				code = fe.Code
				message = fe.Message
			}

			fields := []zap.Field{
				zap.String("method", c.Method()),
				zap.String("path", c.Path()),
				zap.Int("status", code),
			}

			if code >= 500 {
				// 5xx 代表服务端问题：日志保留详细错误，但对客户端统一返回通用文案，避免泄露内部细节。
				logger.Error("server error", append(fields, zap.Error(err))...)
				message = "Internal Server Error"
			} else {
				logger.Info("client request error", append(fields, zap.String("error", err.Error()))...)
			}

			return c.Status(code).JSON(dto.NewErrorResponse(code, message))
		}
		return nil
	})

	// 路由注册顺序：
	// 1) 业务路由先注册
	// 2) 最后再挂 404 兜底
	// 这样不会被兜底路由提前吞掉合法路径。
	router.Register(app, cfg, renderHandler)

	app.All("*", func(c fiber.Ctx) error {
		return c.Status(fiber.StatusNotFound).JSON(dto.NewErrorResponse(fiber.StatusNotFound, "Not Found"))
	})

	logger.Info("server started", zap.String("port", cfg.ServerPort))
	if err := app.Listen(":" + cfg.ServerPort); err != nil {
		logger.Fatal("server exited unexpectedly", zap.Error(err))
	}
}
