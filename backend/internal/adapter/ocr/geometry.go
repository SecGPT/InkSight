// Package ocr - geometry.go 检测框几何：最小外接矩形、外扩(unclip)、阅读顺序排序
package ocr

import (
	"math"
	"sort"
)

type Point struct{ X, Y float64 }

// convexHull Andrew单调链算法
func convexHull(pts []Point) []Point {
	if len(pts) < 3 {
		return pts
	}
	sorted := make([]Point, len(pts))
	copy(sorted, pts)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].X != sorted[j].X {
			return sorted[i].X < sorted[j].X
		}
		return sorted[i].Y < sorted[j].Y
	})
	// 去重
	uniq := sorted[:1]
	for i := 1; i < len(sorted); i++ {
		if sorted[i] != uniq[len(uniq)-1] {
			uniq = append(uniq, sorted[i])
		}
	}
	if len(uniq) < 3 {
		return uniq
	}
	var lower, upper []Point
	for _, p := range uniq {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	for i := len(uniq) - 1; i >= 0; i-- {
		p := uniq[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	hull := append(lower[:len(lower)-1], upper[:len(upper)-1]...)
	return hull
}

func cross(o, a, b Point) float64 {
	return (a.X-o.X)*(b.Y-o.Y) - (a.Y-o.Y)*(b.X-o.X)
}

// MinAreaRect 旋转卡壳求点集最小面积外接矩形，返回按
// 左上、右上、右下、左下顺序排列的4个角点（近似：保证top边在下边缘之上）。
func MinAreaRect(pts []Point) [4]Point {
	hull := convexHull(pts)
	if len(hull) == 0 {
		return [4]Point{}
	}
	if len(hull) < 3 { // 退化：点或线段
		return normalizeQuad(rectOf(hull))
	}

	bestArea := math.Inf(1)
	var best [4]Point
	n := len(hull)
	for i := 0; i < n; i++ {
		// 以边 hull[i]→hull[i+1] 为矩形一条边
		p1, p2 := hull[i], hull[(i+1)%n]
		ex := p2.X - p1.X
		ey := p2.Y - p1.Y
		el := math.Hypot(ex, ey)
		if el < 1e-6 {
			continue
		}
		ex, ey = ex/el, ey/el
		nx, ny := -ey, ex // 边法线

		minU, maxU := math.Inf(1), math.Inf(-1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			du := (p.X-p1.X)*ex + (p.Y-p1.Y)*ey
			dv := (p.X-p1.X)*nx + (p.Y-p1.Y)*ny
			minU = math.Min(minU, du)
			maxU = math.Max(maxU, du)
			minV = math.Min(minV, dv)
			maxV = math.Max(maxV, dv)
		}
		w, h := maxU-minU, maxV-minV
		area := w * h
		if area < bestArea {
			bestArea = area
			// 四角：从 p1 沿 e 方向 minU..maxU、沿 n 方向 minV..maxV
			c := func(u, v float64) Point {
				return Point{p1.X + ex*u + nx*v, p1.Y + ey*u + ny*v}
			}
			quad := [4]Point{c(minU, minV), c(maxU, minV), c(maxU, maxV), c(minU, maxV)}
			best = normalizeQuad(quad)
		}
	}
	return best
}

// normalizeQuad 将矩形四角转为 TL,TR,BR,BL（top边为较短居上的一条，符合文本框习惯）
func normalizeQuad(q [4]Point) [4]Point {
	// 找质心，按角度排序（顺时针）
	cx := (q[0].X + q[1].X + q[2].X + q[3].X) / 4
	cy := (q[0].Y + q[1].Y + q[2].Y + q[3].Y) / 4
	type ap struct {
		a float64
		p Point
	}
	aps := make([]ap, 4)
	for i, p := range q {
		a := math.Atan2(p.Y-cy, p.X-cx)
		aps[i] = ap{a, p}
	}
	sort.Slice(aps, func(i, j int) bool { return aps[i].a < aps[j].a })
	// atan2 升序在图像坐标系(y向下)中为顺时针：[-180..180] 起于左下方向
	var ring [4]Point
	for i := 0; i < 4; i++ {
		ring[i] = aps[i].p
	}
	// 从TL（左上角：x+y 最小）开始旋转
	bestStart, bestVal := 0, math.Inf(1)
	for i := 0; i < 4; i++ {
		v := ring[i].X + ring[i].Y
		if v < bestVal {
			bestVal, bestStart = v, i
		}
	}
	var out [4]Point
	for i := 0; i < 4; i++ {
		out[i] = ring[(bestStart+i)%4]
	}
	return out
}

func rectOf(pts []Point) [4]Point {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		maxX, maxY = math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	return [4]Point{{minX, minY}, {maxX, minY}, {maxX, maxY}, {minX, maxY}}
}

// unclipQuad 将四边形按 unclipRatio 沿边缘法线外扩（DBNet后处理）。
// 近似 pyclipper OffsetPolygon：偏移距离 d = area*ratio/perimeter。
func unclipQuad(q [4]Point, ratio float64) [4]Point {
	area := quadArea(q)
	peri := 0.0
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		peri += math.Hypot(q[j].X-q[i].X, q[j].Y-q[i].Y)
	}
	if peri < 1e-6 {
		return q
	}
	d := area * ratio / peri
	// 每个角点沿两条相邻边的（向内法线的反向）平移
	var out [4]Point
	for i := 0; i < 4; i++ {
		prev, cur, next := q[(i+3)%4], q[i], q[(i+1)%4]
		out[i] = Point{
			X: cur.X + outwardNormal(prev, cur, d).X + outwardNormal(cur, next, d).X,
			Y: cur.Y + outwardNormal(prev, cur, d).Y + outwardNormal(cur, next, d).Y,
		}
	}
	return out
}

// outwardNormal 边 a→b 的指向四边形外侧的法线（乘以距离d）。
// normalizeQuad 产出的四边形在屏幕坐标系(y向下)中为顺时针，此时外法线为 (ey, -ex)。
func outwardNormal(a, b Point, d float64) Point {
	ex, ey := b.X-a.X, b.Y-a.Y
	l := math.Hypot(ex, ey)
	if l < 1e-6 {
		return Point{}
	}
	ex, ey = ex/l, ey/l
	return Point{ey * d, -ex * d}
}

func quadArea(q [4]Point) float64 {
	s := 0.0
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		s += q[i].X*q[j].Y - q[j].X*q[i].Y
	}
	return math.Abs(s) / 2
}

