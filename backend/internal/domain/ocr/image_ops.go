package ocr

import (
	"image"
	"image/color"
)

// Rotate 整图顺时针旋转 0/90/180/270 度，返回新图（0 度返回原图）。
// 用于整图方向分析后的转正（PULC text_image_orientation 前处理管线）。
func (im *Image) Rotate(deg int) *Image {
	switch ((deg % 360) + 360) % 360 {
	case 0:
		return im
	case 90: // 顺时针90°：src(x,y) → dst(H-1-y, x)，新宽=src高
		out := &Image{Width: im.Height, Height: im.Width, Data: make([]uint8, len(im.Data))}
		for y := 0; y < im.Height; y++ {
			for x := 0; x < im.Width; x++ {
				si := (y*im.Width + x) * 3
				di := (x*out.Width + (im.Height - 1 - y)) * 3
				out.Data[di], out.Data[di+1], out.Data[di+2] = im.Data[si], im.Data[si+1], im.Data[si+2]
			}
		}
		return out
	case 180: // 与 Rotate180 等价：线性索引首尾互换
		out := &Image{Width: im.Width, Height: im.Height, Data: make([]uint8, len(im.Data))}
		n := im.Width * im.Height
		for i := 0; i < n; i++ {
			j := n - 1 - i
			out.Data[j*3], out.Data[j*3+1], out.Data[j*3+2] = im.Data[i*3], im.Data[i*3+1], im.Data[i*3+2]
		}
		return out
	case 270: // 顺时针270°（逆时针90°）：src(x,y) → dst(y, W-1-x)，新宽=src高
		out := &Image{Width: im.Height, Height: im.Width, Data: make([]uint8, len(im.Data))}
		for y := 0; y < im.Height; y++ {
			for x := 0; x < im.Width; x++ {
				si := (y*im.Width + x) * 3
				di := ((im.Width-1-x)*out.Width + y) * 3
				out.Data[di], out.Data[di+1], out.Data[di+2] = im.Data[si], im.Data[si+1], im.Data[si+2]
			}
		}
		return out
	}
	return im // 非法角度原样返回
}

// ToGoImage 转为标准库RGBA图像（测试/可视化用）
func (im *Image) ToGoImage() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, im.Width, im.Height))
	i := 0
	for y := 0; y < im.Height; y++ {
		for x := 0; x < im.Width; x++ {
			out.SetRGBA(x, y, color.RGBA{im.Data[i], im.Data[i+1], im.Data[i+2], 255})
			i += 3
		}
	}
	return out
}

// AtRGB 取像素（越界时取边缘）
func (im *Image) AtRGB(x, y int) (float64, float64, float64) {
	if x < 0 {
		x = 0
	} else if x >= im.Width {
		x = im.Width - 1
	}
	if y < 0 {
		y = 0
	} else if y >= im.Height {
		y = im.Height - 1
	}
	i := (y*im.Width + x) * 3
	return float64(im.Data[i]), float64(im.Data[i+1]), float64(im.Data[i+2])
}

// CropPerspective 依据四边形（TL,TR,BR,BL）做透视变换裁剪，输出目标宽高的Image。
// 等价于 OpenCV getPerspectiveTransform + warpPerspective（双线性采样）：
// 采样需要对每个目标像素反查源坐标，因此这里求的是 dst→src 方向的单应矩阵。
func (im *Image) CropPerspective(box [4][2]float64, dw, dh int) *Image {
	src := [8]float64{box[0][0], box[0][1], box[1][0], box[1][1], box[2][0], box[2][1], box[3][0], box[3][1]}
	dst := [8]float64{0, 0, float64(dw - 1), 0, float64(dw - 1), float64(dh - 1), 0, float64(dh - 1)}
	h := solveHomography(dst, src) // dst → src（目标像素坐标反查源图坐标）
	out := &Image{Width: dw, Height: dh, Data: make([]uint8, dw*dh*3)}
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			sx, sy := projectPoint(h, float64(x), float64(y))
			r, g, b := im.sampleBilinear(sx, sy)
			i := (y*dw + x) * 3
			out.Data[i] = uint8(clamp(r+0.5, 0, 255))
			out.Data[i+1] = uint8(clamp(g+0.5, 0, 255))
			out.Data[i+2] = uint8(clamp(b+0.5, 0, 255))
		}
	}
	return out
}

// sampleBilinear 亚像素双线性采样（越界钳制到边缘）
func (im *Image) sampleBilinear(x, y float64) (float64, float64, float64) {
	x0 := int(x)
	y0 := int(y)
	fx := x - float64(x0)
	fy := y - float64(y0)
	if x0 < 0 {
		x0, fx = 0, 0
	}
	if y0 < 0 {
		y0, fy = 0, 0
	}
	x1, y1 := x0+1, y0+1
	if x1 >= im.Width {
		x1 = im.Width - 1
	}
	if y1 >= im.Height {
		y1 = im.Height - 1
	}
	r00, g00, b00 := im.AtRGB(x0, y0)
	r01, g01, b01 := im.AtRGB(x0, y1)
	r10, g10, b10 := im.AtRGB(x1, y0)
	r11, g11, b11 := im.AtRGB(x1, y1)
	return (r00*(1-fx)+r10*fx)*(1-fy) + (r01*(1-fx)+r11*fx)*fy,
		(g00*(1-fx)+g10*fx)*(1-fy) + (g01*(1-fx)+g11*fx)*fy,
		(b00*(1-fx)+b10*fx)*(1-fy) + (b01*(1-fx)+b11*fx)*fy
}

// solveHomography 求解4点对的3x3单应矩阵（8未知数线性方程，高斯消元）
func solveHomography(src, dst [8]float64) [9]float64 {
	// dst = H * src（齐次），构造 8x9 线性系统
	A := make([][]float64, 8)
	for i := 0; i < 4; i++ {
		x, y := src[i*2], src[i*2+1]
		u, v := dst[i*2], dst[i*2+1]
		A[i*2] = []float64{x, y, 1, 0, 0, 0, -u * x, -u * y, u}
		A[i*2+1] = []float64{0, 0, 0, x, y, 1, -v * x, -v * y, v}
	}
	// 高斯消元（含列主元）
	for col := 0; col < 8; col++ {
		pivot := col
		for r := col + 1; r < 8; r++ {
			if absF(A[r][col]) > absF(A[pivot][col]) {
				pivot = r
			}
		}
		A[col], A[pivot] = A[pivot], A[col]
		if absF(A[col][col]) < 1e-12 {
			continue
		}
		for r := 0; r < 8; r++ {
			if r == col {
				continue
			}
			f := A[r][col] / A[col][col]
			for c := col; c < 9; c++ {
				A[r][c] -= f * A[col][c]
			}
		}
	}
	h := [9]float64{}
	for i := 0; i < 8; i++ {
		if absF(A[i][i]) > 1e-12 {
			h[i] = A[i][8] / A[i][i]
		}
	}
	h[8] = 1
	return h
}

func projectPoint(h [9]float64, x, y float64) (float64, float64) {
	w := h[6]*x + h[7]*y + h[8]
	return (h[0]*x + h[1]*y + h[2]) / w, (h[3]*x + h[4]*y + h[5]) / w
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
