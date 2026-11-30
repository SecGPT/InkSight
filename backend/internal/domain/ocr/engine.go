package ocr

// Engine 是 OCR 推理端口，由 infrastructure/ocr 提供具体实现。
type Engine interface {
	Name() string
	// Recognize 识别整图。version 为 "auto"/"v4"/"v5"/"v6"（不可用时返回错误）。
	Recognize(img *Image, version string, enableCls bool) (*Result, error)
	// StreamRecognize 逐行回调识别结果（SSE 流式用；nil 回调表示同步）。
	StreamRecognize(img *Image, version string, enableCls bool, onLine func(index int, tb TextBox)) (*Result, error)
	AvailableVersions() []VersionInfo
	Resolve(version string) (string, error)
	Close()
}

// Decoder 是输入解码端口：图片/PDF 字节 → 内存图像或文本页。
// 具体实现位于 infrastructure/ocr，应用层只依赖本接口。
type Decoder interface {
	DecodeImage(data []byte, maxPixels int64) (*Image, string, error)
	DecodePDFInput(data []byte, maxPixels int64) (imgs []*Image, textPages []TextPage, err error)
	ExtractPDFPages(data []byte, maxPixels int64) ([]*Image, []string, error)
	ImageToPNG(img *Image) ([]byte, error)
}
