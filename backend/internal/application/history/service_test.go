package history

import (
	"errors"
	"io"
	"log/slog"
	"testing"

	apperr "inksight/backend/internal/application/apperr"
	"inksight/backend/internal/config"
	"inksight/backend/internal/domain/history"
)

type fakeFiles struct{ calls int }

func (f *fakeFiles) GetFile(uint) (*history.File, error) {
	f.calls++
	return nil, errors.New("not used")
}
func (f *fakeFiles) GetFileByHash(string) (*history.File, error) { return nil, nil }
func (f *fakeFiles) CreateFile(*history.File) error              { return nil }
func (f *fakeFiles) UpdateFile(*history.File) error              { return nil }
func (f *fakeFiles) ListFiles(history.FileFilter, int, int) ([]history.File, int64, error) {
	return nil, 0, nil
}
func (f *fakeFiles) DeleteFile(uint) error { return nil }

type fakeRecords struct {
	getCalls     int
	deleteIDs    []uint
	deleteResult int64
	deleteErr    error
}

func (r *fakeRecords) GetRecord(uint) (*history.Record, error) {
	r.getCalls++
	return nil, errors.New("not used")
}
func (r *fakeRecords) ListRecords(history.RecordFilter, int, int) ([]history.Record, int64, error) {
	return nil, 0, nil
}
func (r *fakeRecords) CreateRecord(*history.Record) error { return nil }
func (r *fakeRecords) UpdateRecord(*history.Record) error { return nil }
func (r *fakeRecords) FindCached(uint, string, bool) (*history.Record, error) {
	return nil, errors.New("not used")
}
func (r *fakeRecords) DeleteRecords(ids []uint) (int64, error) {
	r.deleteIDs = ids
	return r.deleteResult, r.deleteErr
}
func (r *fakeRecords) DeleteRecordsByFile(uint) error { return nil }

func TestDeleteRecordKeepsMissingIDSuccessful(t *testing.T) {
	files := &fakeFiles{}
	records := &fakeRecords{}
	svc := New(files, records, nil, nil, &config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := svc.DeleteRecord(99); err != nil {
		t.Fatalf("删除不存在 ID 应与迁移前一致返回成功: %v", err)
	}
	if records.getCalls != 0 {
		t.Fatalf("删除前不应查询记录: %d", records.getCalls)
	}
	if len(records.deleteIDs) != 1 || records.deleteIDs[0] != 99 {
		t.Fatalf("删除参数不一致: %v", records.deleteIDs)
	}
}

func TestDeleteRecordMapsDeleteFailure(t *testing.T) {
	records := &fakeRecords{deleteErr: errors.New("db failed")}
	svc := New(&fakeFiles{}, records, nil, nil, &config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err := svc.DeleteRecord(1)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.DeleteFailed {
		t.Fatalf("删除失败应映射 DeleteFailed: %v", err)
	}
}
