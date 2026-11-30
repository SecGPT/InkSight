// Package ocr 编排识别用例：输入准备、缓存、同步/流式/批量识别与历史落库。
package ocr

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"inksight/backend/internal/application/apperr"
	"inksight/backend/internal/config"
	"inksight/backend/internal/domain/history"
	domainocr "inksight/backend/internal/domain/ocr"
)

// CachePolicy 由设置服务提供缓存开关。
type CachePolicy interface {
	CacheEnabled() bool
}

// Service OCR 应用服务。
type Service struct {
	engine   domainocr.Engine
	analyzer domainocr.ImageAnalyzer // 整图分析（方向转正/清晰度，可 nil = 未启用）
	decoder  domainocr.Decoder
	files    history.FileRepository
	records  history.RecordRepository
	storage  history.FileStorage
	cfg      *config.Config
	cache    CachePolicy
	log      *slog.Logger
	sem      chan struct{}
}

// New 创建 OCR 应用服务。cfg 指针在设置更新时同步修改默认版本。
// analyzer 为整图分析器（nil = 未启用：模型缺失或配置关闭）。
func New(engine domainocr.Engine, analyzer domainocr.ImageAnalyzer, decoder domainocr.Decoder,
	files history.FileRepository, records history.RecordRepository, storage history.FileStorage,
	cfg *config.Config, cache CachePolicy, log *slog.Logger) *Service {
	n := cfg.Limits.MaxConcurrentTasks
	if n < 1 {
		n = 1
	}
	return &Service{
		engine: engine, analyzer: analyzer, decoder: decoder, files: files, records: records,
		storage: storage, cfg: cfg, cache: cache, log: log, sem: make(chan struct{}, n),
	}
}

// Options 识别选项。
type Options struct {
	Version   string
	EnableCls bool
	Force     bool
}

// Input 识别输入：Data 优先（上传），否则按 Hash 秒传。
// ReqID 为请求链路标识（HTTP 层注入 X-Request-ID），随日志输出用于串联整条链路。
type Input struct {
	Data      []byte
	FileName  string
	Ext       string
	Hash      string
	Version   string
	EnableCls bool
	Force     bool
	ReqID     string
}

// Prepared 已解码的识别输入；Done 必须调用以释放并发配额。
type Prepared struct {
	Options   Options
	Version   string
	Imgs      []*domainocr.Image
	TextPages []domainocr.TextPage
	Insight   domainocr.ImageInsight // 整图分析结果（未启用时零值；Rotation 已施加到 Imgs）
	File      *history.File
	ReqID     string // 请求链路标识，随日志输出
	once      sync.Once
	release   func()
}

// Done 释放并发配额（幂等）。
func (p *Prepared) Done() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		if p.release != nil {
			p.release()
		}
	})
}

// Outcome 单次识别结果。
type Outcome struct {
	TaskID string
	File   *history.File
	Record *history.Record
	Result *domainocr.Result
	Cached bool
}

// MaxFileBytes 单文件大小上限。
func (s *Service) MaxFileBytes() int64 {
	return int64(s.cfg.Storage.MaxFileSizeMB) << 20
}

// MaxBodyBytes multipart 请求体上限（含表单开销余量）。
func (s *Service) MaxBodyBytes() int64 { return s.MaxFileBytes() << 1 }

