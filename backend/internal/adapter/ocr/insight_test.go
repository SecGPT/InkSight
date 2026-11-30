// Package ocr - insight_test.go 整图分析测试：Rotate 单测 + 真模型 I/O 契约集成测试。
// 集成测试需要 models/common/{orient,quality}.onnx（models/download_models.sh 下载），
// 模型缺失时自动跳过，不阻塞常规 go test（借鉴 mica-ai 的 Assumptions 跳过策略）。
package ocr

import (
	"image/color"
	"os"
	"testing"

	"inksight/backend/pkg/logger"
)

// solidImage 纯色测试图
func solidImage(w, h int, c color.RGBA) *Image {
	im := &Image{Width: w, Height: h, Data: make([]uint8, w*h*3)}
	for i := 0; i < w*h; i++ {
		im.Data[i*3], im.Data[i*3+1], im.Data[i*3+2] = c.R, c.G, c.B
	}
	return im
}

func TestImageRotate(t *testing.T) {
	// 2x3 红(0,0) 绿(1,0) / 蓝(0,1) 白(1,1) / 黄(0,2) 青(1,2)
	src := &Image{Width: 2, Height: 3, Data: []uint8{
		255, 0, 0, 0, 255, 0,
		0, 0, 255, 255, 255, 255,
		255, 255, 0, 0, 255, 255,
	}}
	px := func(im *Image, x, y int) [3]uint8 {
		i := (y*im.Width + x) * 3
		return [3]uint8{im.Data[i], im.Data[i+1], im.Data[i+2]}
	}
	eq := func(a, b [3]uint8) bool { return a == b }

	// 顺时针 90°：src(0,0)红 → dst 右上；src(0,2)黄 → dst 左上；宽高互换
	r90 := src.Rotate(90)
	if r90.Width != 3 || r90.Height != 2 {
		t.Fatalf("90°尺寸错误: %dx%d", r90.Width, r90.Height)
	}
	if !eq(px(r90, 2, 0), px(src, 0, 0)) || !eq(px(r90, 0, 0), px(src, 0, 2)) ||
		!eq(px(r90, 2, 1), px(src, 1, 0)) || !eq(px(r90, 0, 1), px(src, 1, 2)) {
		t.Fatalf("90°旋转映射错误")
	}
	// 180°：中心对称
	r180 := src.Rotate(180)
	if !eq(px(r180, 1, 2), px(src, 0, 0)) || !eq(px(r180, 0, 0), px(src, 1, 2)) {
		t.Fatalf("180°旋转映射错误")
	}
	// 顺时针 270°（逆时针 90°）：src(0,0)红 → dst 左下；src(1,2)青 → dst 右上
	r270 := src.Rotate(270)
	if r270.Width != 3 || r270.Height != 2 {
		t.Fatalf("270°尺寸错误: %dx%d", r270.Width, r270.Height)
	}
	if !eq(px(r270, 0, 1), px(src, 0, 0)) || !eq(px(r270, 2, 0), px(src, 1, 2)) {
		t.Fatalf("270°旋转映射错误")
	}
	// 0° 与非法角度返回原图
	if src.Rotate(0) != src || src.Rotate(45) != src {
		t.Fatalf("0°/非法角度应原样返回")
	}
	// 转正闭环：Rotate(uprightRotation(label)) 还原原图
	for _, label := range []int{0, 90, 180, 270} {
		back := src.Rotate(90).Rotate(uprightRotation(label))
		if label == 90 && !eq(px(back, 0, 0), px(src, 0, 0)) {
			t.Fatalf("转正闭环失败 label=%d", label)
		}
	}
}

