// Package system 提供系统运行信息查询。
package system

import (
	"os"
	"runtime"

	"inksight/backend/internal/config"
	domainocr "inksight/backend/internal/domain/ocr"
	"inksight/backend/pkg/version"
)

// RuntimeProvider 提供运行时可变设置，避免直读可变配置。
type RuntimeProvider interface {
	CacheEnabled() bool
	DefaultVersion() string
}

// Service 系统信息服务。
type Service struct {
	engine  domainocr.Engine
	cfg     *config.Config
	runtime RuntimeProvider
}

// New 创建系统信息服务。
func New(engine domainocr.Engine, cfg *config.Config, runtime RuntimeProvider) *Service {
	return &Service{engine: engine, cfg: cfg, runtime: runtime}
}

// Info 返回与既有接口一致的系统信息字段。
func (s *Service) Info() map[string]any {
	resolved := ""
	if v, err := s.engine.Resolve("auto"); err == nil {
		resolved = v
	}
	size := int64(0)
	if st, err := os.Stat(s.cfg.Database.SQLitePath); err == nil {
		size = st.Size()
	}
	return map[string]any{
		"service":          "InkSight",
		"version":          version.Version,
		"commit":           version.Commit,
		"branch":           version.Branch,
		"build_time":       version.BuildTime,
		"engine":           s.engine.Name(),
		"versions":         s.engine.AvailableVersions(),
		"default_version":  s.runtime.DefaultVersion(),
		"resolved_version": resolved,
		"formats":          domainocr.SupportedFormats,
		"max_file_mb":      s.cfg.Storage.MaxFileSizeMB,
		"max_pixels":       s.cfg.Recognition.MaxImagePixels,
		"max_concurrent":   s.cfg.Limits.MaxConcurrentTasks,
		"cache_enabled":    s.runtime.CacheEnabled(),
		"go":               runtime.Version(),
		"os":               runtime.GOOS + "/" + runtime.GOARCH,
		"db_size":          size,
	}
}