// Prepare 解析版本、读取输入、解码并登记文件记录。
func (s *Service) Prepare(ctx context.Context, in Input) (*Prepared, error) {
	version := in.Version
	if version == "" {
		version = "auto"
	}
	resolved, err := s.engine.Resolve(version)
	if err != nil {
		return nil, apperr.New(apperr.InvalidVersion, err.Error(), err)
	}

	var data []byte
	var fileRec *history.File
	ext := strings.ToLower(strings.TrimPrefix(in.Ext, "."))
	switch {
	case in.Data != nil:
		max := s.MaxFileBytes()
		if int64(len(in.Data)) > max {
			return nil, apperr.New(apperr.FileTooLarge,
				fmt.Sprintf("文件超过大小限制(%dMB)", s.cfg.Storage.MaxFileSizeMB), nil)
		}
		data = in.Data
	case in.Hash != "":
		f, ferr := s.files.GetFileByHash(in.Hash)
		if ferr != nil {
			return nil, apperr.New(apperr.HashMiss, "文件不存在或已删除", ferr)
		}
		data, ferr = s.storage.Read(f.FilePath)
		if ferr != nil {
			s.log.Warn("读取已存储图片失败", "error", ferr, "hash", in.Hash, "request_id", in.ReqID)
			return nil, apperr.New(apperr.FileRead, "", ferr)
		}
		fileRec = f
		ext = f.Format
	default:
		return nil, apperr.New(apperr.InputMissing, "缺少文件或 hash 参数", nil)
	}
	if len(data) == 0 {
		return nil, apperr.New(apperr.FileEmpty, "文件内容为空", nil)
	}

	select {
	case s.sem <- struct{}{}:
	default:
		return nil, apperr.New(apperr.Busy, "当前识别任务较多，请稍后重试", nil)
	}
	release := func() { <-s.sem }

	isPDF := ext == "pdf" || bytes.HasPrefix(data, []byte("%PDF-"))
	var imgs []*domainocr.Image
	var textPages []domainocr.TextPage
	format := ext
	if isPDF {
		format = "pdf"
		imgs, textPages, err = s.decoder.DecodePDFInput(data, s.cfg.Recognition.MaxImagePixels)
	} else {
		var img *domainocr.Image
		img, format, err = s.decoder.DecodeImage(data, s.cfg.Recognition.MaxImagePixels)
		if img != nil {
			imgs = []*domainocr.Image{img}
		}
	}
	if err != nil {
		release()
		s.log.Warn("文件解析失败", "error", err, "ext", ext, "size", len(data),
			"max_pixels", s.cfg.Recognition.MaxImagePixels, "request_id", in.ReqID)
		return nil, apperr.New(apperr.DecodeFailed, err.Error(), err)
	}

	if fileRec == nil {
		hash := hashBytes(data)
		path, serr := s.storage.Save(hash, data, format)
		if serr != nil {
			release()
			s.log.Error("图片保存失败", "error", serr, "hash", hash, "request_id", in.ReqID)
			return nil, apperr.New(apperr.SaveFailed, "", serr)
		}
		w, h := 0, 0
		if len(imgs) > 0 {
			w, h = imgs[0].Width, imgs[0].Height
		}
		name := filepath.Base(in.FileName)
		if name == "" || name == "." {
			name = "upload"
		}
		if exist, gerr := s.files.GetFileByHash(hash); gerr == nil && exist != nil {
			exist.FileName = name
			exist.Width, exist.Height = w, h
			exist.UpdatedAt = time.Now().Unix()
			if uerr := s.files.UpdateFile(exist); uerr != nil {
				release()
				s.log.Error("文件记录更新失败", "error", uerr, "hash", hash, "request_id", in.ReqID)
				return nil, apperr.New(apperr.SaveFailed, "", uerr)
			}
			fileRec = exist
		} else {
			fileRec = &history.File{
				FileHash: hash, FileName: name, FilePath: path,
				FileSize: int64(len(data)), Format: format, Width: w, Height: h,
			}
			if cerr := s.files.CreateFile(fileRec); cerr != nil {
				release()
				s.log.Error("文件记录保存失败", "error", cerr, "hash", hash, "request_id", in.ReqID)
				return nil, apperr.New(apperr.SaveFailed, "", cerr)
			}
		}
	}

	insight := s.analyzeUpright(imgs, len(textPages), in.ReqID)

	s.log.Debug("输入解码完成", "format", format, "img_pages", len(imgs),
		"text_pages", len(textPages), "size", len(data), "version", version, "request_id", in.ReqID)
	return &Prepared{
		Options: Options{Version: version, EnableCls: in.EnableCls, Force: in.Force},
		Version: resolved, Imgs: imgs, TextPages: textPages, Insight: insight, File: fileRec,
		ReqID: in.ReqID, release: release,
	}, nil
}

