// Package ocr - util.go 引擎内部小工具与日志包装
package ocr

import (
	"errors"
	"os"

	"inksight/backend/pkg/logger"
)

// engLog 引擎模块日志器：输出自动带 [engine] 标签，
// 与 [api]/[http]/[main] 区分，定位推理侧问题时直接按模块过滤。
var engLog = logger.New("engine")

var errEmptyDict = errors.New("字典文件为空")

func readFileAll(path string) ([]byte, error) { return os.ReadFile(path) }

// 引擎内部统一日志入口（det/rec/cls 推理、模型加载、缓存等），
// 规则：加载就绪/降级=info，可恢复异常=warn，推理失败=error
func logInfo(msg string, args ...any)  { engLog.Info(msg, args...) }
func logWarn(msg string, args ...any)  { engLog.Warn(msg, args...) }
func logError(msg string, args ...any) { engLog.Error(msg, args...) }
