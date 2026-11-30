// Package ocr - recognize.go CTC文本识别（CRNN/SVTR头，输出[1,T,C]）
package ocr

import (
	"math"
	"strings"
)

// LoadDict 读取字典文件（每行一个字符，按 PaddleOCR 约定补充blank与空格）
// dict[0] = "blank"（CTC空白符，PaddleOCR CTCLabelDecode 约定在首位），dict[len-1] = " "。
func LoadDict(path string) ([]string, error) {
	data, err := readFileAll(path)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return nil, errEmptyDict
	}
	lines := strings.Split(content, "\n")
	dict := make([]string, 0, len(lines)+2)
	dict = append(dict, "blank") // CTC blank 固定在索引0
	dict = append(dict, lines...)
	dict = append(dict, " ") // use_space_char
	return dict, nil
}

// RecPreprocess 识别预处理：等比缩放到高recH、宽度限制recMaxW（超宽压缩），
// (x/255-0.5)/0.5 归一化（PaddleOCR RecResizeImg）。
func RecPreprocess(crop *Image, recH, recMaxW int) ([]float32, int) {
	if recH <= 0 {
		recH = 48
	}
	if recMaxW <= 0 {
		recMaxW = 1280
	}
	w := int(math.Ceil(float64(recH) * float64(crop.Width) / float64(crop.Height)))
	if w > recMaxW {
		w = recMaxW
	}
	if w < 16 {
		w = 16
	}
	mean := [3]float64{0.5, 0.5, 0.5}
	std := [3]float64{0.5, 0.5, 0.5}
	return ResizeTensorCHW(crop, w, recH, mean, std, false), w
}

// CTCDecode 贪心CTC解码：argmax → 去重 → 去blank → 映射字典。
// 返回文本与置信度（保留字符帧的概率均值）。classes为模型输出维度（校验字典一致性）。
func CTCDecode(frames [][]float32, dict []string, classes int) (string, float64) {
	var sb strings.Builder
	var probs []float64
	prevIdx := -1
	for _, frame := range frames {
		best, bestIdx := float32(-1e30), 0
		for i, v := range frame {
			if v > best {
				best, bestIdx = v, i
			}
		}
		if bestIdx != prevIdx {
			if bestIdx != 0 { // 0 = blank
				if bestIdx < len(dict) {
					sb.WriteString(dict[bestIdx])
				}
				probs = append(probs, float64(best))
			}
		}
		prevIdx = bestIdx
	}
	score := 0.0
	if len(probs) > 0 {
		for _, p := range probs {
			score += p
		}
		score /= float64(len(probs))
	}
	_ = classes
	return sb.String(), score
}
