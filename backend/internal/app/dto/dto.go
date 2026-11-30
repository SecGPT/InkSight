// Package dto HTTP 层数据传输对象（请求/响应 DTO，纯结构零业务逻辑）。
// 组装在 handler，序列化在响应写助手；字段与 docs/02 接口文档保持同步。
package dto

import (
	domainocr "inksight/backend/internal/domain/ocr"
)

// OCRResultData OCR 识别结果响应体（同步响应与 SSE done 事件共用）。
type OCRResultData struct {
	TaskID   string               `json:"task_id"`
	RecordID uint                 `json:"record_id"`
	FileID   uint                 `json:"file_id"`
	Version  string               `json:"version"`
	Width    int                  `json:"width"`
	Height   int                  `json:"height"`
	Pages    []domainocr.PageInfo `json:"pages,omitempty"`
	Text     string               `json:"text"`
	Lines    []domainocr.TextBox  `json:"lines"`
	CostTime float64              `json:"cost_time"`
	ClsUsed  bool                 `json:"cls_used"`
	Cached   bool                 `json:"cached"`
	TextPDF  bool                 `json:"text_pdf,omitempty"`
	// 整图分析（启用时才有值）：Width/Height/lines 坐标均为转正后空间，
	// 前端展示原图时需按 rotation 同向旋转画布
	Rotation int     `json:"rotation,omitempty"`
	Clarity  float64 `json:"clarity,omitempty"`
}

// BatchOCRRequest 批量识别请求体（POST /v1/inksight/ocr/batch）。
type BatchOCRRequest struct {
	FileIDs   []uint `json:"file_ids"`
	Version   string `json:"version"`
	EnableCls bool   `json:"enable_cls"`
	Force     bool   `json:"force"`
}

// BatchOCRItem 批量识别逐文件结果。
type BatchOCRItem struct {
	FileID   uint    `json:"file_id"`
	FileName string  `json:"file_name"`
	OK       bool    `json:"ok"`
	RecordID uint    `json:"record_id"`
	Version  string  `json:"version"`
	NumLines int     `json:"num_lines"`
	CostTime float64 `json:"cost_time"`
	Cached   bool    `json:"cached"`
	Error    string  `json:"error,omitempty"`
}

// IdsRequest 批量删除请求体（history/files batch-delete 共用）。
type IdsRequest struct {
	IDs []uint `json:"ids"`
}
