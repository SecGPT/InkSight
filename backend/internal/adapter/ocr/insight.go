// Package ocr - insight.go 整图分析（PULC）：整图方向分类（0/90/180/270）与清晰度评估（clear/blur）。
//
// 模型经 paddle2onnx 转换（PaddleClas PULC，Apache-2.0），借鉴 mica-ai（Apache-2.0）
// classify 模块实测的 I/O 契约：
//   - 输入 x：[1,3,224,224] float32，RGB，短边 256 等比缩放 → 中心裁剪 224×224
//     → ImageNet 归一化（mean 0.485/0.456/0.406，std 0.229/0.224/0.225）
//   - 输出：[1,classes] float32，已内置 softmax（禁止再对结果做 softmax）
//
// 类别语义来自随模型分发的 labels 文件（行序即类别索引），不凭输出维度猜测：
//   - orient_labels.txt: 0/90/180/270（图像被顺时针旋转的角度）
//   - quality_labels.txt: clear/blur
//
// labels 文件缺失时回落内置默认（与随库模型一致）。
package ocr

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	ort "github.com/yalue/onnxruntime_go"

	domainocr "inksight/backend/internal/domain/ocr"
)

const (
	pulcInputSize   = 224 // 模型输入边长
	pulcResizeShort = 256 // 短边缩放目标（PULC 官方默认）
)

var pulcMean = [3]float64{0.485, 0.456, 0.406}
var pulcStd = [3]float64{0.229, 0.224, 0.225}

// pulcAnalyzer 方向 + 清晰度双会话；单一模型缺失时对应分析自动跳过。
type pulcAnalyzer struct {
	orient       *ort.DynamicAdvancedSession // 整图方向分类（4类）
	orientDegs   []int                       // 类别索引 → 旋转角度（来自 labels 文件）
	quality      *ort.DynamicAdvancedSession // 清晰度评估（2类）
	qualityClear int                         // "clear" 类别索引（来自 labels 文件）
}

// NewImageAnalyzer 构建整图分析器。orientPath/qualityPath 为空时取
// <modelsDir>/common/{orient,quality}.onnx。两模型全部缺失返回 (nil, nil)
// 表示功能未启用（调用方记日志即可）；其余加载错误返回 error。
func NewImageAnalyzer(modelsDir, orientPath, qualityPath string) (domainocr.ImageAnalyzer, error) {
	if orientPath == "" {
		orientPath = filepath.Join(modelsDir, "common", "orient.onnx")
	}
	if qualityPath == "" {
		qualityPath = filepath.Join(modelsDir, "common", "quality.onnx")
	}
	a := &pulcAnalyzer{orientDegs: []int{0, 90, 180, 270}, qualityClear: 0}

	if _, err := os.Stat(orientPath); err == nil {
		s, err := LoadSession(orientPath)
		if err != nil {
			return nil, fmt.Errorf("整图方向模型加载失败: %w", err)
		}
		a.orient = s
		a.orientDegs = pulcDegrees(pulcLabels(orientPath, []string{"0", "90", "180", "270"}))
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("整图方向模型不可访问: %w", err)
	}
	if _, err := os.Stat(qualityPath); err == nil {
		s, err := LoadSession(qualityPath)
		if err != nil {
			if a.orient != nil {
				a.orient.Destroy()
			}
			return nil, fmt.Errorf("清晰度模型加载失败: %w", err)
		}
		a.quality = s
		if i := pulcClearIndex(pulcLabels(qualityPath, []string{"clear", "blur"})); i >= 0 {
			a.qualityClear = i
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("清晰度模型不可访问: %w", err)
	}
	if a.orient == nil && a.quality == nil {
		return nil, nil
	}
	return a, nil
}

// pulcLabels 读取随模型的 labels 文件（<模型路径去扩展名>_labels.txt，行序即类别索引）
func pulcLabels(modelPath string, def []string) []string {
	data, err := os.ReadFile(strings.TrimSuffix(modelPath, filepath.Ext(modelPath)) + "_labels.txt")
	if err != nil {
		return def
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

// pulcDegrees labels → 旋转角度表（无法解析的行按 0 处理，保持索引对齐）
func pulcDegrees(labels []string) []int {
	out := make([]int, len(labels))
	for i, l := range labels {
		d, err := strconv.Atoi(l)
		if err == nil {
			out[i] = d
		}
	}
	return out
}

// pulcClearIndex labels 中 "clear" 的索引（找不到回落 0）
func pulcClearIndex(labels []string) int {
	for i, l := range labels {
		if strings.EqualFold(l, "clear") {
			return i
		}
	}
	return -1
}

// runClassifier 分类模型推理：输出 [1,classes] float32（PULC 已内置 softmax），
// 返回首行分数（与 RunRec 的 CTC 3-D 输出解析区分）。
func runClassifier(s *ort.DynamicAdvancedSession, tensor []float32, h, w int) ([]float32, error) {
	t, err := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), tensor)
	if err != nil {
		return nil, err
	}
	defer t.Destroy()
	outs := []ort.Value{nil}
	if err := s.Run([]ort.Value{t}, outs); err != nil {
		return nil, fmt.Errorf("分类推理失败: %w", err)
	}
	ft, ok := outs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("分类输出类型异常")
	}
	defer ft.Destroy()
	shape := ft.GetShape()
	if len(shape) < 2 {
		return nil, fmt.Errorf("分类输出维度异常: %v", shape)
	}
	classes := int(shape[len(shape)-1])
	data := ft.GetData()
	if len(data) < classes {
		return nil, fmt.Errorf("分类输出数据不足: shape=%v len=%d", shape, len(data))
	}
	row := make([]float32, classes)
	copy(row, data[:classes])
	return row, nil
}

