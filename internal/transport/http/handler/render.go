package handler

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"lilypond-http/internal/logger"
	"lilypond-http/internal/render"
	"lilypond-http/internal/transport/http/dto"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

type Renderer interface {
	IsFormatSupported(format string) bool
	MaxSourceBytes() int
	Render(source, format string) (*render.Result, error)
}

type RenderHandler struct {
	renderer Renderer
	log      logger.Logger
}

func NewRenderHandler(renderer Renderer, log logger.Logger) *RenderHandler {
	return &RenderHandler{
		renderer: renderer,
		log:      log.With(zap.String("handler", "Render")),
	}
}

func (h *RenderHandler) parseRequest(c fiber.Ctx) (*dto.RenderRequest, error) {
	var req dto.RenderRequest
	if err := c.Bind().Body(&req); err != nil {
		h.log.Debug("failed to parse request", zap.Error(err))
		return nil, fiber.NewError(fiber.StatusBadRequest, "Invalid request payload")
	}
	// 统一在入口层做参数校验（而不是散落在业务层），
	// 是常见的分层实践：Handler 负责协议校验，Service 负责业务规则。
	if req.Source == "" {
		return nil, fiber.NewError(fiber.StatusBadRequest, "LilyPond source cannot be empty")
	}
	if req.Format == "" {
		req.Format = "svg"
	}
	req.Format = strings.ToLower(req.Format)
	if !h.renderer.IsFormatSupported(req.Format) {
		h.log.Debug("unsupported format", zap.String("format", req.Format))
		return nil, fiber.NewError(fiber.StatusBadRequest, "Unsupported output format: "+req.Format)
	}
	if max := h.renderer.MaxSourceBytes(); max > 0 && len(req.Source) > max {
		return nil, fiber.NewError(fiber.StatusRequestEntityTooLarge, "LilyPond source is too large")
	}
	return &req, nil
}

func (h *RenderHandler) RenderFile(c fiber.Ctx) error {
	start := time.Now()
	req, err := h.parseRequest(c)
	if err != nil {
		return err
	}

	log := h.log.With(
		zap.String("format", req.Format),
		zap.Int("source_length", len(req.Source)),
	)

	data, err := h.renderer.Render(req.Source, req.Format)
	if err != nil {
		if errors.Is(err, render.ErrSourceTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "LilyPond source is too large")
		}
		if errors.Is(err, render.ErrOutputTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "Rendered output is too large")
		}
		if errors.Is(err, render.ErrRenderQueueTimeout) {
			return fiber.NewError(fiber.StatusServiceUnavailable, "Render queue is busy, please retry later")
		}
		log.Error("render failed",
			zap.Error(err),
			zap.Duration("duration", time.Since(start)),
		)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to render score, please verify LilyPond source")
	}

	log.Info("request completed",
		zap.Int("size", data.TotalSize()),
		zap.Int("pages", len(data.Files)),
		zap.Duration("duration", time.Since(start)),
		zap.String("response_type", "file"),
	)

	if len(data.Files) == 1 {
		// 单页直接回传目标类型文件，前端可直接展示/下载。
		contentType := map[string]string{
			"svg": "image/svg+xml",
			"png": "image/png",
			"pdf": "application/pdf",
			"ps":  "application/postscript",
		}[req.Format]
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		c.Set("Content-Type", contentType)
		c.Set("Content-Disposition", "inline; filename=\"output."+req.Format+"\"")
		return c.Send(data.Files[0].Data)
	}

	// 多页统一打包 zip，避免同一接口出现“有时数组有时二进制列表”的协议分裂。
	archive, err := buildZipArchive(data.Files)
	if err != nil {
		log.Error("failed to pack multipage output", zap.Error(err))
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to package rendered output")
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"output.%s.zip\"", req.Format))
	return c.Send(archive)
}

func (h *RenderHandler) RenderJSON(c fiber.Ctx) error {
	start := time.Now()
	req, err := h.parseRequest(c)
	if err != nil {
		return err
	}

	log := h.log.With(
		zap.String("format", req.Format),
		zap.Int("source_length", len(req.Source)),
	)

	data, err := h.renderer.Render(req.Source, req.Format)
	if err != nil {
		if errors.Is(err, render.ErrSourceTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "LilyPond source is too large")
		}
		if errors.Is(err, render.ErrOutputTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "Rendered output is too large")
		}
		if errors.Is(err, render.ErrRenderQueueTimeout) {
			return fiber.NewError(fiber.StatusServiceUnavailable, "Render queue is busy, please retry later")
		}
		log.Error("render failed",
			zap.Error(err),
			zap.Duration("duration", time.Since(start)),
		)
		return fiber.NewError(fiber.StatusInternalServerError, "Failed to render score, please verify LilyPond source")
	}

	// JSON 接口始终返回 pages 数组（即使只有 1 页），
	// 这是 API 一致性常见做法，前端不需要分支判断单页/多页结构。
	resp := dto.RenderResponse{
		Format:    req.Format,
		PageCount: len(data.Files),
		Pages:     make([]dto.RenderPage, 0, len(data.Files)),
	}
	for _, file := range data.Files {
		resp.Pages = append(resp.Pages, dto.RenderPage{
			Name: file.Name,
			Data: base64.StdEncoding.EncodeToString(file.Data),
			Size: int64(len(file.Data)),
		})
	}
	log.Info("request completed",
		zap.Int("size", data.TotalSize()),
		zap.Int("pages", len(data.Files)),
		zap.Duration("duration", time.Since(start)),
		zap.String("response_type", "json"),
	)

	return c.JSON(dto.NewSuccessResponse(resp))
}

func buildZipArchive(files []render.OutputFile) ([]byte, error) {
	var buf bytes.Buffer
	zipWriter := zip.NewWriter(&buf)
	for _, file := range files {
		writer, err := zipWriter.Create(file.Name)
		if err != nil {
			_ = zipWriter.Close()
			return nil, err
		}
		if _, err := writer.Write(file.Data); err != nil {
			_ = zipWriter.Close()
			return nil, err
		}
	}
	if err := zipWriter.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