// analyzeUpright 单图输入时做整图分析（方向转正 + 清晰度）并就地将图转正。
// 多页 PDF / 文本型 PDF 跳过（逐页方向成本高，扫描件通常已摆正）；失败降级跳过。
func (s *Service) analyzeUpright(imgs []*domainocr.Image, textPageCount int, reqID string) domainocr.ImageInsight {
	if s.analyzer == nil || len(imgs) != 1 || textPageCount > 0 {
		return domainocr.ImageInsight{}
	}
	start := time.Now()
	in, err := s.analyzer.Analyze(imgs[0])
	if err != nil {
		s.log.Warn("整图分析失败（跳过转正/清晰度）", "error", err, "request_id", reqID)
		return domainocr.ImageInsight{}
	}
	s.log.Debug("整图分析完成", "rotation", in.Rotation, "clarity", in.Clarity,
		"cost_ms", time.Since(start).Milliseconds(), "request_id", reqID)
	if warn := s.cfg.OCR.ImageAnalysis.WarnThreshold(); warn > 0 && in.Clarity > 0 && in.Clarity < warn {
		s.log.Warn("图片清晰度偏低，识别结果可能受影响", "clarity", in.Clarity,
			"threshold", warn, "request_id", reqID)
	}
	if in.Rotation != 0 {
		imgs[0] = imgs[0].Rotate(in.Rotation) // 转正后检测框/行坐标均在转正空间
	}
	return in
}

// Recognize 同步识别（优先命中缓存）。
func (s *Service) Recognize(ctx context.Context, p *Prepared) (*Outcome, error) {
	if !p.Options.Force && s.cache != nil && s.cache.CacheEnabled() {
		if rec, err := s.records.FindCached(p.File.ID, p.Version, p.Options.EnableCls); err == nil && rec != nil {
			// 缓存命中由 http 层记 info（含 request_id），此处不再重复打点
			return &Outcome{TaskID: newTaskID(), File: p.File, Record: rec, Cached: true}, nil
		}
	}

	res, err := s.recognizeInput(p)
	if err != nil {
		s.log.Error("识别失败", "error", err, "file_id", p.File.ID, "version", p.Version, "request_id", p.ReqID)
		return nil, apperr.New(apperr.RecognizeFailed, "", err)
	}
	rec := s.persist(p, res, p.Options.EnableCls, false)
	return &Outcome{TaskID: newTaskID(), File: p.File, Record: rec, Result: res}, nil
}

// StreamSink 流式事件输出；任一方法返回 false 表示连接中断，停止识别。
type StreamSink interface {
	Start(taskID, version string, width, height, pages int) bool
	Page(page, width, height int) bool
	Line(tb domainocr.TextBox) bool
	Error(kind apperr.Kind, message string) bool
}

