package ocr

import (
	"os"
	"testing"

	"inksight/backend/pkg/logger"
)

// 真实模型端到端识别测试：需要 models/ 下存在模型（开发/联调时手动运行）
// go test ./backend/internal/adapter/ocr/ -run TestRecognizeReal -v -timeout 5m
func TestRecognizeReal(t *testing.T) {
	if os.Getenv("OCR_SKIP_REAL") != "" {
		t.Skip("skipped by OCR_SKIP_REAL")
	}
	_ = logger.InitLogger("", "info")

	for _, imgPath := range []string{"/tmp/ocr_test/11.jpg"} {
		data, err := os.ReadFile(imgPath)
		if err != nil {
			t.Skipf("测试图不存在: %v", err)
		}
		img, format, err := DecodeImage(data, 0)
		if err != nil {
			t.Fatalf("解码失败: %v", err)
		}
		t.Logf("图片 %s %s %dx%d", imgPath, format, img.Width, img.Height)

		e, err := NewOnnxEngine("../../../../models", "", "auto", 4, 0, "")
		if err != nil {
			t.Fatalf("引擎初始化失败: %v", err)
		}
		defer e.Close()

		for _, v := range []string{"v4", "v5", "v6"} {
			res, err := e.Recognize(img, v, false)
			if err != nil {
				t.Errorf("%s 识别失败: %v", v, err)
				continue
			}
			t.Logf("== %s (%dms, %d行) ==", res.Version, res.CostMs, len(res.Boxes))
			t.Logf("全文:\n%s", res.Text)
			for i, b := range res.Boxes {
				if i < 5 {
					t.Logf("  行%d score=%.3f bbox=%v text=%q", i, b.Score, b.BBox, b.Text)
				}
			}
		}
	}
}