// Analyze 整图方向 + 清晰度。推理失败不中断识别（应用层降级跳过），返回零值与错误。
func (a *pulcAnalyzer) Analyze(img *domainocr.Image) (domainocr.ImageInsight, error) {
	var in domainocr.ImageInsight
	tensor := pulcTensor(img)
	if a.orient != nil {
		row, err := runClassifier(a.orient, tensor, pulcInputSize, pulcInputSize)
		if err != nil {
			return in, fmt.Errorf("整图方向推理失败: %w", err)
		}
		if len(row) == len(a.orientDegs) {
			in.Rotation = uprightRotation(a.orientDegs[argmaxRow(row)])
		}
	}
	if a.quality != nil {
		row, err := runClassifier(a.quality, tensor, pulcInputSize, pulcInputSize)
		if err != nil {
			return in, fmt.Errorf("清晰度推理失败: %w", err)
		}
		if a.qualityClear < len(row) {
			in.Clarity = math.Round(float64(row[a.qualityClear])*1000) / 1000
		}
	}
	return in, nil
}

// argmaxRow 单行分数取最大索引（输出已内置 softmax，直接 argmax）
func argmaxRow(row []float32) int {
	best, idx := float32(-1), 0
	for i, v := range row {
		if v > best {
			best, idx = v, i
		}
	}
	return idx
}

// uprightRotation 标签角度 → 转正所需施加的顺时针角度。
// 实测语义（真实文档图探针，2026-11-26）：标签 = 图像已被顺时针旋转的角度——
// 原图预测 0，顺时针旋转 90° 的图预测 90，180 对称；转正即反向旋转 (360-label)%360。
func uprightRotation(labelDeg int) int { return ((360 - labelDeg%360) + 360) % 360 }

// pulcTensor PULC 预处理：短边 256 缩放 → 中心裁剪 224 → ImageNet 归一化 CHW
func pulcTensor(img *domainocr.Image) []float32 {
	scale := float64(pulcResizeShort) / float64(min2(img.Width, img.Height))
	rw := max2(pulcResizeShort, int(math.Round(float64(img.Width)*scale)))
	rh := max2(pulcResizeShort, int(math.Round(float64(img.Height)*scale)))
	resized := resizeBilinear(img, rw, rh)
	crop := centerCrop(resized, pulcInputSize)
	out := make([]float32, 3*pulcInputSize*pulcInputSize)
	plane := pulcInputSize * pulcInputSize
	i := 0
	for y := 0; y < pulcInputSize; y++ {
		for x := 0; x < pulcInputSize; x++ {
			si := (y*pulcInputSize + x) * 3
			out[plane*0+i] = float32((float64(crop.Data[si])/255.0 - pulcMean[0]) / pulcStd[0])
			out[plane*1+i] = float32((float64(crop.Data[si+1])/255.0 - pulcMean[1]) / pulcStd[1])
			out[plane*2+i] = float32((float64(crop.Data[si+2])/255.0 - pulcMean[2]) / pulcStd[2])
			i++
		}
	}
	return out
}

// resizeBilinear 双线性缩放（采样算法与 ResizeTensorCHW 一致，输出 RGB Image）
func resizeBilinear(im *Image, dw, dh int) *Image {
	if im.Width == dw && im.Height == dh {
		return im
	}
	out := &Image{Width: dw, Height: dh, Data: make([]uint8, dw*dh*3)}
	xRatio := float64(im.Width) / float64(dw)
	yRatio := float64(im.Height) / float64(dh)
	for dy := 0; dy < dh; dy++ {
		sy := (float64(dy) + 0.5) * yRatio
		y0 := int(sy - 0.5)
		fy := sy - 0.5 - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		y1 := y0 + 1
		if y1 >= im.Height {
			y1 = im.Height - 1
		}
		for dx := 0; dx < dw; dx++ {
			sx := (float64(dx) + 0.5) * xRatio
			x0 := int(sx - 0.5)
			fx := sx - 0.5 - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			x1 := x0 + 1
			if x1 >= im.Width {
				x1 = im.Width - 1
			}
			r00, g00, b00 := im.AtRGB(x0, y0)
			r01, g01, b01 := im.AtRGB(x0, y1)
			r10, g10, b10 := im.AtRGB(x1, y0)
			r11, g11, b11 := im.AtRGB(x1, y1)
			r := (r00*(1-fx)+r10*fx)*(1-fy) + (r01*(1-fx)+r11*fx)*fy
			g := (g00*(1-fx)+g10*fx)*(1-fy) + (g01*(1-fx)+g11*fx)*fy
			b := (b00*(1-fx)+b10*fx)*(1-fy) + (b01*(1-fx)+b11*fx)*fy
			di := (dy*dw + dx) * 3
			out.Data[di] = uint8(clamp(r+0.5, 0, 255))
			out.Data[di+1] = uint8(clamp(g+0.5, 0, 255))
			out.Data[di+2] = uint8(clamp(b+0.5, 0, 255))
		}
	}
	return out
}

// centerCrop 中心裁剪 size×size（图小于 size 时回落双线性放大到 size）
func centerCrop(im *Image, size int) *Image {
	if im.Width < size || im.Height < size {
		return resizeBilinear(im, size, size)
	}
	x0, y0 := (im.Width-size)/2, (im.Height-size)/2
	out := &Image{Width: size, Height: size, Data: make([]uint8, size*size*3)}
	for y := 0; y < size; y++ {
		copy(out.Data[y*size*3:(y+1)*size*3], im.Data[((y0+y)*im.Width+x0)*3:((y0+y)*im.Width+x0)*3+size*3])
	}
	return out
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max2(a, b int) int {
	if a > b {
		return a
	}
	return b
}
