// Package ocr - engine.go 引擎工厂（真实 ONNX 引擎 / Mock 降级）。
package ocr

import (
	domainocr "inksight/backend/internal/domain/ocr"
)

// NewEngine 按名称构建引擎：onnxruntime（真实）/ mock（降级）。
// threads/interThreads/graphLevel 为 ORT 会话选项（全部会话统一应用）。
func NewEngine(engineName, modelsDir, onnxLib, defaultVersion string, threads, interThreads int, graphLevel string) (domainocr.Engine, error) {
	if engineName == "mock" {
		return &MockEngine{}, nil
	}
	return NewOnnxEngine(modelsDir, onnxLib, defaultVersion, threads, interThreads, graphLevel)
}
