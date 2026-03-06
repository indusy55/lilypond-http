package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"lilypond-http/internal/logger"
	"lilypond-http/internal/render"
	"lilypond-http/internal/transport/http/dto"

	"github.com/gofiber/fiber/v3"
)

type mockRenderer struct {
	maxSource int
	result    *render.Result
	err       error
}

func (m *mockRenderer) IsFormatSupported(format string) bool {
	switch format {
	case "svg", "png", "pdf", "ps":
		return true
	default:
		return false
	}
}

func (m *mockRenderer) MaxSourceBytes() int {
	return m.maxSource
}

func (m *mockRenderer) Render(_ string, _ string) (*render.Result, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.result, nil
}

func TestRenderJSONSinglePageAlwaysReturnsPagesArray(t *testing.T) {
	// 这个测试保护“响应结构一致性”：
	// 即使只有 1 页，也必须是 pages 数组，避免前端分支判断。
	app := fiber.New()
	h := NewRenderHandler(&mockRenderer{
		maxSource: 1024,
		result: &render.Result{
			Format: "svg",
			Files: []render.OutputFile{{
				Name: "input.svg",
				Data: []byte("<svg></svg>"),
			}},
		},
	}, logger.Nop())
	app.Post("/api/v1/render/json", h.RenderJSON)

	req := httptest.NewRequest("POST", "/api/v1/render/json", strings.NewReader(`{"source":"c'","format":"svg"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var envelope struct {
		Success bool               `json:"success"`
		Data    dto.RenderResponse `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if !envelope.Success {
		t.Fatalf("expected success=true")
	}
	if envelope.Data.PageCount != 1 {
		t.Fatalf("expected page_count=1, got %d", envelope.Data.PageCount)
	}
	if len(envelope.Data.Pages) != 1 {
		t.Fatalf("expected pages len=1, got %d", len(envelope.Data.Pages))
	}
	if envelope.Data.Pages[0].Name != "input.svg" {
		t.Fatalf("unexpected page name: %s", envelope.Data.Pages[0].Name)
	}
}

func TestRenderFileMultiPageReturnsZip(t *testing.T) {
	// 这个测试保护“二进制接口的多页语义”：
	// 多页必须返回 zip，且页顺序不能乱。
	app := fiber.New()
	h := NewRenderHandler(&mockRenderer{
		maxSource: 1024,
		result: &render.Result{
			Format: "svg",
			Files: []render.OutputFile{
				{Name: "input-1.svg", Data: []byte("page1")},
				{Name: "input-2.svg", Data: []byte("page2")},
			},
		},
	}, logger.Nop())
	app.Post("/api/v1/render", h.RenderFile)

	req := httptest.NewRequest("POST", "/api/v1/render", strings.NewReader(`{"source":"c'","format":"svg"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("unexpected status: %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Type"), "application/zip") {
		t.Fatalf("unexpected content-type: %s", resp.Header.Get("Content-Type"))
	}

	archive, _ := io.ReadAll(resp.Body)
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("expected 2 files in zip, got %d", len(zr.File))
	}
	if zr.File[0].Name != "input-1.svg" || zr.File[1].Name != "input-2.svg" {
		t.Fatalf("unexpected zip order: %s, %s", zr.File[0].Name, zr.File[1].Name)
	}
}