// Stream 流式识别，返回落库后的结果；连接中断时返回 nil, nil。
func (s *Service) Stream(ctx context.Context, p *Prepared, sink StreamSink) (*Outcome, error) {
	taskID := newTaskID()
	firstW, firstH := 0, 0
	if len(p.Imgs) > 0 {
		firstW, firstH = p.Imgs[0].Width, p.Imgs[0].Height
	}
	totalPages := len(p.Imgs)
	if totalPages == 0 {
		totalPages = len(p.TextPages)
	}
	if !sink.Start(taskID, p.Version, firstW, firstH, totalPages) {
		s.log.Warn("流式连接中断（start 阶段）", "task_id", taskID, "request_id", p.ReqID)
		return nil, nil
	}

	if len(p.TextPages) > 0 {
		total := textPDFResult(p.TextPages, p.Version)
		pageWH := map[int][2]int{}
		for _, pi := range total.Pages {
			pageWH[pi.Page] = [2]int{pi.Width, pi.Height}
		}
		lastPage := 0
		for _, tb := range total.Boxes {
			if tb.Page != lastPage {
				lastPage = tb.Page
				wh := pageWH[tb.Page]
				if !sink.Page(tb.Page, wh[0], wh[1]) {
					return nil, nil
				}
			}
			if !sink.Line(tb) {
				return nil, nil
			}
		}
		rec := s.persist(p, total, p.Options.EnableCls, false)
		s.log.Info("流式识别完成（文本型PDF）", "task_id", taskID, "file_id", p.File.ID,
			"record_id", rec.ID, "version", total.Version, "pages", len(p.TextPages), "lines", len(total.Boxes),
			"request_id", p.ReqID)
		return &Outcome{TaskID: taskID, File: p.File, Record: rec, Result: total}, nil
	}

	total := &domainocr.Result{Version: p.Version, Width: p.Imgs[0].Width, Height: p.Imgs[0].Height}
	texts := make([]string, 0, len(p.Imgs))
	for i, img := range p.Imgs {
		if len(p.Imgs) > 1 && !sink.Page(i+1, img.Width, img.Height) {
			s.log.Warn("流式连接中断（page 阶段）", "task_id", taskID, "page", i+1, "request_id", p.ReqID)
			return nil, nil
		}
		result, err := s.engine.StreamRecognize(img, p.Options.Version, p.Options.EnableCls,
			func(_ int, tb domainocr.TextBox) {
				if len(p.Imgs) > 1 {
					tb.Page = i + 1
				}
				sink.Line(tb)
			})
		if err != nil {
			s.log.Error("流式识别失败", "error", err, "page", i+1, "pages", len(p.Imgs), "version", p.Options.Version, "request_id", p.ReqID)
			sink.Error(apperr.RecognizeFailed, "识别失败，请稍后重试")
			return nil, apperr.New(apperr.RecognizeFailed, "", err)
		}
		if i == 0 {
			total.Version = result.Version
		}
		for j := range result.Boxes {
			if len(p.Imgs) > 1 {
				result.Boxes[j].Page = i + 1
			}
		}
		total.Boxes = append(total.Boxes, result.Boxes...)
		texts = append(texts, result.Text)
		total.CostMs += result.CostMs
		total.ClsUsed = result.ClsUsed
		total.Pages = append(total.Pages, domainocr.PageInfo{Page: i + 1, Width: result.Width, Height: result.Height})
	}
	total.Text = strings.Join(texts, "\n")
	total.Rotation = p.Insight.Rotation
	total.Clarity = p.Insight.Clarity
	rec := s.persist(p, total, p.Options.EnableCls, false)
	s.log.Info("流式识别完成", "task_id", taskID, "file_id", p.File.ID, "record_id", rec.ID,
		"version", total.Version, "pages", len(p.Imgs), "lines", len(total.Boxes), "cost_ms", total.CostMs,
		"request_id", p.ReqID)
	return &Outcome{TaskID: taskID, File: p.File, Record: rec, Result: total}, nil
}

// BatchItem 批量识别单项结果。
type BatchItem struct {
	FileID   uint                `json:"file_id"`
	FileName string              `json:"file_name"`
	RecordID uint                `json:"record_id,omitempty"`
	Version  string              `json:"version,omitempty"`
	Text     string              `json:"text,omitempty"`
	Lines    []domainocr.TextBox `json:"lines,omitempty"`
	NumLines int                 `json:"-"`
	Cached   bool                `json:"cached"`
	CostMs   int64               `json:"cost_ms"`
	Error    string              `json:"error,omitempty"`
}

