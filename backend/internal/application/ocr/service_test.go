package ocr

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"inksight/backend/internal/config"
	"inksight/backend/internal/domain/history"
	domainocr "inksight/backend/internal/domain/ocr"
)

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
	if v == "auto" || v == "v6" {
		if v == "auto" {
			return "v6", nil
		}
		return v, nil
	}
	return "", errors.New("版本不可用")
}
func (fakeEngine) Close() {}

type fakeDecoder struct{ calls int }

func (d *fakeDecoder) DecodeImage([]byte, int64) (*domainocr.Image, string, error) {
	d.calls++
	return nil, "", errors.New("not used")
}
func (d *fakeDecoder) DecodePDFInput([]byte, int64) ([]*domainocr.Image, []domainocr.TextPage, error) {
	d.calls++
	return nil, nil, errors.New("not used")
}
func (d *fakeDecoder) ExtractPDFPages([]byte, int64) ([]*domainocr.Image, []string, error) {
	d.calls++
	return nil, nil, errors.New("not used")
}
func (d *fakeDecoder) ImageToPNG(*domainocr.Image) ([]byte, error) {
	d.calls++
	return nil, errors.New("not used")
}

type fakeFiles struct{ file history.File }

func (f *fakeFiles) GetFile(uint) (*history.File, error)         { return &f.file, nil }
func (f *fakeFiles) GetFileByHash(string) (*history.File, error) { return &f.file, nil }
func (f *fakeFiles) CreateFile(*history.File) error              { return nil }
func (f *fakeFiles) UpdateFile(*history.File) error              { return nil }
func (f *fakeFiles) ListFiles(history.FileFilter, int, int) ([]history.File, int64, error) {
	return nil, 0, nil
}
func (f *fakeFiles) DeleteFile(uint) error { return nil }

type fakeRecords struct{ rec history.Record }

func (r *fakeRecords) GetRecord(uint) (*history.Record, error) { return &r.rec, nil }
func (r *fakeRecords) ListRecords(history.RecordFilter, int, int) ([]history.Record, int64, error) {
	return nil, 0, nil
}
func (r *fakeRecords) CreateRecord(*history.Record) error { return nil }
func (r *fakeRecords) UpdateRecord(*history.Record) error { return nil }
func (r *fakeRecords) FindCached(uint, string, bool) (*history.Record, error) {
	return &r.rec, nil
}
func (r *fakeRecords) DeleteRecords([]uint) (int64, error) { return 0, nil }
func (r *fakeRecords) DeleteRecordsByFile(uint) error      { return nil }

type failingStorage struct{ calls int }

func (s *failingStorage) Save(string, []byte, string) (string, error) {
	s.calls++
	return "", errors.New("not used")
}
func (s *failingStorage) Read(string) ([]byte, error) {
	s.calls++
	return nil, errors.New("storage read should not run when cache hits")
}
func (s *failingStorage) Delete(string) error {
	s.calls++
	return errors.New("not used")
}

type cacheOn struct{}

func (cacheOn) CacheEnabled() bool { return true }

func TestBatchHitsCacheBeforeReadAndDecode(t *testing.T) {
	file := &history.File{ID: 7, FileHash: "hash", FileName: "a.png", FilePath: "missing.png"}
	rec := &history.Record{ID: 9, FileID: 7, Version: "v6", FullText: "cached", BoxesJSON: "[]", NumBoxes: 4}
	decoder := &fakeDecoder{}
	storage := &failingStorage{}
	cfg := &config.Config{}
	cfg.Limits.MaxConcurrentTasks = 1
	svc := New(fakeEngine{}, nil, decoder, &fakeFiles{file: *file}, &fakeRecords{rec: *rec},
		storage, cfg, cacheOn{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	items, err := svc.Batch(context.Background(), []uint{7}, Options{Version: "v6"}, "test-req")
	if err != nil {
		t.Fatalf("批量识别失败: %v", err)
	}
	if len(items) != 1 || items[0].Error != "" || !items[0].Cached ||
		items[0].RecordID != 9 || items[0].Version != "v6" || items[0].NumLines != 4 {
		t.Fatalf("缓存命中结果不一致: %+v", items)
	}
	if storage.calls != 0 || decoder.calls != 0 {
		t.Fatalf("缓存命中后不应读取/解码: storage=%d decoder=%d", storage.calls, decoder.calls)
	}
}
