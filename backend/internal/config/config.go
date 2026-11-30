// Package config 加载并持有全局配置（config.json，标准库JSON解析，无外部依赖）
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

type Config struct {
	Server      ServerConfig      `json:"server"`
	Log         LogConfig         `json:"log"`
	Database    DatabaseConfig    `json:"database"`
	OCR         OCRConfig         `json:"ocr"`
	Recognition RecognitionConfig `json:"recognition"`
	Storage     StorageConfig     `json:"storage"`
	Limits      LimitsConfig      `json:"limits"`
	Features    FeaturesConfig    `json:"features"`
	Frontend    FrontendConfig    `json:"frontend"`
}

type ServerConfig struct {
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Mode                string `json:"mode"`
	ReadTimeoutSeconds  int    `json:"read_timeout_seconds"`
	WriteTimeoutSeconds int    `json:"write_timeout_seconds"`
}

type LogConfig struct {
	Level  string `json:"level"`
	File   string `json:"file"`
	Format string `json:"format"`
}

type DatabaseConfig struct {
	Type       string `json:"type"`
	SQLitePath string `json:"sqlite_path"`
}

type OCRConfig struct {
	Engine            string `json:"engine"`
	Device            string `json:"device"`
	NumThreads        int    `json:"num_threads"`
	InterOpThreads    int    `json:"inter_op_threads"`   // ORT inter-op 线程数，0 = ORT 默认（并行调度关闭）
	GraphOptimization string `json:"graph_optimization"` // 图优化级别：disable_all/basic/extended/all，空 = ORT 默认（all）
	ModelsDir         string `json:"models_dir"`
	DefaultVersion    string `json:"default_version"`
	OnnxLib           string `json:"onnx_lib"` // libonnxruntime.so 路径，空则按 libs/<平台-架构>/ → 系统库 顺序探测
	// IdleTTLSec 引擎空闲自动释放时限（秒）：*int 区分「未配置（缺省 300）」与「显式 0（常驻不释放）」，
	// 负值在 LoadConfig 拒绝。进程级生命周期策略。
	IdleTTLSec *int `json:"idle_ttl_sec,omitempty"`
	// ImageAnalysis 整图分析（识别前处理）：PULC 整图方向转正 + 清晰度评估
	ImageAnalysis ImageAnalysisConfig `json:"image_analysis"`
}

// ImageAnalysisConfig 整图分析配置。模型放 models/common/{orient,quality}.onnx 即生效
// （借鉴 mica-ai Apache-2.0 classify 模块的 PULC 契约）；单一模型缺失时对应分析自动跳过。
type ImageAnalysisConfig struct {
	// Enabled 总开关：未配置缺省 true（下载模型即用），显式 false 关闭
	Enabled *bool `json:"enabled,omitempty"`
	// OrientationModel 整图方向模型路径，空 = <models_dir>/common/orient.onnx
	OrientationModel string `json:"orientation_model"`
	// QualityModel 清晰度模型路径，空 = <models_dir>/common/quality.onnx
	QualityModel string `json:"quality_model"`
	// ClarityWarn clear 概率低于该值记 warn（日志与前端提示"图片可能模糊"）；
	// *int 风格区分「未配置（缺省 0.45）」与显式值，负值在 LoadConfig 拒绝
	ClarityWarn *float64 `json:"clarity_warn,omitempty"`
}

// IsEnabled 总开关：未配置视为 true
func (c ImageAnalysisConfig) IsEnabled() bool { return c.Enabled == nil || *c.Enabled }

// WarnThreshold 清晰度告警阈值：未配置缺省 0.45
func (c ImageAnalysisConfig) WarnThreshold() float64 {
	if c.ClarityWarn == nil {
		return 0.45
	}
	return *c.ClarityWarn
}

// IdleTTL 空闲释放时限（秒）：未配置缺省 300，显式 0 = 常驻不释放
func (c OCRConfig) IdleTTL() int {
	if c.IdleTTLSec == nil {
		return 300
	}
	return *c.IdleTTLSec
}

type RecognitionConfig struct {
	EnableCls       bool  `json:"enable_cls"`
	DetLimitSideLen int   `json:"det_limit_side_len"`
	MaxImagePixels  int64 `json:"max_image_pixels"`
}

