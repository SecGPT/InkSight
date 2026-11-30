// 会意 InkSight 后端入口：本地 OCR 服务（PP-OCR v4/v5/v6 + ONNX Runtime + SQLite）。
// 启动流程：配置 → 日志 → 仓储/存储 → OCR 引擎（失败降级 Mock） → 应用服务装配 → HTTP → 优雅关闭。
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"inksight/backend/internal/adapter/ocr"
	"inksight/backend/internal/adapter/persistence"
	"inksight/backend/internal/adapter/storage"
	api "inksight/backend/internal/app/api"
	appdashboard "inksight/backend/internal/application/dashboard"
	apphistory "inksight/backend/internal/application/history"
	appocr "inksight/backend/internal/application/ocr"
	appsettings "inksight/backend/internal/application/settings"
	appsystem "inksight/backend/internal/application/system"
	"inksight/backend/internal/config"
	"inksight/backend/pkg/logger"
	"inksight/backend/pkg/mallopt"
	"inksight/backend/pkg/version"

	domainocr "inksight/backend/internal/domain/ocr"
)

func main() {
	configPath := flag.String("config", "./configs/config.json", "配置文件路径")
	showVersion := flag.Bool("version", false, "打印版本号")
	flag.BoolVar(showVersion, "v", false, "打印版本号（--version 简写）")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Block())
		return
	}

	if err := config.LoadConfig(*configPath); err != nil {
		fmt.Printf("[FATAL] 加载配置失败: %v\n", err)
		os.Exit(1)
	}
	cfg := config.GetConfig()

	if err := logger.InitLogger(cfg.Log.File, cfg.Log.Level); err != nil {
		fmt.Printf("[FATAL] 初始化日志失败: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()
	mainLog := logger.New("main")

	// 内存归还策略：钉 glibc malloc 两阈值（>128KB 分配走 mmap、free 即 munmap），
	// 早于一切 native 大块分配（onnxruntime 会话）；env 已显式设置的项跳过（运维逃生口）
	if trimSet, mmapSet := mallopt.Apply(); trimSet || mmapSet {
		mainLog.Info("glibc malloc 归还策略已应用",
			"trim_threshold", trimSet, "mmap_threshold", mmapSet,
			"hint", "false 项由 MALLOC_* env 接管")
	}

	mainLog.Info("OCR服务启动", "version", version.Version, "commit", version.Commit,
		"branch", version.Branch, "build_time", version.BuildTime, "config", *configPath)
	mainLog.Info("服务配置", "addr", fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		"mode", cfg.Server.Mode, "threads", cfg.OCR.NumThreads,
		"models_dir", cfg.OCR.ModelsDir, "db", cfg.Database.SQLitePath)

	store, err := persistence.NewSQLite(cfg.Database.SQLitePath)
	if err != nil {
		logger.Fatal("初始化数据库失败", "error", err, "path", cfg.Database.SQLitePath)
	}
	mainLog.Info("数据库就绪", "path", cfg.Database.SQLitePath)

	fileStore, err := storage.New(cfg.Storage.ImageDir)
	if err != nil {
		logger.Fatal("初始化存储目录失败", "error", err, "dir", cfg.Storage.ImageDir)
	}
	for _, d := range []string{cfg.Storage.ResultDir, cfg.Storage.TempDir} {
		_ = os.MkdirAll(d, 0755)
	}

	firstEngine, engineName, err := newEngine(cfg)
	if err != nil {
		logger.Fatal("OCR引擎初始化失败", "error", err)
	}
	// 整图分析（识别前处理）：方向转正 + 清晰度（PULC 模型，models/common/）。
	// 未启用（配置关闭/模型缺失/加载失败）时 analyzer 为 nil，识别行为与旧版一致。
	var analyzer domainocr.ImageAnalyzer
	if cfg.OCR.ImageAnalysis.IsEnabled() && engineName == cfg.OCR.Engine {
		a, aerr := ocr.NewImageAnalyzer(cfg.OCR.ModelsDir,
			cfg.OCR.ImageAnalysis.OrientationModel, cfg.OCR.ImageAnalysis.QualityModel)
		switch {
		case aerr != nil:
			mainLog.Warn("整图分析初始化失败（已跳过，识别不受影响）", "error", aerr)
		case a == nil:
			mainLog.Info("整图分析未启用（模型缺失）",
				"hint", "bash models/download_models.sh 下载 PULC 模型（orient/quality）")
		default:
			analyzer = a
			mainLog.Info("整图分析已启用（方向转正+清晰度）",
				"clarity_warn", cfg.OCR.ImageAnalysis.WarnThreshold())
		}
	}
	// 空闲自动释放：空闲 ocr.idle_ttl_sec 后释放全部模型会话，下一请求懒重建
	// （0=常驻不释放）。
	engine := ocr.WithIdleRelease(firstEngine, func() (domainocr.Engine, error) {
		e, _, rerr := newEngine(cfg)
		return e, rerr
	}, time.Duration(cfg.OCR.IdleTTL())*time.Second)
	defer engine.Close()

	settingsSvc := appsettings.New(store, engine, cfg, logger.New("api"))
	settingsSvc.Restore()
	decoder := ocr.NewDecoder()

	services := api.Services{
		OCR:       appocr.New(engine, analyzer, decoder, store, store, fileStore, cfg, settingsSvc, logger.New("api")),
		History:   apphistory.New(store, store, fileStore, decoder, cfg, logger.New("api")),
		Settings:  settingsSvc,
		System:    appsystem.New(engine, cfg, settingsSvc),
		Dashboard: appdashboard.New(store, store, engine, cfg, settingsSvc),
	}
	r := api.NewRouter(services, cfg)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
	}
	go func() {
		mainLog.Info("HTTP服务监听中", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("服务启动失败", "error", err, "addr", addr)
		}
	}()

	mainLog.Info("服务启动完成",
		"api", fmt.Sprintf("http://%s:%d", hostOf(cfg.Server.Host), cfg.Server.Port),
		"frontend", fmt.Sprintf("http://%s:%d", hostOf(cfg.Server.Host), cfg.Frontend.Port),
		"engine", engineName, "versions", fmt.Sprintf("%v", engine.AvailableVersions()))

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	mainLog.Info("收到退出信号，正在关闭服务...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		mainLog.Error("关闭超时（存在未完成请求被强制断开）", "error", err)
	}
	mainLog.Info("服务已退出")
}

