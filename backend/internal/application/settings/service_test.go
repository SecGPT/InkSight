package settings

import (
	"errors"
	"io"
	"log/slog"
	"testing"

	"inksight/backend/internal/config"
	domainocr "inksight/backend/internal/domain/ocr"
	"inksight/backend/internal/domain/settings"
)

type fakeRepo struct{ rows map[string]settings.Setting }

func (f *fakeRepo) All() ([]settings.Setting, error) {
	out := make([]settings.Setting, 0, len(f.rows))
	for _, v := range f.rows {
		out = append(out, v)
	}
	return out, nil
}

func (f *fakeRepo) SaveSetting(s settings.Setting) error {
	f.rows[s.Key] = s
	return nil
}

type fakeEngine struct{}

func (fakeEngine) Name() string { return "fake" }
func (fakeEngine) Recognize(*domainocr.Image, string, bool) (*domainocr.Result, error) {
	return nil, errors.New("not used")
}
func (fakeEngine) StreamRecognize(*domainocr.Image, string, bool, func(int, domainocr.TextBox)) (*domainocr.Result, error) {
	return nil, errors.New("not used")
}
func (fakeEngine) AvailableVersions() []domainocr.VersionInfo { return nil }
func (fakeEngine) Resolve(v string) (string, error) {
	if v == "auto" || v == "v4" || v == "v5" || v == "v6" {
		if v == "auto" {
			return "v6", nil
		}
		return v, nil
	}
	return "", errors.New("不可用")
}
func (fakeEngine) Close() {}

func TestRestoreAndUpdate(t *testing.T) {
	cfg := &config.Config{}
	cfg.OCR.DefaultVersion = "v4"
	cfg.Features.EnableCache = true
	repo := &fakeRepo{rows: map[string]settings.Setting{
		"default_version": {Key: "default_version", Value: "v6"},
		"enable_cache":    {Key: "enable_cache", Value: "0"},
	}}
	svc := New(repo, fakeEngine{}, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	svc.Restore()
	if cfg.OCR.DefaultVersion != "v6" || svc.CacheEnabled() {
		t.Fatalf("恢复设置失败: version=%s cache=%v", cfg.OCR.DefaultVersion, svc.CacheEnabled())
	}
	if _, err := svc.Update(map[string]string{"default_version": "v9"}); err == nil {
		t.Fatal("非法版本应返回错误")
	}
	applied, err := svc.Update(map[string]string{"default_version": "v5", "enable_cache": "1"})
	if err != nil || len(applied) != 2 {
		t.Fatalf("更新设置失败: %v %v", applied, err)
	}
	if cfg.OCR.DefaultVersion != "v5" || !svc.CacheEnabled() || repo.rows["default_version"].Value != "v5" {
		t.Fatalf("更新后状态不一致: version=%s cache=%v", cfg.OCR.DefaultVersion, svc.CacheEnabled())
	}
}
