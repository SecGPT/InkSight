// Package ocr - detect.go DBNet文本检测：预处理（缩放归一化）与后处理
// （二值化→连通域→最小外接矩形→外扩→坐标映射）。等价 PaddleOCR DBPostProcess
// 的连通域实现路径（RapidOCR同款），不依赖OpenCV。
package ocr

import (
	"math"
)

// DetParams 检测参数（各版本模型默认值不同，可被engine.json覆盖）
type DetParams struct {
	Thresh       float64 `json:"det_thresh"`         // 二值化阈值
	BoxThresh    float64 `json:"det_box_thresh"`     // 框内均值分数阈值
	UnclipRatio  float64 `json:"det_unclip_ratio"`   // 外扩比例
	LimitSideLen int     `json:"det_limit_side_len"` // 长边限制
}

var defaultDetParams = DetParams{Thresh: 0.3, BoxThresh: 0.6, UnclipRatio: 1.5, LimitSideLen: 960}

// DetPreprocess 检测预处理：等比缩放（长边限制+32对齐）+ 归一化 + CHW
// 返回张量与（缩放后尺寸→原图）的坐标映射比例。
func DetPreprocess(im *Image, p DetParams) (tensor []float32, w, h int, ratioX, ratioY float64) {
	limit := p.LimitSideLen
	if limit < 32 {
		limit = defaultDetParams.LimitSideLen
	}
	r := 1.0
	if m := math.Max(float64(im.Width), float64(im.Height)); m > float64(limit) {
		r = float64(limit) / m
	}
	w = int(math.Round(float64(im.Width) * r))
	h = int(math.Round(float64(im.Height) * r))
	// 向上对齐到32的倍数（DBNet要求）
	w = ((w + 31) / 32) * 32
	h = ((h + 31) / 32) * 32
	if w > 4096 {
		w = 4096
	}
	if h > 4096 {
		h = 4096
	}
	mean := [3]float64{0.485, 0.456, 0.406}
	std := [3]float64{0.229, 0.224, 0.225}
	tensor = ResizeTensorCHW(im, w, h, mean, std, false)
	return tensor, w, h, float64(w) / float64(im.Width), float64(h) / float64(im.Height)
}

// DetPostprocess 概率图→原图坐标四边形列表
func DetPostprocess(prob []float32, pw, ph int, ratioX, ratioY float64, origW, origH int, p DetParams) [][4]Point {
	thresh := p.Thresh
	if thresh <= 0 {
		thresh = defaultDetParams.Thresh
	}
	boxThresh := p.BoxThresh
	if boxThresh <= 0 {
		boxThresh = defaultDetParams.BoxThresh
	}
	unclip := p.UnclipRatio
	if unclip <= 0 {
		unclip = defaultDetParams.UnclipRatio
	}

	labels, comps := connectedComponents(prob, pw, ph, float32(thresh))
	_ = labels

	var quads [][4]Point
	for _, comp := range comps {
		if len(comp.pts) < 6 { // 最小面积过滤
			continue
		}
		if comp.score < boxThresh {
			continue
		}
		rect := MinAreaRect(comp.pts)
		q := unclipQuad(rect, unclip)
		// 映射回原图并钳制
		var orig [4]Point
		for i, pt := range q {
			orig[i] = Point{pt.X / ratioX, pt.Y / ratioY}
		}
		orig = clipQuad(orig, origW, origH)
		bb := quadBBox(orig)
		if bb[2]-bb[0] < 3 || bb[3]-bb[1] < 3 { // 原图上过小的框丢弃
			continue
		}
		quads = append(quads, orig)
	}
	return quads
}

type component struct {
	pts   []Point
	score float64 // 框内概率均值
}

// connectedComponents 8连通域标记（两遍BFS），返回标签图与分量列表
func connectedComponents(prob []float32, w, h int, thresh float32) ([]int32, []component) {
	labels := make([]int32, w*h)
	for i := range labels {
		labels[i] = -1
	}
	var comps []component
	idxStack := make([]int, 0, 1024)
	for start := 0; start < w*h; start++ {
		if labels[start] != -1 || prob[start] <= thresh {
			continue
		}
		id := int32(len(comps))
		var sum float64
		var count int
		var pts []Point
		idxStack = idxStack[:0]
		idxStack = append(idxStack, start)
		labels[start] = id
		for len(idxStack) > 0 {
			cur := idxStack[len(idxStack)-1]
			idxStack = idxStack[:len(idxStack)-1]
			cx, cy := cur%w, cur/w
			sum += float64(prob[cur])
			count++
			// 只保留边界点进pts可大幅减少后续凸包计算量，
			// 但为保证分数准确仍需全部像素——这里用全部像素求均值、
			// 边界点求最小外接矩形。
			if isBoundary(prob, labels, w, h, cx, cy, thresh, id) {
				pts = append(pts, Point{float64(cx), float64(cy)})
			}
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					nx, ny := cx+dx, cy+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					ni := ny*w + nx
					if labels[ni] == -1 && prob[ni] > thresh {
						labels[ni] = id
						idxStack = append(idxStack, ni)
					}
				}
			}
		}
		if len(pts) == 0 {
			pts = []Point{{float64(start % w), float64(start / w)}}
		}
		comps = append(comps, component{pts: pts, score: sum / float64(count)})
	}
	return labels, comps
}

// isBoundary 判断像素是否为分量边界（邻域存在背景或其他分量）
func isBoundary(prob []float32, labels []int32, w, h, x, y int, thresh float32, id int32) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx, ny := x+dx, y+dy
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				return true
			}
			ni := ny*w + nx
			if labels[ni] != id || prob[ni] <= thresh {
				return true
			}
		}
	}
	return false
}
