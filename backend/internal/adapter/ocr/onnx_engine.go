// Package ocr - onnx_engine.go 多版本PP-OCR引擎：v4/v5/v6会话管理与整图识别流水线
// 检测(DBNet) → 阅读顺序排序 → [方向分类] → 透视矫正裁剪 → 识别(CTC)
package ocr

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	ort "github.com/yalue/onnxruntime_go"
)

var versionPreference = []string{"v6", "v5", "v4"}

type versionRuntime struct {
	name    string
	det     *ort.DynamicAdvancedSession
	rec     *ort.DynamicAdvancedSession
	cls     *ort.DynamicAdvancedSession
	clsNote string
	dict    []string
	params  DetParams
	recH    int
	recMaxW int
	note    string
}

type engineConfig struct {
	DetParams
	RecImageHeight int    `json:"rec_image_height"`
	RecMaxWidth    int    `json:"rec_max_width"`
	Note           string `json:"note"`
}

// OnnxEngine 基于onnxruntime的多版本引擎（会话线程安全，可并发Run）
type OnnxEngine struct {
	mu             sync.RWMutex
	versions       map[string]*versionRuntime
	defaultVersion string
}

// NewOnnxEngine 扫描模型目录加载全部可用版本；至少一个版本就绪才算成功。
// onnxLib 为 libonnxruntime.so 的显式路径（空则自动探测）。
func NewOnnxEngine(modelsDir, onnxLib, defaultVersion string, threads, interThreads int, graphLevel string) (*OnnxEngine, error) {
	if err := InitORT(onnxLib, modelsDir, threads, interThreads, graphLevel); err != nil {
		return nil, err
	}
	e := &OnnxEngine{versions: map[string]*versionRuntime{}, defaultVersion: defaultVersion}
	// 共享cls模型（放 models/common/cls.onnx 或任一版本目录）
	var sharedCls *ort.DynamicAdvancedSession
	if s, err := LoadSession(filepath.Join(modelsDir, "common", "cls.onnx")); err == nil {
		sharedCls = s
	}

	loaded := 0
	var errs []string
	for _, v := range versionPreference {
		dir := filepath.Join(modelsDir, v)
		rt, err := loadVersion(dir, v, sharedCls)
		if err != nil {
			if !os.IsNotExist(err) {
				errs = append(errs, fmt.Sprintf("%s: %v", v, err))
			}
			continue
		}
		e.versions[v] = rt
		loaded++
		logInfo("模型版本就绪",
			"version", v, "note", rt.note,
			"dict", len(rt.dict),
			"cls", rt.clsNote,
		)
	}
	if loaded == 0 {
		if len(errs) > 0 {
			return nil, fmt.Errorf("模型加载失败: %v", errs)
		}
		return nil, fmt.Errorf("模型目录 %s 下未发现可用版本（需要 v4/v5/v6 子目录，含 det.onnx+rec.onnx+dict.txt）", modelsDir)
	}
	if len(errs) > 0 {
		logWarn("部分版本加载失败", "errors", fmt.Sprintf("%v", errs))
	}
	return e, nil
}

