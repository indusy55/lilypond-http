package render

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"lilypond-http/internal/config"
	"lilypond-http/internal/logger"
	"lilypond-http/pkg/executil"

	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

var supportedFormats = map[string]string{
	"svg": "--svg",
	"png": "--png",
	"pdf": "", // lilypond 默认生成 PDF
	"ps":  "--ps",
}

type Service struct {
	cfg          *config.Config
	log          logger.Logger
	sfGroup      singleflight.Group
	cacheDir     string
	cacheSalt    string
	sem          chan struct{}
	cachePruneCh chan struct{}
}

type OutputFile struct {
	Name string
	Data []byte
}

type Result struct {
	Format string
	Files  []OutputFile
}

func (r *Result) TotalSize() int {
	total := 0
	for _, file := range r.Files {
		total += len(file.Data)
	}
	return total
}

var (
	ErrSourceTooLarge     = errors.New("source too large")
	ErrOutputTooLarge     = errors.New("output too large")
	ErrRenderQueueTimeout = errors.New("render queue timeout")
)

func NewService(cfg *config.Config, log logger.Logger) *Service {
	// 确保缓存目录存在且权限最小化
	if err := ensurePrivateDir(cfg.CacheDir); err != nil {
		log.Fatal("failed to create cache directory", zap.Error(err), zap.String("dir", cfg.CacheDir))
	}
	// 确保临时目录存在且权限最小化
	if err := ensurePrivateDir(cfg.TempDir); err != nil {
		log.Fatal("failed to create temp directory", zap.Error(err), zap.String("dir", cfg.TempDir))
	}
	semSize := cfg.MaxConcurrentRenders
	if semSize <= 0 {
		semSize = 1
	}
	lilyVersion := detectLilyPondVersion(cfg)
	cacheSalt := buildCacheSalt(cfg, lilyVersion)

	baseLog := log.With(zap.String("component", "RenderService"))
	baseLog.Info("render service initialized",
		zap.String("lilypond_version", lilyVersion),
		zap.Int("max_concurrent_renders", semSize),
	)

	service := &Service{
		cfg:          cfg,
		log:          baseLog,
		cacheDir:     cfg.CacheDir,
		cacheSalt:    cacheSalt,
		sem:          make(chan struct{}, semSize),
		cachePruneCh: make(chan struct{}, 1),
	}
	service.startCachePruneScheduler()
	return service
}

func (s *Service) startCachePruneScheduler() {
	interval := s.cfg.CacheCleanupInterval
	if interval == 0 {
		s.log.Info("periodic cache cleanup disabled")
		return
	}
	s.log.Info("periodic cache cleanup enabled", zap.Duration("interval", interval))
	s.scheduleCachePrune()
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for range ticker.C {
			s.scheduleCachePrune()
		}
	}()
}

func (s *Service) IsFormatSupported(format string) bool {
	_, ok := supportedFormats[format]
	return ok
}

func (s *Service) MaxSourceBytes() int {
	return s.cfg.MaxSourceBytes
}

func (s *Service) MaxOutputBytes() int {
	return s.cfg.MaxOutputBytes
}

func (s *Service) Render(source, format string) (*Result, error) {
	if s.cfg.MaxSourceBytes > 0 && len(source) > s.cfg.MaxSourceBytes {
		return nil, fmt.Errorf("source too large: %w", ErrSourceTooLarge)
	}

	hash := s.hashRenderRequest(source, format)
	log := s.log.With(zap.String("hash", hash), zap.String("format", format))

	// singleflight 是行业常用的“请求合并”方案：
	// 同一份 source+format 并发进来时，只执行一次真实渲染，其他请求复用结果。
	v, err, shared := s.sfGroup.Do(hash, func() (interface{}, error) {
		// 双重检查缓存：先查一次，再进 singleflight 后再查一次。
		// 这是常见并发优化，避免缓存刚被别的请求写入时仍然重复渲染。
		if result, err := s.readCache(hash); err == nil {
			log.Info("cache hit")
			return result, nil
		}
		log.Info("cache miss, starting render")

		// 通过带缓冲 channel 做并发闸门（semaphore），限制同时渲染数。
		// 这是比“无限并发”更稳的生产实践，能保护 CPU / 内存和下游进程。
		if err := s.acquireRenderSlot(); err != nil {
			return nil, err
		}
		defer s.releaseRenderSlot()

		start := time.Now()
		result, err := s.renderInternal(source, format)
		duration := time.Since(start)

		if err != nil {
			log.Error("render failed", zap.Error(err), zap.Duration("duration", duration))
			return nil, err
		}

		log.Info("render succeeded",
			zap.Int("files", len(result.Files)),
			zap.Int("size", result.TotalSize()),
			zap.Duration("duration", duration),
		)

		// 这里采用“写缓存失败不影响主流程”的策略：
		// 用户优先拿到渲染结果，缓存只是性能优化层。
		if err := s.writeCache(hash, result); err != nil {
			log.Warn("failed to write cache", zap.Error(err))
		} else {
			log.Debug("cache write succeeded")
			s.scheduleCachePrune()
		}
		return result, nil
	})

	if err != nil {
		return nil, err
	}
	if shared {
		log.Debug("request shared render result")
	}
	return v.(*Result), nil
}

