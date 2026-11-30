// Package history 定义文件、识别记录与统计的领域模型及仓储端口。
package history

// File 上传的图片/文档（按 SHA256 去重，秒传与缓存的基础）。
type File struct {
	ID        uint   `json:"id"`
	FileHash  string `json:"file_hash"` // SHA256
	FileName  string `json:"file_name"`
	FilePath  string `json:"file_path"` // 相对项目根的存储路径
	FileSize  int64  `json:"file_size"`
	Format    string `json:"format"` // png/jpeg/bmp/webp/tiff/gif/pdf
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Remark    string `json:"remark"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Record 一次 OCR 识别的结果记录。
type Record struct {
	ID            uint    `json:"id"`
	FileID        uint    `json:"file_id"`
	FileHash      string  `json:"file_hash"`
	Version       string  `json:"version"` // v4/v5/v6
	FullText      string  `json:"full_text"`
	CorrectedText string  `json:"corrected_text"` // 人工修正文本（非空时前端优先展示）
	BoxesJSON     string  `json:"-"`              // 行级结果 JSON（text/score/box/bbox）
	NumBoxes      int     `json:"num_boxes"`
	CostMs        int64   `json:"cost_ms"`
	EnableCls     bool    `json:"enable_cls"`
	Cached        bool    `json:"cached"`
	TextLayer     bool    `json:"text_layer"` // 文本型PDF：结果来自文字层提取而非OCR
	Rotation      int     `json:"rotation"`   // 识别前整图转正角度 0/90/180/270（整图分析启用且转正时非 0）
	Clarity       float64 `json:"clarity"`    // 清晰度 P(clear) 0~1（整图分析启用时非 0）
	CreatedAt     int64   `json:"created_at"`
}

// DisplayText 人工修正优先。
func (r *Record) DisplayText() string {
	if r.CorrectedText != "" {
		return r.CorrectedText
	}
	return r.FullText
}

// DayCount 单日识别量。
type DayCount struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

// Stats 首页看板统计。
type Stats struct {
	FilesTotal    int64
	RecordsTotal  int64
	LinesTotal    int64
	TodayRecords  int64
	AvgCostMs     float64
	SevenDays     []DayCount
	RecentRecords []Record
}