// loadVersion 加载单个版本目录
func loadVersion(dir, name string, sharedCls *ort.DynamicAdvancedSession) (*versionRuntime, error) {
	detPath := filepath.Join(dir, "det.onnx")
	recPath := filepath.Join(dir, "rec.onnx")
	dictPath := filepath.Join(dir, "dict.txt")
	for _, p := range []string{detPath, recPath, dictPath} {
		if _, err := os.Stat(p); err != nil {
			return nil, err
		}
	}
	det, err := LoadSession(detPath)
	if err != nil {
		return nil, fmt.Errorf("det模型加载失败: %w", err)
	}
	rec, err := LoadSession(recPath)
	if err != nil {
		det.Destroy()
		return nil, fmt.Errorf("rec模型加载失败: %w", err)
	}
	dict, err := LoadDict(dictPath)
	if err != nil {
		det.Destroy()
		rec.Destroy()
		return nil, fmt.Errorf("字典加载失败: %w", err)
	}

	rt := &versionRuntime{
		name:    name,
		det:     det,
		rec:     rec,
		params:  defaultDetParams,
		recH:    48,
		recMaxW: 1280,
	}

	// 版本特定参数（engine.json可选）
	cfgPath := filepath.Join(dir, "engine.json")
	if data, err := os.ReadFile(cfgPath); err == nil {
		var ec engineConfig
		if err := json.Unmarshal(data, &ec); err == nil {
			if ec.DetParams != (DetParams{}) {
				rt.params = ec.DetParams
			}
			if ec.RecImageHeight > 0 {
				rt.recH = ec.RecImageHeight
			}
			if ec.RecMaxWidth > 0 {
				rt.recMaxW = ec.RecMaxWidth
			}
			rt.note = ec.Note
		}
	}

	// cls：版本目录自带或共享
	if s, err := LoadSession(filepath.Join(dir, "cls.onnx")); err == nil {
		rt.cls, rt.clsNote = s, "版本内置"
	} else if sharedCls != nil {
		rt.cls, rt.clsNote = sharedCls, "common共享"
	}

	// 字典与模型输出维度校验（零输入跑一次rec探测classes）
	probe := make([]float32, 3*48*64)
	frames, err := RunRec(rec, probe, 48, 64)
	if err == nil && len(frames) > 0 {
		classes := len(frames[0])
		switch {
		case classes == len(dict):
		case classes == len(dict)-1:
			dict = dict[:len(dict)-1] // 模型无空格类
		case classes == len(dict)+1:
			dict = append(dict, " ")
		default:
			det.Destroy()
			rec.Destroy()
			return nil, fmt.Errorf("字典与模型输出不匹配: classes=%d dict=%d（请检查dict.txt）", classes, len(dict))
		}
	}
	rt.dict = dict
	if rt.note == "" {
		rt.note = "PP-OCR " + name
	}
	return rt, nil
}

func (e *OnnxEngine) Name() string { return "onnxruntime" }

// Resolve 将请求版本解析为实际版本（auto → v6>v5>v4）
func (e *OnnxEngine) Resolve(version string) (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if version == "" || version == "auto" {
		if _, ok := e.versions[e.defaultVersion]; ok && e.defaultVersion != "auto" {
			return e.defaultVersion, nil
		}
		for _, v := range versionPreference {
			if _, ok := e.versions[v]; ok {
				return v, nil
			}
		}
		return "", fmt.Errorf("无可用的模型版本")
	}
	if _, ok := e.versions[version]; !ok {
		return "", fmt.Errorf("模型版本 %s 不可用（已就绪: %v）", version, e.readyList())
	}
	return version, nil
}

func (e *OnnxEngine) readyList() []string {
	var out []string
	for _, v := range versionPreference {
		if _, ok := e.versions[v]; ok {
			out = append(out, v)
		}
	}
	return out
}

func (e *OnnxEngine) AvailableVersions() []VersionInfo {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := []VersionInfo{}
	for _, v := range versionPreference {
		if rt, ok := e.versions[v]; ok {
			out = append(out, VersionInfo{
				Version: v, Ready: true, Note: rt.note,
				ClsReady: rt.cls != nil, DictSize: len(rt.dict) - 2,
			})
		}
	}
	return out
}

// Recognize 整图识别（同步）
func (e *OnnxEngine) Recognize(img *Image, version string, enableCls bool) (*Result, error) {
	return e.StreamRecognize(img, version, enableCls, nil)
}