// newEngine 构建 OCR 引擎，失败时降级 Mock（服务仍可用，识别结果为模拟数据）。
// 返回 (引擎, 引擎名, 错误)；引擎名用于启动日志。空闲释放后的懒重建复用本工厂，
// 降级语义与首次启动一致（真实引擎失败 → Mock 兜底并 Warn）。
func newEngine(cfg *config.Config) (domainocr.Engine, string, error) {
	mainLog := logger.New("main")
	engine, err := ocr.NewEngine(cfg.OCR.Engine, cfg.OCR.ModelsDir, cfg.OCR.OnnxLib,
		cfg.OCR.DefaultVersion, cfg.OCR.NumThreads, cfg.OCR.InterOpThreads, cfg.OCR.GraphOptimization)
	if err == nil {
		return engine, cfg.OCR.Engine, nil
	}
	mainLog.Warn("真实引擎初始化失败，降级为Mock引擎（识别结果为模拟数据）",
		"error", err, "hint", "请运行 models/download_models.sh 下载模型")
	engine, err = ocr.NewEngine("mock", cfg.OCR.ModelsDir, cfg.OCR.OnnxLib,
		cfg.OCR.DefaultVersion, cfg.OCR.NumThreads, cfg.OCR.InterOpThreads, cfg.OCR.GraphOptimization)
	if err != nil {
		return nil, "", err
	}
	return engine, "mock（降级）", nil
}

func hostOf(h string) string {
	if h == "0.0.0.0" || h == "" {
		return "localhost"
	}
	return h
}