// renderInternal 实际执行 lilypond
func (s *Service) renderInternal(source, format string) (*Result, error) {
	tmpDir, err := os.MkdirTemp(s.cfg.TempDir, "lilypond-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(tmpDir); err != nil {
			s.log.Warn("failed to clean temp directory", zap.String("tmpDir", tmpDir), zap.Error(err))
		}
	}()

	inputPath := filepath.Join(tmpDir, "input.ly")
	if err := os.WriteFile(inputPath, []byte(source), 0600); err != nil {
		return nil, fmt.Errorf("failed to write source file: %w", err)
	}

	args := make([]string, 0, 8)
	if s.cfg.LilyPondJail != "" {
		args = append(args, "--jail="+s.cfg.LilyPondJail)
	}
	if !hasPointAndClickFlag(s.cfg.LilyPondArgs) {
		args = append(args, "-dno-point-and-click")
	}
	if s.cfg.LilyPondArgs != "" {
		args = append(args, strings.Fields(s.cfg.LilyPondArgs)...)
	}
	if flag, ok := supportedFormats[format]; ok && flag != "" {
		args = append(args, flag)
	}
	args = append(args, "-o", tmpDir, inputPath)
	// 如果 format 是 pdf，不添加额外参数（lilypond 默认输出 pdf）

	s.log.Debug("executing command", zap.String("cmd", s.cfg.LilyPondPath), zap.Strings("args", args))

	result := executil.RunCommand(s.cfg.CommandTimeout, s.cfg.LilyPondPath, args...)
	if result.Err != nil {
		return nil, fmt.Errorf("lilypond execution failed: %w, stderr: %s", result.Err, result.Stderr)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("lilypond exited with non-zero code: %d, stderr: %s", result.ExitCode, result.Stderr)
	}

	outputFiles, err := s.collectOutputFiles(tmpDir, format)
	if err != nil {
		return nil, err
	}

	rendered := &Result{
		Format: format,
		Files:  make([]OutputFile, 0, len(outputFiles)),
	}
	total := 0
	for _, outputFile := range outputFiles {
		if s.cfg.MaxOutputBytes > 0 {
			// 先按单文件限制，避免读取超大文件到内存里。
			if info, statErr := os.Stat(outputFile); statErr == nil && info.Size() > int64(s.cfg.MaxOutputBytes) {
				return nil, fmt.Errorf("output too large: %w", ErrOutputTooLarge)
			}
		}
		data, readErr := os.ReadFile(outputFile)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read output file: %w", readErr)
		}
		total += len(data)
		if s.cfg.MaxOutputBytes > 0 && total > s.cfg.MaxOutputBytes {
			// 再按总大小限制，覆盖多页输出“每页都不大但总量很大”的场景。
			return nil, fmt.Errorf("output too large: %w", ErrOutputTooLarge)
		}
		rendered.Files = append(rendered.Files, OutputFile{
			Name: filepath.Base(outputFile),
			Data: data,
		})
	}
	return rendered, nil
}

func (s *Service) collectOutputFiles(tmpDir, format string) ([]string, error) {
	candidates := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)

	// 单页文件通常是 input.<format>，例如 input.svg。
	primary := filepath.Join(tmpDir, "input."+format)
	if _, err := os.Stat(primary); err == nil {
		candidates = append(candidates, primary)
		seen[primary] = struct{}{}
	}

	// 多页文件通常是 input-1.<format> / input-2.<format> ...
	pattern := filepath.Join(tmpDir, "input-*."+format)
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to locate output files: %w", err)
	}
	for _, path := range matches {
		if _, ok := seen[path]; ok {
			continue
		}
		candidates = append(candidates, path)
		seen[path] = struct{}{}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("output file not found for format: %s", format)
	}

	// 按页码排序后返回，保证响应顺序稳定，前端可直接按数组顺序渲染。
	sort.Slice(candidates, func(i, j int) bool {
		leftPage := pageIndex(candidates[i], format)
		rightPage := pageIndex(candidates[j], format)
		if leftPage == rightPage {
			return candidates[i] < candidates[j]
		}
		return leftPage < rightPage
	})
	return candidates, nil
}

func (s *Service) acquireRenderSlot() error {
	if s.sem == nil {
		return nil
	}
	timeout := s.cfg.RenderQueueTimeout
	if timeout <= 0 {
		s.sem <- struct{}{}
		return nil
	}
	select {
	case s.sem <- struct{}{}:
		return nil
	case <-time.After(timeout):
		// 队列等待超时比无限等待更可控，调用方可以据此做重试/降级。
		return fmt.Errorf("render queue timeout: %w", ErrRenderQueueTimeout)
	}
}

func (s *Service) releaseRenderSlot() {
	if s.sem == nil {
		return
	}
	select {
	case <-s.sem:
	default:
	}
}