// StreamRecognize 整图识别，每完成一行回调onLine（可为nil）
func (e *OnnxEngine) StreamRecognize(img *Image, version string, enableCls bool, onLine func(int, TextBox)) (*Result, error) {
	start := time.Now()
	v, err := e.Resolve(version)
	if err != nil {
		return nil, err
	}
	e.mu.RLock()
	rt := e.versions[v]
	e.mu.RUnlock()

	// ---- 1. 文本检测 ----
	tensor, dw, dh, rx, ry := DetPreprocess(img, rt.params)
	prob, err := RunDet(rt.det, tensor, dh, dw)
	if err != nil {
		return nil, err
	}
	quads := DetPostprocess(prob, dw, dh, rx, ry, img.Width, img.Height, rt.params)
	if len(quads) == 0 {
		return &Result{Version: v, Width: img.Width, Height: img.Height, Text: "",
			Boxes: []TextBox{}, CostMs: time.Since(start).Milliseconds(), ClsUsed: enableCls && rt.cls != nil}, nil
	}

	// ---- 2. 阅读顺序 ----
	order, lines := SortReadingOrder(quads)

	// ---- 3. 逐行：透视裁剪 → [方向分类] → CTC识别 ----
	outBoxes := make([]TextBox, 0, len(order))
	for _, idx := range order {
		q := quads[idx]
		crop := perspectiveCrop(img, q)
		if crop.Width < 2 || crop.Height < 2 {
			continue
		}
		if enableCls && rt.cls != nil {
			clsT := ClsPreprocess(crop)
			frames, err := RunRec(rt.cls, clsT, clsHeight, clsWidth)
			if err == nil && ClsPostprocess(frames) {
				crop = Rotate180(crop)
			}
		}
		recT, recW := RecPreprocess(crop, rt.recH, rt.recMaxW)
		frames, err := RunRec(rt.rec, recT, rt.recH, recW)
		if err != nil {
			return nil, fmt.Errorf("识别推理失败: %w", err)
		}
		text, score := CTCDecode(frames, rt.dict, 0)
		if text == "" {
			continue
		}
		tb := TextBox{
			BBox:  quadBBox(q),
			Text:  text,
			Score: math.Round(score*1000) / 1000,
			Line:  lines[idx],
		}
		for i := 0; i < 4; i++ {
			tb.Box[i] = [2]float64{math.Round(q[i].X*10) / 10, math.Round(q[i].Y*10) / 10}
		}
		outBoxes = append(outBoxes, tb)
		if onLine != nil {
			onLine(len(outBoxes)-1, tb)
		}
	}

	return &Result{
		Version: v,
		Width:   img.Width,
		Height:  img.Height,
		Text:    joinLines(outBoxes),
		Boxes:   outBoxes,
		CostMs:  time.Since(start).Milliseconds(),
		ClsUsed: enableCls && rt.cls != nil,
	}, nil
}

// perspectiveCrop 依据四边形透视矫正裁剪（目标尺寸取对边平均长度）
func perspectiveCrop(img *Image, q [4]Point) *Image {
	wTop := math.Hypot(q[1].X-q[0].X, q[1].Y-q[0].Y)
	wBottom := math.Hypot(q[2].X-q[3].X, q[2].Y-q[3].Y)
	hLeft := math.Hypot(q[3].X-q[0].X, q[3].Y-q[0].Y)
	hRight := math.Hypot(q[2].X-q[1].X, q[2].Y-q[1].Y)
	w := int(math.Round((wTop + wBottom) / 2))
	h := int(math.Round((hLeft + hRight) / 2))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > img.Width*2 {
		w = img.Width * 2
	}
	if h > img.Height*2 {
		h = img.Height * 2
	}
	var quad [4][2]float64
	for i, p := range q {
		quad[i] = [2]float64{p.X, p.Y}
	}
	return img.CropPerspective(quad, w, h)
}

// joinLines 按行拼全文：行内纯ASCII字母数字间补空格，其余直接相连；行间换行
func joinLines(boxes []TextBox) string {
	if len(boxes) == 0 {
		return ""
	}
	line := boxes[0].Line
	var sb []byte
	cur := []byte(boxes[0].Text)
	for _, tb := range boxes[1:] {
		if tb.Line != line {
			line = tb.Line
			sb = append(sb, cur...)
			sb = append(sb, '\n')
			cur = []byte(tb.Text)
			continue
		}
		if len(cur) > 0 && isASCIIAlnum(cur[len(cur)-1]) &&
			len(tb.Text) > 0 && isASCIIAlnum(tb.Text[0]) {
			cur = append(cur, ' ')
		}
		cur = append(cur, tb.Text...)
	}
	sb = append(sb, cur...)
	return string(sb)
}

func isASCIIAlnum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func (e *OnnxEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	shared := map[*ort.DynamicAdvancedSession]bool{}
	for _, rt := range e.versions {
		rt.det.Destroy()
		rt.rec.Destroy()
		if rt.cls != nil {
			shared[rt.cls] = true
		}
	}
	for s := range shared {
		s.Destroy()
	}
	e.versions = map[string]*versionRuntime{}
	// ORT 全局环境随进程常驻，不随引擎实例销毁：InitORT 为 sync.Once 单次初始化，
	// 此处销毁会让空闲释放后的懒重建全部失败（InitializeRuntime not called）→ 降级 Mock。
	// 进程退出由 OS 统一回收；若需显式清理仅限退出序列（见 ort.go DestroyORT 注释）。
}
