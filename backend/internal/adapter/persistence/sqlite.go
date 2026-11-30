// Package persistence 提供基于 SQLite/GORM 的仓储实现。
// 领域模型保持纯净，本包负责行结构与领域对象的转换。
package persistence

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"inksight/backend/internal/domain/history"
	"inksight/backend/internal/domain/settings"
)

// Store SQLite 仓储聚合，实现 history/settings 的仓储端口。
type Store struct{ db *gorm.DB }

type fileRow struct {
	ID        uint   `gorm:"primaryKey"`
	FileHash  string `gorm:"uniqueIndex;size:64"`
	FileName  string `gorm:"index;size:255"`
	FilePath  string
	FileSize  int64
	Format    string `gorm:"size:16"`
	Width     int
	Height    int
	Remark    string `gorm:"size:512"`
	CreatedAt int64
	UpdatedAt int64
}

func (fileRow) TableName() string { return "ocr_files" }

type recordRow struct {
	ID            uint   `gorm:"primaryKey"`
	FileID        uint   `gorm:"index"`
	FileHash      string `gorm:"index;size:64"`
	Version       string `gorm:"index;size:8"`
	FullText      string
	CorrectedText string
	BoxesJSON     string
	NumBoxes      int
	CostMs        int64
	EnableCls     bool
	Cached        bool
	TextLayer     bool
	Rotation      int     // 识别前整图转正角度（整图分析启用且转正时非 0）
	Clarity       float64 // 清晰度 P(clear) 0~1（整图分析启用时非 0）
	CreatedAt     int64
}

func (recordRow) TableName() string { return "ocr_records" }

type settingRow struct {
	Key       string `gorm:"primaryKey;size:64"`
	Value     string `gorm:"size:1024"`
	UpdatedAt int64
}

func (settingRow) TableName() string { return "settings" }

// NewSQLite 打开数据库并自动迁移表结构。
func NewSQLite(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&fileRow{}, &recordRow{}, &settingRow{}); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// ---- 文件 ----

func (s *Store) GetFile(id uint) (*history.File, error) {
	var row fileRow
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return toFile(row), nil
}

func (s *Store) GetFileByHash(hash string) (*history.File, error) {
	var row fileRow
	if err := s.db.Where("file_hash = ?", hash).First(&row).Error; err != nil {
		return nil, err
	}
	return toFile(row), nil
}

func (s *Store) CreateFile(f *history.File) error {
	if f.CreatedAt == 0 {
		f.CreatedAt = time.Now().Unix()
	}
	f.UpdatedAt = f.CreatedAt
	row := fromFile(f)
	if err := s.db.Create(&row).Error; err != nil {
		return err
	}
	f.ID = row.ID
	return nil
}

// ---- 列筛选表达式 ----

var (
	numExprRe  = regexp.MustCompile(`^(>=|<=|>|<|=)?\s*([\d.]+)$`)
	sizeExprRe = regexp.MustCompile(`^(>=|<=|>|<|=)?\s*([\d.]+)\s*(B|KB|MB|GB)?$`)
)

// numExpr 解析数值比较表达式（行数/耗时）："10"、">10"、">=10"、"<10"、"<=10"；无效表达式 ok=false
func numExpr(expr string) (op string, val float64, ok bool) {
	m := numExprRe.FindStringSubmatch(strings.TrimSpace(expr))
	if m == nil {
		return "", 0, false
	}
	v, err := strconv.ParseFloat(m[2], 64)
	if err != nil {
		return "", 0, false
	}
	if m[1] == "" {
		m[1] = "="
	}
	return m[1], v, true
}

// sizeExpr 大小比较表达式：支持 B/KB/MB/GB（1024 进制）单位后缀（如 ">=1MB"、"500KB"），换算为字节
func sizeExpr(expr string) (op string, val float64, ok bool) {
	m := sizeExprRe.FindStringSubmatch(strings.TrimSpace(strings.ToUpper(expr)))
	if m == nil {
		return "", 0, false
	}
	v, err := strconv.ParseFloat(m[2], 64)
	if err != nil || v < 0 {
		return "", 0, false
	}
	switch m[3] {
	case "KB":
		v *= 1024
	case "MB":
		v *= 1024 * 1024
	case "GB":
		v *= 1024 * 1024 * 1024
	}
	if m[1] == "" {
		m[1] = "="
	}
	return m[1], v, true
}

// likeCond 子串匹配值（列筛选 LIKE 用）
func likeCond(v string) string { return "%" + strings.TrimSpace(v) + "%" }

// parseDay 解析 YYYY-MM-DD 为本地时区当日零点；无效日期 ok=false（筛选跳过）
func parseDay(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
	return t, err == nil
}

func (s *Store) UpdateFile(f *history.File) error {
	row := fromFile(f)
	return s.db.Save(&row).Error
}

