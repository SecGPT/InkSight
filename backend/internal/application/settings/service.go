// Package settings 提供运行时设置读取、更新与启动恢复。
package settings

import (
	"errors"
	"log/slog"
	"sync"
	"time"

	"inksight/backend/internal/config"
	domainocr "inksight/backend/internal/domain/ocr"
	"inksight/backend/internal/domain/settings"
)

var errInvalidVersion = errors.New("版本必须为 auto/v4/v5/v6 之一")

// Service 设置应用服务，同时作为 OCR 缓存开关的提供者。
type Service struct {
	repo   settings.Repository
	engine domainocr.Engine
	cfg    *config.Config
	log    *slog.Logger
	mu     sync.RWMutex
	cache  bool
}

// New 创建设置服务。
func New(repo settings.Repository, engine domainocr.Engine, cfg *config.Config, log *slog.Logger) *Service {
	return &Service{repo: repo, engine: engine, cfg: cfg, log: log, cache: cfg.Features.EnableCache}
}

// CacheEnabled 读取缓存开关（线程安全）。
func (s *Service) CacheEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache
}

// DefaultVersion 读取运行时默认版本（线程安全）。
func (s *Service) DefaultVersion() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.OCR.DefaultVersion
}

// Restore 启动时恢复持久化设置；单项失败仅记日志，不阻断启动。
func (s *Service) Restore() {
	rows, err := s.repo.All()
	if err != nil {
		s.log.Warn("读取设置失败", "error", err)
		return
	}
	for _, r := range rows {
		if err := s.apply(r.Key, r.Value); err != nil {
			s.log.Warn("恢复设置失败", "key", r.Key, "value", r.Value, "error", err)
		}
	}
}

// Get 返回运行时值与静态配置。
func (s *Service) Get() (map[string]string, map[string]any) {
	s.mu.RLock()
	values := map[string]string{
		"default_version": s.cfg.OCR.DefaultVersion,
		"enable_cache":    boolStr(s.cache),
	}
	s.mu.RUnlock()
	rows, err := s.repo.All()
	if err != nil {
		s.log.Warn("读取设置失败", "error", err)
	}
	for _, r := range rows {
		if _, ok := values[r.Key]; ok {
			values[r.Key] = r.Value
		}
	}
	static := map[string]any{
		"num_threads": s.cfg.OCR.NumThreads,
		"models_dir":  s.cfg.OCR.ModelsDir,
	}
	return values, static
}

// Update 应用并持久化可更新项；无成功项时返回首个错误。
func (s *Service) Update(body map[string]string) (map[string]string, error) {
	applied := map[string]string{}
	var firstErr error
	for _, key := range []string{"default_version", "enable_cache"} {
		v, ok := body[key]
		if !ok {
			continue
		}
		if err := s.apply(key, v); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		applied[key] = v
		_ = s.repo.SaveSetting(settings.Setting{Key: key, Value: v, UpdatedAt: time.Now().Unix()})
	}
	if len(applied) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, errors.New("没有可更新的设置项（支持: default_version, enable_cache）")
	}
	// 更新完成日志由 http 层记录（含 request_id），此处不重复打点
	return applied, nil
}

func (s *Service) apply(key, value string) error {
	switch key {
	case "default_version":
		if value != "auto" && value != "v4" && value != "v5" && value != "v6" {
			return errInvalidVersion
		}
		if _, err := s.engine.Resolve(value); err != nil && value != "auto" {
			return err
		}
		s.mu.Lock()
		s.cfg.OCR.DefaultVersion = value
		s.mu.Unlock()
	case "enable_cache":
		s.mu.Lock()
		s.cache = value == "1" || value == "true"
		s.mu.Unlock()
	default:
		return errors.New("未知设置项")
	}
	return nil
}

func boolStr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
