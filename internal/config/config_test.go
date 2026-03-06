package config

import (
	"testing"
	"time"

	"github.com/spf13/viper"
)

func TestLoad_DefaultCacheCleanupInterval(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config failed: %v", err)
	}
	if cfg.CacheCleanupInterval != 10*time.Minute {
		t.Fatalf("unexpected cache cleanup interval: %s", cfg.CacheCleanupInterval)
	}
}

func TestLoad_ZeroCacheCleanupIntervalDisablesScheduler(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("CACHE_CLEANUP_INTERVAL", "0s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config failed: %v", err)
	}
	if cfg.CacheCleanupInterval != 0 {
		t.Fatalf("expected zero interval, got: %s", cfg.CacheCleanupInterval)
	}
}

func TestLoad_NegativeCacheCleanupIntervalFallsBack(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("CACHE_CLEANUP_INTERVAL", "-1s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config failed: %v", err)
	}
	if cfg.CacheCleanupInterval != 10*time.Minute {
		t.Fatalf("expected fallback interval 10m, got: %s", cfg.CacheCleanupInterval)
	}
}
