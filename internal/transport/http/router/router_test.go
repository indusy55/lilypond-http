package router

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lilypond-http/internal/config"
	"lilypond-http/internal/logger"
	"lilypond-http/internal/render"
	"lilypond-http/internal/transport/http/handler"

	"github.com/gofiber/fiber/v3"
)

type stubRenderer struct{}

func (stubRenderer) IsFormatSupported(format string) bool { return format == "svg" }
func (stubRenderer) MaxSourceBytes() int                  { return 1024 }
func (stubRenderer) Render(_ string, _ string) (*render.Result, error) {
	return &render.Result{Format: "svg", Files: []render.OutputFile{{Name: "input.svg", Data: []byte("<svg/>")}}}, nil
}

func TestDocsEndpointsAccessible(t *testing.T) {
	// 这个测试保证“文档可访问性”：
	// 部署后至少能拿到 openapi.yaml 和 docs 页面，方便前后端联调。
	app := fiber.New()
	cfg := &config.Config{RateLimitMax: 100, RateLimitWindow: time.Minute}
	h := handler.NewRenderHandler(stubRenderer{}, logger.Nop())
	Register(app, cfg, h)

	reqSpec := httptest.NewRequest("GET", "/openapi.yaml", nil)
	respSpec, err := app.Test(reqSpec)
	if err != nil {
		t.Fatalf("spec request failed: %v", err)
	}
	defer respSpec.Body.Close()
	if respSpec.StatusCode != fiber.StatusOK {
		t.Fatalf("unexpected spec status: %d", respSpec.StatusCode)
	}
	specBody, _ := io.ReadAll(respSpec.Body)
	if !strings.Contains(string(specBody), "openapi: 3.0.3") {
		t.Fatalf("openapi content missing version")
	}

	reqDocs := httptest.NewRequest("GET", "/docs", nil)
	respDocs, err := app.Test(reqDocs)
	if err != nil {
		t.Fatalf("docs request failed: %v", err)
	}
	defer respDocs.Body.Close()
	if respDocs.StatusCode != fiber.StatusOK {
		t.Fatalf("unexpected docs status: %d", respDocs.StatusCode)
	}
	docsBody, _ := io.ReadAll(respDocs.Body)
	if !strings.Contains(string(docsBody), "/openapi.yaml") {
		t.Fatalf("docs page does not reference openapi path")
	}
}
