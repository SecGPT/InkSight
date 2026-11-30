// Package history 提供文件、识别历史与批量删除的应用服务。
package history

import (
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"inksight/backend/internal/application/apperr"

	"inksight/backend/internal/config"
	"inksight/backend/internal/domain/history"
	domainocr "inksight/backend/internal/domain/ocr"
)

// Service 历史/文件应用服务。
type Service struct {
	files   history.FileRepository
	records history.RecordRepository
	storage history.FileStorage
	decoder domainocr.Decoder
	cfg     *config.Config
	log     *slog.Logger
}

// New 创建应用服务。
func New(files history.FileRepository, records history.RecordRepository, storage history.FileStorage,
	decoder domainocr.Decoder, cfg *config.Config, log *slog.Logger) *Service {
	return &Service{files: files, records: records, storage: storage, decoder: decoder, cfg: cfg, log: log}
}

// FilePage 文件分页结果。
type FilePage struct {
	List     []history.File `json:"list"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// RecordItem 识别历史列表项（含文件名与解析后的行结果）。
type RecordItem struct {
	history.Record
	FileName string              `json:"file_name"`
	Boxes    []domainocr.TextBox `json:"boxes"`
	Display  string              `json:"display_text"`
}

// RecordPage 识别历史分页结果。
type RecordPage struct {
	List     []RecordItem `json:"list"`
	Total    int64        `json:"total"`
	Page     int          `json:"page"`
	PageSize int          `json:"page_size"`
}

// ListFiles 文件列表（filter 与前端表头筛选行列顺序对应）。
func (s *Service) ListFiles(f history.FileFilter, page, pageSize int) (FilePage, error) {
	page, pageSize = s.page(page, pageSize)
	list, total, err := s.files.ListFiles(f, (page-1)*pageSize, pageSize)
	if err != nil {
		return FilePage{}, err
	}
	return FilePage{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

// GetFileByHash 按 hash 查询文件（秒传预检）。
func (s *Service) GetFileByHash(hash string) (*history.File, error) {
	f, err := s.files.GetFileByHash(hash)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "", err)
	}
	return f, nil
}

// GetFile 查询文件（供接口层先校验存在性）。
func (s *Service) GetFile(id uint) (*history.File, error) {
	f, err := s.files.GetFile(id)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "", err)
	}
	return f, nil
}

// UpdateFile 更新文件名/备注。
func (s *Service) UpdateFile(id uint, fileName, remark string) (*history.File, error) {
	f, err := s.files.GetFile(id)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "", err)
	}
	if fileName != "" {
		f.FileName = fileName
	}
	f.Remark = remark
	f.UpdatedAt = time.Now().Unix()
	if err := s.files.UpdateFile(f); err != nil {
		return nil, apperr.New(apperr.SaveFailed, "", err)
	}
	return f, nil
}

// DeleteFile 删除文件、关联识别记录与本地图片。
func (s *Service) DeleteFile(id uint) error {
	f, err := s.files.GetFile(id)
	if err != nil {
		return apperr.New(apperr.NotFound, "", err)
	}
	if err := s.records.DeleteRecordsByFile(id); err != nil {
		return apperr.New(apperr.DeleteFailed, "", err)
	}
	if f.FilePath != "" {
		_ = s.storage.Delete(f.FilePath)
	}
	return s.files.DeleteFile(id)
}

// DeleteFiles 批量删除文件，返回成功数与失败明细；reqID 随单文件失败日志输出。
func (s *Service) DeleteFiles(ids []uint, reqID string) (int64, []map[string]any) {
	deleted := int64(0)
	fails := make([]map[string]any, 0)
	for _, id := range ids {
		if err := s.DeleteFile(id); err != nil {
			s.log.Warn("批量删除文件单个失败", "file_id", id, "error", err, "request_id", reqID)
			fails = append(fails, map[string]any{"id": id, "error": err.Error()})
			continue
		}
		deleted++
	}
	return deleted, fails
}

// ReadFile 读取文件原图字节。
func (s *Service) ReadFile(id uint) (*history.File, []byte, error) {
	f, err := s.files.GetFile(id)
	if err != nil {
		return nil, nil, apperr.New(apperr.NotFound, "", err)
	}
	data, err := s.storage.Read(f.FilePath)
	if err != nil {
		return nil, nil, apperr.New(apperr.FileRead, "", err)
	}
	return f, data, nil
}

// ReadPageImage 读取 PDF 第 n 页图像（1-based）；非 PDF 回退原图。
func (s *Service) ReadPageImage(id uint, n string) ([]byte, bool, error) {
	f, data, err := s.ReadFile(id)
	if err != nil {
		return nil, false, err
	}
	if f.Format != "pdf" || n == "" {
		return data, false, nil
	}
	pages, _, err := s.decoder.ExtractPDFPages(data, s.cfg.Recognition.MaxImagePixels)
	if err != nil {
		return nil, false, apperr.New(apperr.DecodeFailed, err.Error(), err)
	}
	page, err := strconv.Atoi(n)
	if err != nil || page < 1 || page > len(pages) {
		return nil, false, apperr.New(apperr.PageRange, fmt.Sprintf("页码超出范围（共%d页）", len(pages)), nil)
	}
	png, err := s.decoder.ImageToPNG(pages[page-1])
	if err != nil {
		return nil, false, apperr.New(apperr.ImageFailed, "页面图像编码失败", err)
	}
	return png, true, nil
}

// ListRecords 识别历史列表（filter 与前端表头筛选行列顺序对应）。
func (s *Service) ListRecords(f history.RecordFilter, page, pageSize int) (RecordPage, error) {
	page, pageSize = s.page(page, pageSize)
	recs, total, err := s.records.ListRecords(f, (page-1)*pageSize, pageSize)
	if err != nil {
		return RecordPage{}, err
	}
	items := make([]RecordItem, 0, len(recs))
	for _, r := range recs {
		items = append(items, s.item(r))
	}
	return RecordPage{List: items, Total: total, Page: page, PageSize: pageSize}, nil
}

// GetRecord 识别记录详情。
func (s *Service) GetRecord(id uint) (*RecordItem, error) {
	r, err := s.records.GetRecord(id)
	if err != nil {
		return nil, apperr.New(apperr.NotFound, "", err)
	}
	it := s.item(*r)
	return &it, nil
}

// SaveCorrection 保存人工修正文本。
func (s *Service) SaveCorrection(id uint, text string) error {
	r, err := s.records.GetRecord(id)
	if err != nil {
		return apperr.New(apperr.NotFound, "", err)
	}
	r.CorrectedText = text
	if err := s.records.UpdateRecord(r); err != nil {
		return apperr.New(apperr.SaveFailed, "", err)
	}
	return nil
}

// DeleteRecord 删除单条识别记录；ID 不存在时与迁移前一致，按 0 行删除成功处理。
func (s *Service) DeleteRecord(id uint) error {
	if _, err := s.records.DeleteRecords([]uint{id}); err != nil {
		return apperr.New(apperr.DeleteFailed, "", err)
	}
	return nil
}

// DeleteRecords 批量删除识别记录。
func (s *Service) DeleteRecords(ids []uint) (int64, error) {
	n, err := s.records.DeleteRecords(ids)
	if err != nil {
		return 0, apperr.New(apperr.DeleteFailed, "", err)
	}
	return n, nil
}

func (s *Service) item(r history.Record) RecordItem {
	it := RecordItem{
		Record: r, Boxes: domainocr.UnmarshalBoxes(r.BoxesJSON),
		Display: r.DisplayText(),
	}
	if f, err := s.files.GetFile(r.FileID); err == nil {
		it.FileName = f.FileName
	}
	return it
}

func (s *Service) page(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = s.cfg.Limits.DefaultPageSize
	}
	if pageSize > s.cfg.Limits.MaxPageSize {
		pageSize = s.cfg.Limits.MaxPageSize
	}
	return page, pageSize
}
