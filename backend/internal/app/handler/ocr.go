// Package handler - ocr.go OCR 同步/流式/批量接口。
package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"inksight/backend/internal/app/dto"
	"inksight/backend/internal/application/apperr"
	appocr "inksight/backend/internal/application/ocr"
	domainocr "inksight/backend/internal/domain/ocr"
	"inksight/backend/internal/schema"
)

// OCRHandler OCR 接口组。
type OCRHandler struct {
	svc *appocr.Service
	log *slog.Logger
}

// NewOCRHandler 创建 OCR 接口组。
func NewOCRHandler(svc *appocr.Service, log *slog.Logger) *OCRHandler {
	return &OCRHandler{svc: svc, log: log}
}

func options(c *gin.Context) appocr.Options {
	v := c.PostForm("version")
	if v == "" {
		v = "auto"
	}
	return appocr.Options{
		Version:   v,
		EnableCls: c.PostForm("enable_cls") == "1" || c.PostForm("enable_cls") == "true",
		Force:     c.PostForm("force") == "1" || c.PostForm("force") == "true",
	}
}

func (h *OCRHandler) prepare(c *gin.Context) (*appocr.Prepared, error) {
	opts := options(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.svc.MaxBodyBytes())
	in := appocr.Input{Hash: c.PostForm("hash")}
	fh, err := c.FormFile("file")
	switch {
	case err == nil:
		if fh.Size > h.svc.MaxFileBytes() {
			return nil, apperr.New(apperr.FileTooLarge,
				fmt.Sprintf("文件超过大小限制(%dMB)", h.svc.MaxFileBytes()>>20), nil)
		}
		f, ferr := fh.Open()
		if ferr != nil {
			return nil, apperr.New(apperr.FileRead, "", ferr)
		}
		defer f.Close()
		in.Data, ferr = io.ReadAll(f)
		if ferr != nil {
			return nil, apperr.New(apperr.FileRead, "", ferr)
		}
		in.FileName = filepath.Base(fh.Filename)
		in.Ext = strings.TrimPrefix(filepath.Ext(fh.Filename), ".")
	case in.Hash != "":
	default:
		return nil, apperr.New(apperr.InputMissing, "", err)
	}
	in.Version, in.EnableCls, in.Force = opts.Version, opts.EnableCls, opts.Force
	in.ReqID = c.GetString("request_id")
	return h.svc.Prepare(c.Request.Context(), in)
}

// HandleOCR POST /v1/inksight/ocr
func (h *OCRHandler) HandleOCR(c *gin.Context) {
	p, err := h.prepare(c)
	if err != nil {
		FailApp(c, err, schema.ErrInvalidParam)
		return
	}
	defer p.Done()

	out, err := h.svc.Recognize(c.Request.Context(), p)
	if err != nil {
		FailApp(c, err, schema.ErrOCRFailed) // 失败细节已由 application 层记录（含 request_id）
		return
	}

	if out.Cached {
		rec := out.Record
		h.log.Info("识别完成（缓存命中）", "request_id", c.GetString("request_id"),
			"file_id", out.File.ID, "record_id", rec.ID, "version", rec.Version)
		OK(c, "识别成功（缓存）", dto.OCRResultData{
			TaskID: out.TaskID, RecordID: rec.ID, FileID: out.File.ID, Version: rec.Version,
			Width: out.File.Width, Height: out.File.Height,
			Text: rec.DisplayText(), Lines: domainocr.UnmarshalBoxes(rec.BoxesJSON),
			ClsUsed: rec.EnableCls, Cached: true, TextPDF: rec.TextLayer,
			Rotation: rec.Rotation, Clarity: rec.Clarity,
		})
		return
	}

	res := out.Result
	w, hgt := res.Width, res.Height
	if w == 0 {
		w, hgt = out.File.Width, out.File.Height
	}
	h.log.Info("识别完成", "request_id", c.GetString("request_id"),
		"file_id", out.File.ID, "record_id", out.Record.ID, "version", res.Version,
		"pages", len(res.Pages), "lines", len(res.Boxes), "cost_ms", res.CostMs, "cls", res.ClsUsed)
	OK(c, "识别成功", dto.OCRResultData{
		TaskID: out.TaskID, RecordID: out.Record.ID, FileID: out.File.ID, Version: res.Version,
		Width: w, Height: hgt, Pages: res.Pages, Text: res.Text, Lines: res.Boxes,
		CostTime: float64(res.CostMs) / 1000.0, ClsUsed: res.ClsUsed, TextPDF: res.TextLayer,
		Rotation: res.Rotation, Clarity: res.Clarity,
	})
}