// ListFiles 按列筛选查询文件（filter 字段与前端表头筛选行列顺序对应，空值跳过）。
func (s *Store) ListFiles(f history.FileFilter, offset, limit int) ([]history.File, int64, error) {
	q := s.db.Model(&fileRow{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("file_name LIKE ? OR file_hash LIKE ? OR remark LIKE ?", like, like, like)
	}
	if strings.TrimSpace(f.Name) != "" {
		q = q.Where("file_name LIKE ?", likeCond(f.Name))
	}
	if t, ok := parseDay(f.Start); ok {
		q = q.Where("created_at >= ?", t.Unix())
	}
	if t, ok := parseDay(f.End); ok {
		q = q.Where("created_at < ?", t.AddDate(0, 0, 1).Unix()) // 止日含当日：次日零点开区间
	}
	if f.Format != "" {
		q = q.Where("format = ?", f.Format)
	}
	if strings.TrimSpace(f.Dims) != "" {
		q = q.Where("printf('%d×%d', width, height) LIKE ?", likeCond(f.Dims))
	}
	if op, val, ok := sizeExpr(f.Size); ok {
		q = q.Where("file_size "+op+" ?", val)
	}
	if strings.TrimSpace(f.Remark) != "" {
		q = q.Where("remark LIKE ?", likeCond(f.Remark))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []fileRow
	if err := q.Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]history.File, 0, len(rows))
	for _, r := range rows {
		out = append(out, *toFile(r))
	}
	return out, total, nil
}

func (s *Store) DeleteFile(id uint) error {
	return s.db.Delete(&fileRow{}, id).Error
}

// ---- 识别记录 ----

func (s *Store) GetRecord(id uint) (*history.Record, error) {
	var row recordRow
	if err := s.db.First(&row, id).Error; err != nil {
		return nil, err
	}
	return toRecord(row), nil
}

// ListRecords 按列筛选查询识别记录（filter 字段与前端表头筛选行列顺序对应，空值跳过）。
// 文件名列筛选：先查匹配文件 ID 再 file_id IN——避免 join 后两表同名 id/created_at 列的
// 歧义与驱动对 `表.*` 选择的兼容问题。
func (s *Store) ListRecords(f history.RecordFilter, offset, limit int) ([]history.Record, int64, error) {
	q := s.db.Model(&recordRow{})
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("ocr_records.full_text LIKE ? OR ocr_records.corrected_text LIKE ?", like, like)
	}
	if f.FileID != 0 {
		q = q.Where("ocr_records.file_id = ?", f.FileID)
	}
	if t, ok := parseDay(f.Start); ok {
		q = q.Where("ocr_records.created_at >= ?", t.Unix())
	}
	if t, ok := parseDay(f.End); ok {
		q = q.Where("ocr_records.created_at < ?", t.AddDate(0, 0, 1).Unix()) // 止日含当日：次日零点开区间
	}
	if strings.TrimSpace(f.FileName) != "" {
		var ids []uint
		if err := s.db.Model(&fileRow{}).Where("file_name LIKE ?", likeCond(f.FileName)).Pluck("id", &ids).Error; err != nil {
			return nil, 0, err
		}
		if len(ids) == 0 {
			return []history.Record{}, 0, nil // 无匹配文件，直接空结果
		}
		q = q.Where("ocr_records.file_id IN ?", ids)
	}
	if f.Version != "" {
		q = q.Where("ocr_records.version = ?", f.Version)
	}
	if op, val, ok := numExpr(f.Lines); ok {
		q = q.Where("ocr_records.num_boxes "+op+" ?", val)
	}
	if op, val, ok := numExpr(f.Cost); ok {
		q = q.Where("ocr_records.cost_ms "+op+" ?", val*1000) // 筛选按秒输入，存储毫秒
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []recordRow
	if err := q.Order("ocr_records.id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]history.Record, 0, len(rows))
	for _, r := range rows {
		out = append(out, *toRecord(r))
	}
	return out, total, nil
}

func (s *Store) CreateRecord(r *history.Record) error {
	r.CreatedAt = time.Now().Unix()
	row := fromRecord(r)
	if err := s.db.Create(&row).Error; err != nil {
		return err
	}
	r.ID = row.ID
	return nil
}

func (s *Store) UpdateRecord(r *history.Record) error {
	row := fromRecord(r)
	return s.db.Save(&row).Error
}

func (s *Store) FindCached(fileID uint, version string, enableCls bool) (*history.Record, error) {
	var row recordRow
	err := s.db.Where("file_id = ? AND version = ? AND enable_cls = ?", fileID, version, enableCls).
		Order("id DESC").First(&row).Error
	if err != nil {
		return nil, err
	}
	return toRecord(row), nil
}

func (s *Store) DeleteRecords(ids []uint) (int64, error) {
	res := s.db.Delete(&recordRow{}, ids)
	return res.RowsAffected, res.Error
}

func (s *Store) DeleteRecordsByFile(fileID uint) error {
	return s.db.Where("file_id = ?", fileID).Delete(&recordRow{}).Error
}

// ---- 看板统计 ----

func (s *Store) Stats() (history.Stats, error) {
	var st history.Stats
	if err := s.db.Model(&fileRow{}).Count(&st.FilesTotal).Error; err != nil {
		return st, err
	}
	if err := s.db.Model(&recordRow{}).Count(&st.RecordsTotal).Error; err != nil {
		return st, err
	}
	if err := s.db.Model(&recordRow{}).Select("COALESCE(SUM(num_boxes),0)").Scan(&st.LinesTotal).Error; err != nil {
		return st, err
	}

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	if err := s.db.Model(&recordRow{}).Where("created_at >= ?", todayStart).Count(&st.TodayRecords).Error; err != nil {
		return st, err
	}
	if err := s.db.Model(&recordRow{}).Where("cost_ms > 0").
		Select("COALESCE(AVG(cost_ms),0)").Scan(&st.AvgCostMs).Error; err != nil {
		return st, err
	}

	weekStart := todayStart - int64(6*86400)
	type row struct {
		Day string
		Cnt int64
	}
	var rows []row
	if err := s.db.Model(&recordRow{}).
		Select("date(created_at, 'unixepoch', 'localtime') AS day, COUNT(*) AS cnt").
		Where("created_at >= ?", weekStart).Group("day").Scan(&rows).Error; err != nil {
		return st, err
	}
	fill := map[string]int64{}
	for _, r := range rows {
		fill[r.Day] = r.Cnt
	}
	st.SevenDays = make([]history.DayCount, 0, 7)
	for i := 0; i < 7; i++ {
		d := time.Unix(weekStart+int64(i*86400), 0)
		st.SevenDays = append(st.SevenDays, history.DayCount{Date: d.Format("01-02"), Count: fill[d.Format("2006-01-02")]})
	}

	var recent []recordRow
	if err := s.db.Order("id DESC").Limit(8).Find(&recent).Error; err != nil {
		return st, err
	}
	st.RecentRecords = make([]history.Record, 0, len(recent))
	for _, r := range recent {
		st.RecentRecords = append(st.RecentRecords, *toRecord(r))
	}
	return st, nil
}

// ---- 设置 ----

func (s *Store) All() ([]settings.Setting, error) {
	var rows []settingRow
	if err := s.db.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]settings.Setting, 0, len(rows))
	for _, r := range rows {
		out = append(out, settings.Setting{Key: r.Key, Value: r.Value, UpdatedAt: r.UpdatedAt})
	}
	return out, nil
}

