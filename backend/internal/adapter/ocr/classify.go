// Package ocr - classify.go 文本行方向分类（0°/180°，PP-LCNet cls模型）
package ocr

import "math"

const (
	clsHeight = 48
	clsWidth  = 192
)

// clsNormalize (x/255 - 0.5) / 0.5，与 PaddleOCR ClsResizeImg 的归一化一致
var clsMean = [3]float64{0.5, 0.5, 0.5}
var clsStd = [3]float64{0.5, 0.5, 0.5}

// ClsPreprocess 分类预处理：等比缩放（PaddleOCR ClsResizeImg），归一化后zero-pad到48x192
func ClsPreprocess(crop *Image) []float32 {
	ratio := float64(crop.Width) / float64(crop.Height) // w/h
	var rh, rw int
	if math.Ceil(clsHeight*ratio) > clsWidth { // 过宽：按宽定高
		rw = clsWidth
		rh = int(float64(clsWidth) / ratio)
	} else { // 常规：按高定宽
		rh = clsHeight
		rw = int(math.Ceil(clsHeight * ratio))
	}
	if rh < 1 {
		rh = 1
	}
	if rw < 1 {
		rw = 1
	}
	if rh > clsHeight {
		rh = clsHeight
	}
	if rw > clsWidth {
		rw = clsWidth
	}
	// 先归一化到目标尺寸，再zero-pad到 48x192（pad=0即归一化空间的均值）
	t := ResizeTensorCHW(crop, rw, rh, clsMean, clsStd, false)
	out := make([]float32, 3*clsHeight*clsWidth)
	plane := clsHeight * clsWidth
	srcPlane := rh * rw
	for c := 0; c < 3; c++ {
		for y := 0; y < rh; y++ {
			copy(out[c*plane+y*clsWidth:c*plane+y*clsWidth+rw],
				t[c*srcPlane+y*rw:c*srcPlane+y*rw+rw])
		}
	}
	return out
}

// ClsPostprocess 返回是否需要旋转180°（label==1）
func ClsPostprocess(logits [][]float32) bool {
	if len(logits) == 0 {
		return false
	}
	row := logits[0]
	best, bestIdx := float64(-1), 0
	for i, v := range row {
		if float64(v) > best {
			best, bestIdx = float64(v), i
		}
	}
	return bestIdx == 1
}

// Rotate180 旋转小图180°
func Rotate180(im *Image) *Image {
	out := &Image{Width: im.Width, Height: im.Height, Data: make([]uint8, len(im.Data))}
	n := im.Width * im.Height
	for i := 0; i < n; i++ {
		j := n - 1 - i
		out.Data[j*3] = im.Data[i*3]
		out.Data[j*3+1] = im.Data[i*3+1]
		out.Data[j*3+2] = im.Data[i*3+2]
	}
	return out
}
