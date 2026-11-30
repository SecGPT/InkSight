// Package ocr 定义 OCR 限界上下文的核心模型与端口。
// 本包不依赖框架、数据库、HTTP 或具体推理实现，可独立单测。
package ocr

// SupportedFormats 支持的输入格式（图片解码注册 + PDF 文档）。
var SupportedFormats = []string{"png", "jpg", "jpeg", "bmp", "webp", "tif", "tiff", "gif", "pdf"}

// Image 统一的内存图像表示：RGB、HWC、8bit。
type Image struct {
	Width, Height int
	Data          []uint8 // len = Width*Height*3
}

// TextBox 单个文本行结果。
type TextBox struct {
	Box   [4][2]float64 `json:"box"`  // 检测四边形，原图坐标，TL/TR/BR/BL
	BBox  [4]int        `json:"bbox"` // 外接矩形 [x1,y1,x2,y2]
	Text  string        `json:"text"`
	Score float64       `json:"score"`          // 识别置信度0-1
	Line  int           `json:"line"`           // 阅读顺序行号
	Page  int           `json:"page,omitempty"` // 所在页码（PDF多页时1-based，单图省略）
	Size  float64       `json:"size,omitempty"` // 字号（文本型PDF行；OCR行为0）
}

// PageInfo 多页文档（PDF）的单页尺寸信息。
type PageInfo struct {
	Page   int `json:"page"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Result 一次识别的完整结果。
type Result struct {
	Version   string     `json:"version"`
	Width     int        `json:"width"`
	Height    int        `json:"height"`
	Text      string     `json:"text"`
	Boxes     []TextBox  `json:"boxes"`
	CostMs    int64      `json:"cost_ms"`
	ClsUsed   bool       `json:"cls_used"`
	Pages     []PageInfo `json:"pages,omitempty"`      // 多页文档时的逐页尺寸
	TextLayer bool       `json:"text_layer,omitempty"` // 文本型PDF：结果来自文字层提取而非OCR
	Rotation  int        `json:"rotation,omitempty"`   // 识别前整图转正角度（整图分析启用时）
	Clarity   float64    `json:"clarity,omitempty"`    // 清晰度 P(clear) 0~1（整图分析启用时）
}

// VersionInfo 模型版本状态（system-info 展示用）。
type VersionInfo struct {
	Version  string `json:"version"`
	Ready    bool   `json:"ready"`
	Note     string `json:"note"`
	ClsReady bool   `json:"cls_ready"`
	DictSize int    `json:"dict_size"`
}

// TextLine 文本型 PDF 的物理行（PDF 坐标系，左下原点）。
type TextLine struct {
	Text string
	X    float64
	Y    float64
	Size float64
}

// TextPage 文本型 PDF 的逐页文本行。
type TextPage struct {
	W     float64
	H     float64
	Lines []TextLine
}