// 以下辅助方法保持不变，但可添加日志
func (s *Service) hashRenderRequest(source, format string) string {
	h := sha256.Sum256([]byte(s.cacheSalt + "\x00" + format + "\x00" + source))
	return hex.EncodeToString(h[:])
}

func (s *Service) cachePath(hash string) string {
	return filepath.Join(s.cacheDir, hash+".dat")
}

func (s *Service) readCache(hash string) (*Result, error) {
	path := s.cachePath(hash)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var payload renderCachePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}

	files := make([]OutputFile, 0, len(payload.Files))
	for _, file := range payload.Files {
		files = append(files, OutputFile{
			Name: file.Name,
			Data: file.Data,
		})
	}
	now := time.Now()
	// 命中缓存时刷新 atime/mtime，供后续 LRU 清理策略参考。
	_ = os.Chtimes(path, now, now)
	return &Result{
		Format: payload.Format,
		Files:  files,
	}, nil
}

func (s *Service) writeCache(hash string, result *Result) error {
	payload := renderCachePayload{
		Format: result.Format,
		Files:  make([]renderCacheFile, 0, len(result.Files)),
	}
	for _, file := range result.Files {
		payload.Files = append(payload.Files, renderCacheFile{
			Name: file.Name,
			Data: file.Data,
		})
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	finalPath := s.cachePath(hash)
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}
	// 先写临时文件再 rename 是常见的原子写方案，
	// 能避免进程中断时留下半截缓存文件。
	return os.Rename(tmpPath, finalPath)
}

func (s *Service) scheduleCachePrune() {
	select {
	case s.cachePruneCh <- struct{}{}:
		// 用一个容量为 1 的 channel 做“去抖”，避免高并发下重复触发大量清理协程。
		go func() {
			defer func() { <-s.cachePruneCh }()
			s.pruneCache()
		}()
	default:
	}
}

func (s *Service) pruneCache() {
	entries, err := os.ReadDir(s.cacheDir)
	if err != nil {
		s.log.Warn("failed to read cache directory", zap.Error(err))
		return
	}

	now := time.Now()
	type item struct {
		path    string
		size    int64
		modTime time.Time
	}
	items := make([]item, 0, len(entries))
	var totalSize int64

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		path := filepath.Join(s.cacheDir, entry.Name())
		if s.cfg.CacheTTL > 0 && now.Sub(info.ModTime()) > s.cfg.CacheTTL {
			_ = os.Remove(path)
			continue
		}
		items = append(items, item{path: path, size: info.Size(), modTime: info.ModTime()})
		totalSize += info.Size()
	}

	maxItems := s.cfg.CacheMaxItems
	maxBytes := s.cfg.CacheMaxBytes
	currentItems := len(items)
	currentSize := totalSize
	if (maxItems <= 0 || currentItems <= maxItems) && (maxBytes <= 0 || currentSize <= maxBytes) {
		return
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].modTime.Before(items[j].modTime)
	})

	for _, it := range items {
		if (maxItems > 0 && currentItems <= maxItems) && (maxBytes <= 0 || currentSize <= maxBytes) {
			break
		}
		if err := os.Remove(it.path); err == nil {
			currentSize -= it.size
			currentItems--
		}
	}
}

type renderCachePayload struct {
	Format string            `json:"format"`
	Files  []renderCacheFile `json:"files"`
}

type renderCacheFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

func ensurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.Chmod(dir, 0700)
}

func detectLilyPondVersion(cfg *config.Config) string {
	result := executil.RunCommand(cfg.CommandTimeout, cfg.LilyPondPath, "--version")
	if result.Err != nil || result.ExitCode != 0 {
		return "unknown"
	}
	line := strings.TrimSpace(strings.SplitN(result.Stdout, "\n", 2)[0])
	if line == "" {
		return "unknown"
	}
	return line
}

func buildCacheSalt(cfg *config.Config, lilyVersion string) string {
	parts := []string{
		"cache-v3",
		"path=" + cfg.LilyPondPath,
		"version=" + lilyVersion,
		"args=" + cfg.LilyPondArgs,
		"jail=" + cfg.LilyPondJail,
	}
	return strings.Join(parts, "|")
}

func hasPointAndClickFlag(rawArgs string) bool {
	for _, arg := range strings.Fields(rawArgs) {
		if arg == "-dpoint-and-click" || arg == "-dno-point-and-click" {
			return true
		}
	}
	return false
}

func pageIndex(path, format string) int {
	base := filepath.Base(path)
	if base == "input."+format {
		return 0
	}
	stem := strings.TrimSuffix(base, "."+format)
	stem = strings.TrimPrefix(stem, "input-")
	if stem == "" {
		return 1
	}
	idx := len(stem) - 1
	for idx >= 0 && stem[idx] >= '0' && stem[idx] <= '9' {
		idx--
	}
	if idx < len(stem)-1 {
		if n, err := strconv.Atoi(stem[idx+1:]); err == nil {
			return n
		}
	}
	return 1 << 30
}
