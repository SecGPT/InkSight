package persistence

import (
	"path/filepath"
	"testing"

	"inksight/backend/internal/domain/history"
	"inksight/backend/internal/domain/settings"
)

func TestStoreFileRecordAndSettings(t *testing.T) {
	store, err := NewSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}

	f := &history.File{FileHash: "abc", FileName: "a.png", FilePath: "images/a.png", FileSize: 3, Format: "png", Width: 10, Height: 5}
	if err := store.CreateFile(f); err != nil {
		t.Fatalf("创建文件失败: %v", err)
	}
	if f.ID == 0 {
		t.Fatal("创建文件后 ID 未回填")
	}
	got, err := store.GetFileByHash("abc")
	if err != nil || got.ID != f.ID || got.FileName != "a.png" {
		t.Fatalf("按 hash 查询不一致: %+v, %v", got, err)
	}
	list, total, err := store.ListFiles(history.FileFilter{Keyword: "a"}, 0, 10)
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("文件列表不一致: total=%d list=%d err=%v", total, len(list), err)
	}

	r := &history.Record{FileID: f.ID, FileHash: f.FileHash, Version: "v6", FullText: "hello", BoxesJSON: "[]", NumBoxes: 1, CostMs: 12}
	if err := store.CreateRecord(r); err != nil {
		t.Fatalf("创建记录失败: %v", err)
	}
	cached, err := store.FindCached(f.ID, "v6", false)
	if err != nil || cached.ID != r.ID || cached.FullText != "hello" {
		t.Fatalf("缓存查询不一致: %+v, %v", cached, err)
	}
	stats, err := store.Stats()
	if err != nil || stats.FilesTotal != 1 || stats.RecordsTotal != 1 || stats.LinesTotal != 1 || len(stats.SevenDays) != 7 {
		t.Fatalf("统计不一致: %+v, %v", stats, err)
	}

	if err := store.SaveSetting(settings.Setting{Key: "default_version", Value: "v6", UpdatedAt: 1}); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}
	rows, err := store.All()
	if err != nil || len(rows) != 1 || rows[0].Value != "v6" {
		t.Fatalf("设置读取不一致: %+v, %v", rows, err)
	}
}
