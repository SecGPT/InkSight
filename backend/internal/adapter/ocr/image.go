// Package ocr - image.go 图像解码与像素级处理（纯Go实现，无OpenCV/CGO依赖）
package ocr

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

func IsSupportedFormat(ext string) bool {
	e := strings.ToLower(strings.TrimPrefix(strings.ToLower(ext), "."))
	for _, f := range SupportedFormats {
		if e == f {
			return true
		}
	}
	return false
}

// DecodeImage 解码图片字节为RGB Image。先探测尺寸，超过maxPixels拒绝（防OOM）。
func DecodeImage(data []byte, maxPixels int64) (*Image, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("无法识别的图片格式: %w", err)
	}
	if maxPixels > 0 && int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, format, fmt.Errorf("图片尺寸过大(%dx%d)，上限约%d百万像素",
			cfg.Width, cfg.Height, maxPixels/1000000)
	}
	var img image.Image
	reader := bytes.NewReader(data)
	switch format {
	case "png":
		img, err = png.Decode(reader)
	case "jpeg":
		img, err = jpeg.Decode(reader)
	case "gif":
		img, err = gif.Decode(reader) // 取第一帧
	case "bmp":
		img, err = bmp.Decode(reader)
	case "tiff":
		img, err = tiff.Decode(reader)
	case "webp":
		img, err = webp.Decode(reader)
	default:
		return nil, format, fmt.Errorf("不支持的图片格式: %s", format)
	}
	if err != nil {
		return nil, format, fmt.Errorf("图片解码失败: %w", err)
	}
	return FromGoImage(img), format, nil
}

// FromGoImage 将任意 image.Image 转为RGB8表示。
// 注意：CMYK JPEG（印刷图常见）解码后是 image.CMYK，必须走标准库
// color.CMYKToRGB 转换，直接取 At().RGBA() 会得到发暗的错误颜色。
func FromGoImage(img image.Image) *Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	im := &Image{Width: w, Height: h, Data: make([]uint8, w*h*3)}
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var r8, g8, b8 uint8
			switch c := img.At(x, y).(type) {
			case color.CMYK:
				r8, g8, b8 = color.CMYKToRGB(c.C, c.M, c.Y, c.K)
			default:
				r, g, bl, _ := img.At(x, y).RGBA()
				r8, g8, b8 = uint8(r>>8), uint8(g>>8), uint8(bl>>8)
			}
			im.Data[i] = r8
			im.Data[i+1] = g8
			im.Data[i+2] = b8
			i += 3
		}
	}
	return im
}

// ResizeTensorCHW 双线性缩放并按通道均值方差归一化，输出CHW的NCHW张量。
// bgr=true 时交换RGB通道（匹配按BGR训练的模型）。mean/std长度为3，RGB顺序。
func ResizeTensorCHW(im *Image, dw, dh int, mean, std [3]float64, bgr bool) []float32 {
	out := make([]float32, 3*dw*dh)
	ch := [3]int{0, 1, 2}
	if bgr {
		ch = [3]int{2, 1, 0}
	}
	xRatio := float64(im.Width) / float64(dw)
	yRatio := float64(im.Height) / float64(dh)
	planes := dw * dh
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
			px := [3]float64{
				(r00*(1-fx)+r10*fx)*(1-fy) + (r01*(1-fx)+r11*fx)*fy,
				(g00*(1-fx)+g10*fx)*(1-fy) + (g01*(1-fx)+g11*fx)*fy,
				(b00*(1-fx)+b10*fx)*(1-fy) + (b01*(1-fx)+b11*fx)*fy,
			}
			di := dy*dw + dx
			for c := 0; c < 3; c++ {
				out[ch[c]*planes+di] = float32((px[c]/255.0 - mean[c]) / std[c])
			}
		}
	}
	return out
}