func TestPulcPreprocessShape(t *testing.T) {
	img := solidImage(320, 200, color.RGBA{128, 64, 32, 255})
	tensor := pulcTensor(img)
	if len(tensor) != 3*pulcInputSize*pulcInputSize {
		t.Fatalf("张量长度错误: %d", len(tensor))
	}
	// 纯色图归一化后各通道应为常量 (v/255-mean)/std（RGB{128,64,32} 各自的像素值）
	plane := pulcInputSize * pulcInputSize
	px := [3]float64{128, 64, 32}
	for c := 0; c < 3; c++ {
		want := float32((px[c]/255.0 - pulcMean[c]) / pulcStd[c])
		if tensor[plane*c] != want {
			t.Fatalf("通道%d归一化值错误: %v want %v", c, tensor[plane*c], want)
		}
	}
	// 小于裁剪尺寸的图回落放大路径
	small := pulcTensor(solidImage(64, 32, color.RGBA{10, 20, 30, 255}))
	if len(small) != 3*pulcInputSize*pulcInputSize {
		t.Fatalf("小图张量长度错误: %d", len(small))
	}
}

// realDocImage 从历史存储找一张真实文档图（方向语义闭环测试用；找不到返回 nil）
func realDocImage() *Image {
	const dir = "../../../../.cache/storage/images"
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		data, err := os.ReadFile(dir + "/" + e.Name())
		if err != nil {
			continue
		}
		im, format, err := DecodeImage(data, 0)
		if err != nil || format == "pdf" {
			continue
		}
		if im.Width >= 400 && im.Height >= 400 {
			return im
		}
	}
	return nil
}

// TestInsightReal 真模型 I/O 契约回归：会话可加载、输出形状与 labels 一致；
// 有真实文档图时做方向语义闭环（旋转图 → 分析 → 按返回角度转正 → 复分析应得 rotation=0）。
func TestInsightReal(t *testing.T) {
	if os.Getenv("OCR_SKIP_REAL") != "" {
		t.Skip("skipped by OCR_SKIP_REAL")
	}
	_ = logger.InitLogger("", "info")
	modelsDir := "../../../../models"
	// 与 main 装配顺序一致：引擎/分析器共享 ORT 环境，先初始化
	if err := InitORT("", modelsDir, 4, 0, ""); err != nil {
		t.Fatalf("ORT环境初始化失败: %v", err)
	}
	a, err := NewImageAnalyzer(modelsDir, "", "")
	if err != nil {
		t.Fatalf("分析器初始化失败: %v", err)
	}
	if a == nil {
		t.Skip("整图分析模型缺失（models/common/orient.onnx / quality.onnx），跳过")
	}
	pa := a.(*pulcAnalyzer)

	// 契约：合成图跑通推理，输出角度合法、清晰度在 [0,1]（纯色图语义不可控，不断言具体值）
	img := solidImage(640, 480, color.RGBA{200, 200, 200, 255})
	in, err := pa.Analyze(img)
	if err != nil {
		t.Fatalf("合成图分析失败: %v", err)
	}
	if pa.orient != nil && (in.Rotation != 0 && in.Rotation != 90 && in.Rotation != 180 && in.Rotation != 270) {
		t.Fatalf("转正角度非法: %d", in.Rotation)
	}
	if pa.quality != nil && (in.Clarity < 0 || in.Clarity > 1) {
		t.Fatalf("清晰度超出 [0,1]: %v", in.Clarity)
	}

	// 方向语义闭环（真实文档图；标签语义 = 图像已被顺时针旋转的角度，见 insight.go）
	doc := realDocImage()
	if doc == nil {
		t.Skip("历史存储无真实文档图，跳过方向闭环")
	}
	in2, err := pa.Analyze(doc.Rotate(90))
	if err != nil {
		t.Fatalf("旋转图分析失败: %v", err)
	}
	up := doc.Rotate(90).Rotate(in2.Rotation)
	in3, err := pa.Analyze(up)
	if err != nil {
		t.Fatalf("转正图分析失败: %v", err)
	}
	if in3.Rotation != 0 {
		t.Errorf("转正闭环失败: 顺90 rotation=%d，转正后 rotation=%d", in2.Rotation, in3.Rotation)
	}
}
