// Package dashboard 提供首页看板聚合查询。
package dashboard

import (
	"inksight/backend/internal/config"
	"inksight/backend/internal/domain/history"
	domainocr "inksight/backend/internal/domain/ocr"
)

// Service 看板服务。
type Service struct {
	stats  history.StatsRepository
	files  history.FileRepository
	engine domainocr.Engine
	cfg    *config.Config
	cache  interface{ CacheEnabled() bool }
}

// New 创建看板服务。
func New(stats history.StatsRepository, files history.FileRepository, engine domainocr.Engine,
	cfg *config.Config, cache interface{ CacheEnabled() bool }) *Service {
	return &Service{stats: stats, files: files, engine: engine, cfg: cfg, cache: cache}
}

// RecentItem 最近记录项。
type RecentItem struct {
	history.Record
	FileName string `json:"file_name"`
	Display  string `json:"display_text"`
}

// Data 看板数据。
type Data struct {
	FilesTotal   int64                   `json:"files_total"`
	RecordsTotal int64                   `json:"records_total"`
	LinesTotal   int64                   `json:"lines_total"`
	TodayRecords int64                   `json:"records_today"`
	AvgCostMs    float64                 `json:"avg_cost_ms"`
	SevenDays    []history.DayCount      `json:"seven_days"`
	Recent       []RecentItem            `json:"recent"`
	Engine       string                  `json:"engine"`
	Versions     []domainocr.VersionInfo `json:"versions"`
	ResolvedVer  string                  `json:"resolved_version"`
	CacheEnabled bool                    `json:"cache_enabled"`
}

// Get 聚合看板数据。
func (s *Service) Get() (Data, error) {
	st, err := s.stats.Stats()
	if err != nil {
		return Data{}, err
	}
	d := Data{
		FilesTotal: st.FilesTotal, RecordsTotal: st.RecordsTotal, LinesTotal: st.LinesTotal,
		TodayRecords: st.TodayRecords, AvgCostMs: st.AvgCostMs, SevenDays: st.SevenDays,
		Engine: s.engine.Name(), Versions: s.engine.AvailableVersions(),
		CacheEnabled: s.cache.CacheEnabled(),
	}
	if v, err := s.engine.Resolve("auto"); err == nil {
		d.ResolvedVer = v
	}
	d.Recent = make([]RecentItem, 0, len(st.RecentRecords))
	for _, r := range st.RecentRecords {
		it := RecentItem{Record: r, Display: r.DisplayText()}
		if f, err := s.files.GetFile(r.FileID); err == nil {
			it.FileName = f.FileName
		}
		d.Recent = append(d.Recent, it)
	}
	return d, nil
}