func (s *Store) SaveSetting(v settings.Setting) error {
	return s.db.Save(&settingRow{Key: v.Key, Value: v.Value, UpdatedAt: v.UpdatedAt}).Error
}

// ---- 转换 ----

func toFile(r fileRow) *history.File {
	return &history.File{
		ID: r.ID, FileHash: r.FileHash, FileName: r.FileName, FilePath: r.FilePath,
		FileSize: r.FileSize, Format: r.Format, Width: r.Width, Height: r.Height,
		Remark: r.Remark, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func fromFile(f *history.File) fileRow {
	return fileRow{
		ID: f.ID, FileHash: f.FileHash, FileName: f.FileName, FilePath: f.FilePath,
		FileSize: f.FileSize, Format: f.Format, Width: f.Width, Height: f.Height,
		Remark: f.Remark, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
}

func toRecord(r recordRow) *history.Record {
	return &history.Record{
		ID: r.ID, FileID: r.FileID, FileHash: r.FileHash, Version: r.Version,
		FullText: r.FullText, CorrectedText: r.CorrectedText, BoxesJSON: r.BoxesJSON,
		NumBoxes: r.NumBoxes, CostMs: r.CostMs, EnableCls: r.EnableCls,
		Cached: r.Cached, TextLayer: r.TextLayer,
		Rotation: r.Rotation, Clarity: r.Clarity, CreatedAt: r.CreatedAt,
	}
}

func fromRecord(r *history.Record) recordRow {
	return recordRow{
		ID: r.ID, FileID: r.FileID, FileHash: r.FileHash, Version: r.Version,
		FullText: r.FullText, CorrectedText: r.CorrectedText, BoxesJSON: r.BoxesJSON,
		NumBoxes: r.NumBoxes, CostMs: r.CostMs, EnableCls: r.EnableCls,
		Cached: r.Cached, TextLayer: r.TextLayer,
		Rotation: r.Rotation, Clarity: r.Clarity, CreatedAt: r.CreatedAt,
	}
}
