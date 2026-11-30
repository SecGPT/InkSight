package history

// FileFilter 文件列表列筛选（前端表头筛选行按列过滤，字段与列顺序对应）。
// 数值列（Size）支持 ">10"、">=10"、"<10"、"<=10"、"10"，可带 B/KB/MB/GB 单位。
type FileFilter struct {
	Keyword string // 通用关键字：文件名 / hash / 备注 OR（兼容旧口径）
	Name    string // 文件名 LIKE
	Start   string // 上传时间范围起（YYYY-MM-DD，含当日）
	End     string // 上传时间范围止（YYYY-MM-DD，含当日）
	Format  string // 格式精确匹配（枚举下拉）
	Dims    string // 尺寸：对 "宽×高" 子串匹配（如 "1024"）
	Size    string // 大小比较表达式（如 ">=1MB"、"500KB"）
	Remark  string // 备注 LIKE
}

// RecordFilter 识别记录列表列筛选。
type RecordFilter struct {
	Keyword  string // 文本预览：full_text / corrected_text LIKE
	FileID   uint   // 按文件过滤（文件关联抽屉）
	Start    string // 时间范围起（YYYY-MM-DD，含当日，本地时区）
	End      string // 时间范围止（YYYY-MM-DD，含当日）
	FileName string // 文件名 LIKE（先查文件 ID 再 file_id IN）
	Version  string // 版本精确匹配（枚举下拉 v4/v5/v6/mock）
	Lines    string // 行数比较表达式（如 ">=10"）
	Cost     string // 耗时比较表达式（秒，如 ">0.5"）
}

// FileRepository 文件聚合仓储端口。
type FileRepository interface {
	GetFile(id uint) (*File, error)
	GetFileByHash(hash string) (*File, error)
	CreateFile(f *File) error
	UpdateFile(f *File) error
	ListFiles(f FileFilter, offset, limit int) ([]File, int64, error)
	DeleteFile(id uint) error
}

// RecordRepository 识别记录仓储端口。
type RecordRepository interface {
	GetRecord(id uint) (*Record, error)
	ListRecords(f RecordFilter, offset, limit int) ([]Record, int64, error)
	CreateRecord(r *Record) error
	UpdateRecord(r *Record) error
	FindCached(fileID uint, version string, enableCls bool) (*Record, error)
	DeleteRecords(ids []uint) (int64, error)
	DeleteRecordsByFile(fileID uint) error
}

// StatsRepository 看板聚合查询端口。
type StatsRepository interface {
	Stats() (Stats, error)
}

// FileStorage 文件字节存储端口（按 hash 去重落盘）。
type FileStorage interface {
	Save(hash string, data []byte, ext string) (string, error)
	Read(path string) ([]byte, error)
	Delete(path string) error
}
