package config

import (
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	LilyPondPath         string        `mapstructure:"LILYPOND_PATH"`
	LilyPondJail         string        `mapstructure:"LILYPOND_JAIL"`
	LilyPondArgs         string        `mapstructure:"LILYPOND_ARGS"`
	CommandTimeout       time.Duration `mapstructure:"COMMAND_TIMEOUT"`
	TempDir              string        `mapstructure:"TEMP_DIR"`
	CacheDir             string        `mapstructure:"CACHE_DIR"`
	CacheTTL             time.Duration `mapstructure:"CACHE_TTL"`
	CacheMaxBytes        int64         `mapstructure:"CACHE_MAX_BYTES"`
	CacheMaxItems        int           `mapstructure:"CACHE_MAX_ITEMS"`
	CacheCleanupInterval time.Duration `mapstructure:"CACHE_CLEANUP_INTERVAL"`
	ServerPort           string        `mapstructure:"SERVER_PORT"`
	ServerConcurrency    int           `mapstructure:"SERVER_CONCURRENCY"`
	BodyLimit            int           `mapstructure:"BODY_LIMIT"`
	ReadTimeout          time.Duration `mapstructure:"READ_TIMEOUT"`
	WriteTimeout         time.Duration `mapstructure:"WRITE_TIMEOUT"`
	IdleTimeout          time.Duration `mapstructure:"IDLE_TIMEOUT"`
	TrustProxy           bool          `mapstructure:"TRUST_PROXY"`
	ProxyHeader          string        `mapstructure:"PROXY_HEADER"`
	EnableIPValidation   bool          `mapstructure:"ENABLE_IP_VALIDATION"`
	TrustedProxiesRaw    string        `mapstructure:"TRUSTED_PROXIES"`
	TrustedProxies       []string      `mapstructure:"-"`
	TrustProxyPrivate    bool          `mapstructure:"TRUST_PROXY_PRIVATE"`
	TrustProxyLoopback   bool          `mapstructure:"TRUST_PROXY_LOOPBACK"`
	TrustProxyLinkLocal  bool          `mapstructure:"TRUST_PROXY_LINK_LOCAL"`
	RateLimitMax         int           `mapstructure:"RATE_LIMIT_MAX"`
	RateLimitWindow      time.Duration `mapstructure:"RATE_LIMIT_WINDOW"`
	LogLevel             string        `mapstructure:"LOG_LEVEL"`   // debug, info, warn, error
	Development          bool          `mapstructure:"DEVELOPMENT"` // 开发模式输出彩色日志
	MaxSourceBytes       int           `mapstructure:"MAX_SOURCE_BYTES"`
	MaxOutputBytes       int           `mapstructure:"MAX_OUTPUT_BYTES"`
	MaxConcurrentRenders int           `mapstructure:"MAX_CONCURRENT_RENDERS"`
	RenderQueueTimeout   time.Duration `mapstructure:"RENDER_QUEUE_TIMEOUT"`
}

// Load 负责集中管理默认值 + 环境变量覆盖。
// 这是 Go 服务里常见的“12-factor 配置”做法：部署时只改环境变量，不改代码。
func Load() (*Config, error) {
	viper.SetDefault("LILYPOND_PATH", "lilypond")
	viper.SetDefault("LILYPOND_JAIL", "")
	viper.SetDefault("LILYPOND_ARGS", "")
	viper.SetDefault("COMMAND_TIMEOUT", "30s")
	viper.SetDefault("TEMP_DIR", "./tmp")
	viper.SetDefault("CACHE_DIR", "./cache")
	viper.SetDefault("CACHE_TTL", "24h")
	viper.SetDefault("CACHE_MAX_BYTES", 256*1024*1024)
	viper.SetDefault("CACHE_MAX_ITEMS", 500)
	viper.SetDefault("CACHE_CLEANUP_INTERVAL", "10m")
	viper.SetDefault("SERVER_PORT", "3000")
	viper.SetDefault("SERVER_CONCURRENCY", 2048)
	viper.SetDefault("BODY_LIMIT", 2*1024*1024)
	viper.SetDefault("READ_TIMEOUT", "10s")
	viper.SetDefault("WRITE_TIMEOUT", "60s")
	viper.SetDefault("IDLE_TIMEOUT", "60s")
	viper.SetDefault("TRUST_PROXY", true)
	viper.SetDefault("PROXY_HEADER", "X-Forwarded-For")
	viper.SetDefault("ENABLE_IP_VALIDATION", true)
	viper.SetDefault("TRUSTED_PROXIES", "")
	viper.SetDefault("TRUST_PROXY_PRIVATE", true)
	viper.SetDefault("TRUST_PROXY_LOOPBACK", true)
	viper.SetDefault("TRUST_PROXY_LINK_LOCAL", false)
	viper.SetDefault("RATE_LIMIT_MAX", 600)
	viper.SetDefault("RATE_LIMIT_WINDOW", "1m")
	viper.SetDefault("LOG_LEVEL", "info")
	viper.SetDefault("DEVELOPMENT", true)
	viper.SetDefault("MAX_SOURCE_BYTES", 256*1024)
	viper.SetDefault("MAX_OUTPUT_BYTES", 10*1024*1024)
	viper.SetDefault("MAX_CONCURRENT_RENDERS", 2)
	viper.SetDefault("RENDER_QUEUE_TIMEOUT", "5s")

	viper.AutomaticEnv()

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	// 下面这组兜底是“防御式配置”：
	// 即使环境变量被错误设置（比如 <= 0），服务也能回退到安全默认值继续运行。
	if cfg.BodyLimit <= 0 {
		cfg.BodyLimit = 2 * 1024 * 1024
	}
	if cfg.ServerConcurrency <= 0 {
		cfg.ServerConcurrency = 2048
	}
	if cfg.MaxConcurrentRenders <= 0 {
		cfg.MaxConcurrentRenders = 1
	}
	if cfg.RateLimitMax <= 0 {
		cfg.RateLimitMax = 600
	}
	if cfg.RateLimitWindow <= 0 {
		cfg.RateLimitWindow = time.Minute
	}
	if cfg.ProxyHeader == "" {
		cfg.ProxyHeader = "X-Forwarded-For"
	}
	// 定时清理间隔：
	// - >0：启用定时清理任务
	// - =0：关闭定时清理（仍保留写入后触发清理）
	// - <0：回退到默认值，避免错误配置导致行为异常
	if cfg.CacheCleanupInterval < 0 {
		cfg.CacheCleanupInterval = 10 * time.Minute
	}
	cfg.TrustedProxies = parseTrustedProxies(cfg.TrustedProxiesRaw)
	return &cfg, nil
}

// parseTrustedProxies 允许用逗号/分号/空白分隔，便于在不同平台里配置环境变量。
func parseTrustedProxies(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