type sseSink struct {
	c       *gin.Context
	flusher http.Flusher
	errored bool
}

func (s *sseSink) write(event string, payload any) bool {
	data, _ := json.Marshal(payload)
	if _, err := fmt.Fprintf(s.c.Writer, "event: %s\ndata: %s\n\n", event, data); err != nil {
		return false
	}
	s.flusher.Flush()
	return true
}

func (s *sseSink) Start(taskID, version string, width, height, pages int) bool {
	return s.write("start", gin.H{
		"task_id": taskID, "version": version, "width": width, "height": height, "pages": pages,
	})
}

func (s *sseSink) Page(page, width, height int) bool {
	return s.write("page", gin.H{"page": page, "width": width, "height": height})
}

func (s *sseSink) Line(tb domainocr.TextBox) bool { return s.write("line", tb) }

func (s *sseSink) Error(kind apperr.Kind, message string) bool {
	s.errored = true
	code := schema.CodeOCRFailed
	if kind == apperr.Busy {
		code = schema.CodeOCRBusy
	}
	return s.write("error", gin.H{"code": code, "message": message})
}

// HandleOCRStream POST /v1/inksight/ocr/stream
func (h *OCRHandler) HandleOCRStream(c *gin.Context) {
	p, err := h.prepare(c)
	if err != nil {
		FailApp(c, err, schema.ErrInvalidParam)
		return
	}
	defer p.Done()

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		FailBiz(c, schema.ErrOCRStreamFail)
		return
	}
	sink := &sseSink{c: c, flusher: flusher}

	out, err := h.svc.Stream(c.Request.Context(), p, sink)
	if err != nil {
		if !sink.errored { // 失败细节已由 application 层记录（含 request_id）
			sink.Error(apperr.RecognizeFailed, "识别失败，请稍后重试")
		}
		return
	}
	if out == nil {
		return
	}
	res := out.Result
	w, hgt := res.Width, res.Height
	if w == 0 {
		w, hgt = out.File.Width, out.File.Height
	}
	sink.write("done", dto.OCRResultData{
		TaskID: out.TaskID, RecordID: out.Record.ID, FileID: out.File.ID, Version: res.Version,
		Width: w, Height: hgt, Pages: res.Pages, Text: res.Text, Lines: res.Boxes,
		CostTime: float64(res.CostMs) / 1000.0, ClsUsed: res.ClsUsed, TextPDF: res.TextLayer,
		Rotation: res.Rotation, Clarity: res.Clarity,
	})
}

// HandleBatchOCR POST /v1/inksight/ocr/batch
func (h *OCRHandler) HandleBatchOCR(c *gin.Context) {
	var req dto.BatchOCRRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.FileIDs) == 0 {
		FailBiz(c, schema.ErrInvalidParam, "file_ids 不能为空")
		return
	}
	if len(req.FileIDs) > 100 {
		FailBiz(c, schema.ErrInvalidParam, "单次最多批量识别 100 个文件")
		return
	}
	if req.Version == "" {
		req.Version = "auto"
	}
	start := time.Now()
	items, err := h.svc.Batch(c.Request.Context(), req.FileIDs,
		appocr.Options{Version: req.Version, EnableCls: req.EnableCls, Force: req.Force},
		c.GetString("request_id"))
	if err != nil {
		FailApp(c, err, schema.ErrOCRFailed)
		return
	}
	out := make([]dto.BatchOCRItem, 0, len(items))
	okCount := 0
	for _, it := range items {
		o := dto.BatchOCRItem{
			FileID: it.FileID, FileName: it.FileName, OK: it.Error == "",
			RecordID: it.RecordID, Version: it.Version,
			NumLines: it.NumLines, CostTime: float64(it.CostMs) / 1000.0,
			Cached: it.Cached, Error: it.Error,
		}
		if o.OK {
			okCount++
		}
		out = append(out, o)
	}
	h.log.Info("批量识别完成", "request_id", c.GetString("request_id"),
		"total", len(out), "ok", okCount, "fail", len(out)-okCount,
		"cost_ms", time.Since(start).Milliseconds())
	OK(c, "批量识别完成", gin.H{"list": out, "ok": okCount, "fail": len(out) - okCount})
}