// clipQuad 将四边形坐标钳制到图像范围内
func clipQuad(q [4]Point, w, h int) [4]Point {
	var out [4]Point
	for i, p := range q {
		out[i] = Point{clamp(p.X, 0, float64(w-1)), clamp(p.Y, 0, float64(h-1))}
	}
	return out
}

// quadBBox 四边形的外接整数矩形 [x1,y1,x2,y2]
func quadBBox(q [4]Point) [4]int {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, p := range q {
		minX, minY = math.Min(minX, p.X), math.Min(minY, p.Y)
		maxX, maxY = math.Max(maxX, p.X), math.Max(maxY, p.Y)
	}
	return [4]int{int(math.Floor(minX)), int(math.Floor(minY)),
		int(math.Ceil(maxX)), int(math.Ceil(maxY))}
}

// SortReadingOrder 按阅读顺序排序：先按行聚类（行内自左向右，行间自上而下）。
// 返回 order（order[k]=阅读顺序第k个框的下标）与 lines（lines[i]=框i的行号）。
// 行判定阈值与框高中位数相关，可容忍轻微倾斜。
func SortReadingOrder(boxes [][4]Point) (order, lines []int) {
	n := len(boxes)
	if n == 0 {
		return nil, nil
	}
	type item struct {
		idx, line int
		cx, cy    float64
		h         float64
	}
	items := make([]item, n)
	for i, q := range boxes {
		bb := quadBBox(q)
		items[i] = item{
			idx: i, line: 0,
			cx: float64(bb[0]+bb[2]) / 2,
			cy: float64(bb[1]+bb[3]) / 2,
			h:  float64(bb[3]-bb[1]) + 1,
		}
	}
	// 高度中位数作为行聚类参考
	hs := make([]float64, n)
	for i, it := range items {
		hs[i] = it.h
	}
	sort.Float64s(hs)
	medH := hs[n/2]

	sort.Slice(items, func(i, j int) bool { return items[i].cy < items[j].cy })
	line := 0
	for k := 1; k < n; k++ {
		prevSame := false
		for m := k - 1; m >= 0; m-- {
			if items[k].cy-items[m].cy > medH {
				break
			}
			if items[m].line == line &&
				math.Abs(items[k].cy-items[m].cy) < 0.6*math.Min(items[k].h, items[m].h) {
				prevSame = true
				break
			}
		}
		if !prevSame {
			line++
		}
		items[k].line = line
	}
	// 行内按x排序
	sort.Slice(items, func(i, j int) bool {
		if items[i].line != items[j].line {
			return items[i].line < items[j].line
		}
		return items[i].cx < items[j].cx
	})
	order = make([]int, n)
	lines = make([]int, n)
	for pos, it := range items {
		order[pos] = it.idx
		lines[it.idx] = it.line
	}
	return order, lines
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
