// Package ocr - mock.go 模型缺失时的降级引擎（返回模拟数据，保证服务可用）。
package ocr

import (
	"fmt"
	"time"
)

// MockEngine 模拟引擎。
type MockEngine struct{}

func (m *MockEngine) Name() string { return "mock" }

func (m *MockEngine) Recognize(img *Image, version string, enableCls bool) (*Result, error) {
	return m.StreamRecognize(img, version, enableCls, nil)
}

func (m *MockEngine) StreamRecognize(img *Image, _ string, _ bool, onLine func(int, TextBox)) (*Result, error) {
	start := time.Now()
	midX, midY := float64(img.Width)/2, float64(img.Height)/2
	boxes := []TextBox{
		{
			Box:   [4][2]float64{{midX - 120, midY - 40}, {midX + 120, midY - 40}, {midX + 120, midY}, {midX - 120, midY}},
			BBox:  [4]int{int(midX - 120), int(midY - 40), int(midX + 120), int(midY)},
			Text:  "【Mock引擎】未加载到可用模型",
			Score: 0.99, Line: 0,
		},
		{
			Box:   [4][2]float64{{midX - 120, midY + 10}, {midX + 120, midY + 10}, {midX + 120, midY + 50}, {midX - 120, midY + 50}},
			BBox:  [4]int{int(midX - 120), int(midY + 10), int(midX + 120), int(midY + 50)},
			Text:  "请运行 models/download_models.sh 下载 PP-OCR 模型",
			Score: 0.98, Line: 1,
		},
	}
	for i, tb := range boxes {
		if onLine != nil {
			onLine(i, tb)
		}
	}
	return &Result{
		Version: "mock", Width: img.Width, Height: img.Height,
		Text:  "【Mock引擎】未加载到可用模型\n请运行 models/download_models.sh 下载 PP-OCR 模型",
		Boxes: boxes, CostMs: time.Since(start).Milliseconds(),
	}, nil
}

func (m *MockEngine) AvailableVersions() []VersionInfo {
	return []VersionInfo{{Version: "mock", Ready: true, Note: "降级模式，返回模拟数据"}}
}

func (m *MockEngine) Resolve(version string) (string, error) {
	if version == "auto" || version == "" || version == "mock" {
		return "mock", nil
	}
	return "", fmt.Errorf("Mock引擎不支持版本 %s", version)
}

func (m *MockEngine) Close() {}