type StorageConfig struct {
	ImageDir      string `json:"image_dir"`
	ResultDir     string `json:"result_dir"`
	TempDir       string `json:"temp_dir"`
	MaxFileSizeMB int    `json:"max_file_size_mb"`
	CleanupDays   int    `json:"cleanup_days"`
}

type LimitsConfig struct {
	MaxConcurrentTasks int `json:"max_concurrent_tasks"`
	DefaultPageSize    int `json:"default_page_size"`
	MaxPageSize        int `json:"max_page_size"`
}

type FeaturesConfig struct {
	EnableCache bool `json:"enable_cache"`
}

type FrontendConfig struct {
	Dir  string `json:"dir"`
	Port int    `json:"port"`
}

var (
	globalCfg *Config
	once      sync.Once
	mu        sync.Mutex
)

// LoadConfig 从指定路径加载配置（仅首个调用生效，后续调用可强制覆盖）
func LoadConfig(path string) error {
	mu.Lock()
	defer mu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}
	cfg := &Config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	if cfg.OCR.IdleTTLSec != nil && *cfg.OCR.IdleTTLSec < 0 {
		return fmt.Errorf("ocr.idle_ttl_sec 不能为负值（0 = 常驻不释放）")
	}
	if cfg.OCR.ImageAnalysis.ClarityWarn != nil && *cfg.OCR.ImageAnalysis.ClarityWarn < 0 {
		return fmt.Errorf("ocr.image_analysis.clarity_warn 不能为负值")
	}
	switch cfg.OCR.GraphOptimization {
	case "", "disable_all", "basic", "extended", "all":
	default:
		return fmt.Errorf("ocr.graph_optimization 无效值 %q（可选 disable_all/basic/extended/all）", cfg.OCR.GraphOptimization)
	}
	applyDefaults(cfg)
	globalCfg = cfg
	return nil
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8006
	}
	if cfg.Server.Mode == "" {
		cfg.Server.Mode = "release"
	}
	if cfg.Server.ReadTimeoutSeconds == 0 {
		cfg.Server.ReadTimeoutSeconds = 60
	}
	if cfg.Server.WriteTimeoutSeconds == 0 {
		cfg.Server.WriteTimeoutSeconds = 600
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Database.SQLitePath == "" {
		cfg.Database.SQLitePath = "./data/ocr.db"
	}
	if cfg.OCR.Engine == "" {
		cfg.OCR.Engine = "onnxruntime"
	}
	if cfg.OCR.NumThreads == 0 {
		cfg.OCR.NumThreads = 4
	}
	if cfg.OCR.ModelsDir == "" {
		cfg.OCR.ModelsDir = "./models"
	}
	if cfg.OCR.DefaultVersion == "" {
		cfg.OCR.DefaultVersion = "auto"
	}
	if cfg.Recognition.DetLimitSideLen == 0 {
		cfg.Recognition.DetLimitSideLen = 960
	}
	if cfg.Recognition.MaxImagePixels == 0 {
		cfg.Recognition.MaxImagePixels = 40000000
	}
	if cfg.Storage.ImageDir == "" {
		cfg.Storage.ImageDir = "./storage/images"
	}
	if cfg.Storage.ResultDir == "" {
		cfg.Storage.ResultDir = "./storage/results"
	}
	if cfg.Storage.TempDir == "" {
		cfg.Storage.TempDir = "./storage/temp"
	}
	if cfg.Storage.MaxFileSizeMB == 0 {
		cfg.Storage.MaxFileSizeMB = 20
	}
	if cfg.Limits.MaxConcurrentTasks == 0 {
		cfg.Limits.MaxConcurrentTasks = 4
	}
	if cfg.Limits.DefaultPageSize == 0 {
		cfg.Limits.DefaultPageSize = 15
	}
	if cfg.Limits.MaxPageSize == 0 {
		cfg.Limits.MaxPageSize = 100
	}
	if cfg.Frontend.Dir == "" {
		cfg.Frontend.Dir = "./build/web"
	}
	if cfg.Frontend.Port == 0 {
		cfg.Frontend.Port = 8007
	}
}

// GetConfig 获取全局配置单例（未加载时返回带默认值的配置）
func GetConfig() *Config {
	once.Do(func() {
		if globalCfg == nil {
			globalCfg = &Config{}
			applyDefaults(globalCfg)
		}
	})
	return globalCfg
}