// Batch 批量识别；版本非法时整体失败。reqID 为请求链路标识（逐文件失败日志携带）。
func (s *Service) Batch(ctx context.Context, ids []uint, opts Options, reqID string) ([]BatchItem, error) {
	version := opts.Version
	if version == "" {
		version = "auto"
	}
	resolved, err := s.engine.Resolve(version)
	if err != nil {
		return nil, apperr.New(apperr.InvalidVersion, err.Error(), err)
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		return nil, apperr.New(apperr.Busy, "当前识别任务较多，请稍后重试", nil)
	}

	out := make([]BatchItem, 0, len(ids))
	for _, id := range ids {
		item := BatchItem{FileID: id}
		f, err := s.files.GetFile(id)
		if err != nil {
			item.Error = "文件不存在"
			out = append(out, item)
			continue
		}
		item.FileName = f.FileName
		// 缓存命中优先于读取/解码，行为与迁移前一致
		if !opts.Force && s.cache != nil && s.cache.CacheEnabled() {
			if rec, cerr := s.records.FindCached(id, resolved, opts.EnableCls); cerr == nil && rec != nil {
				item.RecordID, item.Version, item.Text = rec.ID, rec.Version, rec.DisplayText()
				item.Lines = domainocr.UnmarshalBoxes(rec.BoxesJSON)
				item.NumLines, item.Cached = rec.NumBoxes, true
				out = append(out, item)
				continue
			}
		}
		data, err := s.storage.Read(f.FilePath)
		if err != nil {
			s.log.Warn("批量读取文件失败", "error", err, "file_id", id, "request_id", reqID)
			item.Error = "文件读取失败"
			out = append(out, item)
			continue
		}
		var imgs []*domainocr.Image
		var textPages []domainocr.TextPage
		if f.Format == "pdf" || bytes.HasPrefix(data, []byte("%PDF-")) {
			imgs, textPages, err = s.decoder.DecodePDFInput(data, s.cfg.Recognition.MaxImagePixels)
		} else {
			var img *domainocr.Image
			img, _, err = s.decoder.DecodeImage(data, s.cfg.Recognition.MaxImagePixels)
			if img != nil {
				imgs = []*domainocr.Image{img}
			}
		}
		if err != nil {
			s.log.Warn("批量文件解码失败", "error", err, "file_id", id,
				"format", f.Format, "request_id", reqID)
			item.Error = err.Error()
			out = append(out, item)
			continue
		}

		p := &Prepared{Options: Options{Version: version, EnableCls: opts.EnableCls}, Version: resolved,
			Imgs: imgs, TextPages: textPages, File: f, ReqID: reqID}
		p.Insight = s.analyzeUpright(p.Imgs, len(textPages), reqID)
		res, rerr := s.recognizeInput(p)
		if rerr != nil {
			s.log.Error("批量识别单个失败", "error", rerr, "file_id", id, "request_id", reqID)
			item.Error = "识别失败"
			out = append(out, item)
			continue
		}
		rec := s.persist(p, res, opts.EnableCls, false)
		item.RecordID, item.Version, item.Text = rec.ID, rec.Version, rec.FullText
		item.Lines, item.NumLines, item.CostMs = res.Boxes, len(res.Boxes), res.CostMs
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) recognizeInput(p *Prepared) (*domainocr.Result, error) {
	if len(p.TextPages) > 0 {
		return textPDFResult(p.TextPages, p.Version), nil
	}
	res, err := s.recognizeImgs(p.Imgs, p.Options.Version, p.Options.EnableCls)
	if err == nil {
		res.Rotation = p.Insight.Rotation
		res.Clarity = p.Insight.Clarity
	}
	return res, err
}

func (s *Service) recognizeImgs(imgs []*domainocr.Image, version string, enableCls bool) (*domainocr.Result, error) {
	if len(imgs) == 1 {
		return s.engine.Recognize(imgs[0], version, enableCls)
	}
	total := &domainocr.Result{Width: imgs[0].Width, Height: imgs[0].Height}
	texts := make([]string, 0, len(imgs))
	for i, img := range imgs {
		r, err := s.engine.Recognize(img, version, enableCls)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			total.Version = r.Version
		}
		for j := range r.Boxes {
			r.Boxes[j].Page = i + 1
		}
		total.Boxes = append(total.Boxes, r.Boxes...)
		texts = append(texts, r.Text)
		total.CostMs += r.CostMs
		total.ClsUsed = r.ClsUsed
		total.Pages = append(total.Pages, domainocr.PageInfo{Page: i + 1, Width: r.Width, Height: r.Height})
	}
	total.Text = strings.Join(texts, "\n")
	return total, nil
}

