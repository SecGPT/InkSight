// Package ocr 是 OCR 领域端口的具体实现（ONNX Runtime / PDF / 图像处理）。
// 领域模型与端口定义在 internal/domain/ocr，本包通过别名复用，保持实现代码简洁。
package ocr

import domainocr "inksight/backend/internal/domain/ocr"

type (
	Image       = domainocr.Image
	TextBox     = domainocr.TextBox
	PageInfo    = domainocr.PageInfo
	Result      = domainocr.Result
	VersionInfo = domainocr.VersionInfo
	TextLine    = domainocr.TextLine
	TextPage    = domainocr.TextPage
	Engine      = domainocr.Engine
)

// SupportedFormats 与领域层保持一致（只读使用）。
var SupportedFormats = domainocr.SupportedFormats
