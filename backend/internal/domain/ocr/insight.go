// Package ocr - insight.go 整图分析端口与结果模型（识别前处理）。
// 实现位于 adapter/ocr（PULC 整图方向 + 清晰度模型），借鉴 mica-ai（Apache-2.0）
// classify 模块的 I/O 契约；功能未启用时应用层持有 nil 分析器，完全跳过。
package ocr

// ImageInsight 整图分析结果。Rotation/Clarity 均为零值时 JSON 省略（兼容旧前端）。
type ImageInsight struct {
	// Rotation 识别前对原图施加的顺时针转正角度 0/90/180/270（0 = 无需转正）
	Rotation int `json:"rotation,omitempty"`
	// Clarity 清晰度得分（P(clear) 0~1，越高越清晰）；未启用清晰度分析时为 0
	Clarity float64 `json:"clarity,omitempty"`
}

// ImageAnalyzer 整图分析端口：整图方向分类（0/90/180/270）+ 清晰度评估。
// 实现需保证并发安全（ONNX 会话线程安全）；单一模型缺失时对应分析返回零值。
type ImageAnalyzer interface {
	// Analyze 分析整图，返回转正角度与清晰度；失败仅影响本次结果，调用方降级跳过。
	Analyze(img *Image) (ImageInsight, error)
}