// persist 识别结果落库；失败不中断响应（客户端已拿到结果），仅记 error 便于补账排查。
func (s *Service) persist(p *Prepared, r *domainocr.Result, enableCls, cached bool) *history.Record {
	rec := &history.Record{
		FileID: p.File.ID, FileHash: p.File.FileHash, Version: r.Version,
		FullText: r.Text, BoxesJSON: domainocr.MarshalBoxes(r.Boxes),
		NumBoxes: len(r.Boxes), CostMs: r.CostMs, EnableCls: enableCls, Cached: cached,
		TextLayer: r.TextLayer, Rotation: r.Rotation, Clarity: r.Clarity,
	}
	if err := s.records.CreateRecord(rec); err != nil {
		s.log.Error("识别记录落库失败", "error", err, "file_id", p.File.ID, "request_id", p.ReqID)
	}
	return rec
}

// textPDFResult 文本型PDF结果：逐行构建，置信度固定 1.0。
func textPDFResult(pages []domainocr.TextPage, version string) *domainocr.Result {
	res := &domainocr.Result{CostMs: 1, TextLayer: true, Version: version}
	texts := make([]string, 0, len(pages))
	line := 0
	for pi, pg := range pages {
		if len(pg.Lines) == 0 {
			continue
		}
		res.Pages = append(res.Pages, domainocr.PageInfo{Page: pi + 1, Width: int(pg.W), Height: int(pg.H)})
		if pi == 0 {
			res.Width, res.Height = int(pg.W), int(pg.H)
		}
		var pt []string
		for _, l := range pg.Lines {
			box, bbox := textLineQuad(l, pg.H)
			res.Boxes = append(res.Boxes, domainocr.TextBox{
				Box: box, BBox: bbox, Text: l.Text, Score: 1.0, Line: line, Page: pi + 1, Size: l.Size,
			})
			line++
			pt = append(pt, l.Text)
		}
		texts = append(texts, strings.Join(pt, "\n"))
	}
	res.Text = strings.Join(texts, "\n")
	return res
}

func textLineQuad(l domainocr.TextLine, pageH float64) (box [4][2]float64, bbox [4]int) {
	w := l.Size * textWidthUnits(l.Text)
	if w < l.Size*0.8 {
		w = l.Size * 0.8
	}
	top := pageH - l.Y - l.Size*0.85
	bottom := pageH - l.Y + l.Size*0.25
	if bottom-top < l.Size*0.8 {
		bottom = top + l.Size*1.05
	}
	x2 := l.X + w
	box = [4][2]float64{{l.X, top}, {x2, top}, {x2, bottom}, {l.X, bottom}}
	bbox = [4]int{int(math.Floor(l.X)), int(math.Floor(top)), int(math.Ceil(x2)), int(math.Ceil(bottom))}
	return box, bbox
}

func textWidthUnits(s string) float64 {
	u := 0.0
	for _, r := range s {
		switch {
		case r >= 0x2E80 && r <= 0x9FFF, r >= 0x3000 && r <= 0x303F, r >= 0xFF00 && r <= 0xFFEF,
			r >= 0xAC00 && r <= 0xD7AF, r >= 0x3040 && r <= 0x31FF:
			u += 1.0
		case r == 'i', r == 'l', r == 'j', r == 't', r == 'f', r == 'I', r == '\'', r == '.', r == ',', r == ':', r == ';', r == '|':
			u += 0.3
		default:
			u += 0.52
		}
	}
	return u
}

func hashBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newTaskID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "task_" + time.Now().Format("20060102150405") + "_" + hex.EncodeToString(b)
}
