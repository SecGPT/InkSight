// Package ocr PP-OCR推理引擎：ONNX Runtime加载、图像处理、检测/分类/识别。
//
// ort.go 负责 onnxruntime 环境初始化（共享库定位）与ONNX模型IO名称解析。
package ocr

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

var (
	ortOnce         sync.Once
	ortInitErr      error
	ortThreads      = 4
	ortInterThreads = 0  // 0 = ORT 默认
	ortGraphLevel   = "" // 空 = ORT 默认（ENABLE_ALL）
)

// InitORT 初始化onnxruntime环境（进程内仅一次）。libPath 为空时依次探测：
// libs/<平台-架构>/ 下的运行库 → Go模块缓存中sherpa-onnx-go附带的库 → 系统库路径。
// Linux 为 libonnxruntime.so，Windows 为 onnxruntime.dll。
// threads/interThreads/graphLevel 记录为后续 LoadSession 的统一会话选项。
func InitORT(libPath, modelsDir string, threads, interThreads int, graphLevel string) error {
	ortThreads = threads
	ortInterThreads = interThreads
	ortGraphLevel = graphLevel
	ortOnce.Do(func() {
		candidates := resolveLibCandidates(libPath, modelsDir)
		for _, p := range candidates {
			ort.SetSharedLibraryPath(p)
			if err := ort.InitializeEnvironment(); err == nil {
				logInfo("onnxruntime环境就绪", "lib", p, "threads", threads,
					"inter_threads", interThreads, "graph_opt", graphLevel)
				return
			}
		}
		ortInitErr = fmt.Errorf("无法初始化onnxruntime（尝试过: %s）", strings.Join(candidates, ", "))
	})
	return ortInitErr
}

// applySessionOptions 统一应用会话选项：intra-op/inter-op 线程数与图优化级别。
// 全部会话（det/rec/cls/整图分析）共用同一份配置，保证调优口径一致。
func applySessionOptions(opts *ort.SessionOptions) error {
	if err := opts.SetIntraOpNumThreads(ortThreads); err != nil {
		return err
	}
	if ortInterThreads > 0 {
		if err := opts.SetInterOpNumThreads(ortInterThreads); err != nil {
			return err
		}
	}
	if ortGraphLevel != "" {
		lv, err := parseGraphLevel(ortGraphLevel)
		if err != nil {
			return err
		}
		if err := opts.SetGraphOptimizationLevel(lv); err != nil {
			return err
		}
	}
	return nil
}

// parseGraphLevel 图优化级别字符串 → ORT 枚举（config.LoadConfig 已校验取值）
func parseGraphLevel(s string) (ort.GraphOptimizationLevel, error) {
	switch s {
	case "disable_all":
		return ort.GraphOptimizationLevelDisableAll, nil
	case "basic":
		return ort.GraphOptimizationLevelEnableBasic, nil
	case "extended":
		return ort.GraphOptimizationLevelEnableExtended, nil
	case "all":
		return ort.GraphOptimizationLevelEnableAll, nil
	}
	return 0, fmt.Errorf("无效的图优化级别 %q（可选 disable_all/basic/extended/all）", s)
}

// DestroyORT 销毁 onnxruntime 全局环境。仅限进程退出序列调用（当前未使用，
// 环境/进程内存由 OS 回收）；进程中调用会使 InitORT 的 sync.Once 失效，
// 后续所有会话加载报 InitializeRuntime not called（空闲释放懒重建即触发此坑）。
func DestroyORT() { _ = ort.DestroyEnvironment() }

// ortLibName 当前平台的onnxruntime动态库名
func ortLibName() string {
	if runtime.GOOS == "windows" {
		return "onnxruntime.dll"
	}
	return "libonnxruntime.so"
}

func resolveLibCandidates(configured, modelsDir string) []string {
	lib := ortLibName()
	plat := runtime.GOOS + "-" + runtime.GOARCH
	var out []string
	if configured != "" {
		out = append(out, configured)
	}
	if modelsDir != "" {
		// 按平台架构分目录：libs/linux-amd64/libonnxruntime.so 等（仓库/部署包根下的 libs/）
		out = append(out, filepath.Join("libs", plat, lib))
	}
	// Go模块缓存中 sherpa-onnx-go-{linux,windows} 附带的库（共存时可直接复用）
	if matches, _ := filepath.Glob(filepath.Join(goModCache(), "github.com", "k2-fsa",
		"sherpa-onnx-go-"+runtime.GOOS+"@*", "lib", sherpaArchDir(), lib)); len(matches) > 0 {
		sort.Sort(sort.Reverse(sort.StringSlice(matches)))
		out = append(out, matches...)
	}
	// 裸文件名：Linux为LD_LIBRARY_PATH/ldconfig，Windows为exe同目录及PATH搜索
	out = append(out, lib)
	return out
}

func goModCache() string {
	if p := os.Getenv("GOMODCACHE"); p != "" {
		return p
	}
	if p := os.Getenv("GOPATH"); p != "" {
		return filepath.Join(p, "pkg", "mod")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "go", "pkg", "mod")
}

// sherpaArchDir sherpa-onnx-go 模块内按平台/架构的库子目录
func sherpaArchDir() string {
	if runtime.GOOS == "windows" {
		switch runtime.GOARCH {
		case "arm64":
			return "aarch64-pc-windows-gnu"
		case "386":
			return "i686-pc-windows-gnu"
		default:
			return "x86_64-pc-windows-gnu"
		}
	}
	if runtime.GOARCH == "arm64" {
		return "aarch64-unknown-linux-gnu"
	}
	return "x86_64-unknown-linux-gnu"
}

// ---- ONNX模型IO名称解析（最小protobuf wire格式解析器）----

type pbReader struct {
	data []byte
	pos  int
}

func (r *pbReader) done() bool { return r.pos >= len(r.data) }

func (r *pbReader) varint() (uint64, bool) {
	var x uint64
	var s uint
	for i := 0; ; i++ {
		if r.pos >= len(r.data) || i > 9 {
			return 0, false
		}
		b := r.data[r.pos]
		r.pos++
		if b < 0x80 {
			return x | uint64(b)<<s, true
		}
		x |= uint64(b&0x7f) << s
		s += 7
	}
}

func (r *pbReader) tag() (field, wire int, ok bool) {
	v, ok2 := r.varint()
	if !ok2 {
		return 0, 0, false
	}
	return int(v >> 3), int(v & 7), true
}

func (r *pbReader) bytes() ([]byte, bool) {
	n, ok := r.varint()
	if !ok || uint64(len(r.data)-r.pos) < n {
		return nil, false
	}
	b := r.data[r.pos : r.pos+int(n)]
	r.pos += int(n)
	return b, true
}

func (r *pbReader) skip(wire int) bool {
	switch wire {
	case 0:
		_, ok := r.varint()
		return ok
	case 1:
		if r.pos+8 > len(r.data) {
			return false
		}
		r.pos += 8
		return true
	case 2:
		_, ok := r.bytes()
		return ok
	case 5:
		if r.pos+4 > len(r.data) {
			return false
		}
		r.pos += 4
		return true
	default:
		return false
	}
}

// 读取首层string字段（field指定编号）
func firstStringField(b []byte, field int) string {
	r := &pbReader{data: b}
	for !r.done() {
		f, w, ok := r.tag()
		if !ok {
			break
		}
		if f == field && w == 2 {
			if v, ok2 := r.bytes(); ok2 {
				return string(v)
			}
			break
		}
		if !r.skip(w) {
			break
		}
	}
	return ""
}

// GraphIONames 从ONNX模型字节中解析图输入/输出名（排除权重initializer）。
// 用于以任意名称导出的PP-OCR onnx模型（x / fetch_name_0 / sigmoid_x.tmp_y 等）。
func GraphIONames(model []byte) (inputs, outputs []string, err error) {
	top := &pbReader{data: model}
	var graph []byte
	for !top.done() {
		f, w, ok := top.tag()
		if !ok {
			break
		}
		if f == 7 && w == 2 { // ModelProto.graph
			if b, ok2 := top.bytes(); ok2 {
				graph = b
			}
		} else if !top.skip(w) {
			break
		}
	}
	if graph == nil {
		return nil, nil, fmt.Errorf("未找到ONNX graph")
	}
	inits := map[string]bool{}
	g := &pbReader{data: graph}
	for !g.done() {
		f, w, ok := g.tag()
		if !ok {
			break
		}
		switch {
		case f == 5 && w == 2: // GraphProto.initializer → TensorProto.name(8)
			if b, ok2 := g.bytes(); ok2 {
				if n := firstStringField(b, 8); n != "" {
					inits[n] = true
				}
			}
		case f == 11 && w == 2: // GraphProto.input → ValueInfoProto.name(1)
			if b, ok2 := g.bytes(); ok2 {
				if n := firstStringField(b, 1); n != "" && !inits[n] {
					inputs = append(inputs, n)
				}
			}
		case f == 12 && w == 2: // GraphProto.output
			if b, ok2 := g.bytes(); ok2 {
				if n := firstStringField(b, 1); n != "" {
					outputs = append(outputs, n)
				}
			}
		default:
			if !g.skip(w) {
				return inputs, outputs, nil
			}
		}
	}
	if len(inputs) == 0 || len(outputs) == 0 {
		return nil, nil, fmt.Errorf("解析ONNX IO名称失败: inputs=%v outputs=%v", inputs, outputs)
	}
	return inputs, outputs, nil
}

// LoadSession 从文件加载动态shape会话（IO名称自动解析）
func LoadSession(path string) (*ort.DynamicAdvancedSession, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取模型失败: %w", err)
	}
	in, out, err := GraphIONames(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	if err := applySessionOptions(opts); err != nil {
		opts.Destroy()
		return nil, err
	}
	s, err := ort.NewDynamicAdvancedSessionWithONNXData(data, in, out, opts)
	opts.Destroy()
	if err != nil {
		return nil, fmt.Errorf("创建会话失败 %s: %w", filepath.Base(path), err)
	}
	return s, nil
}

// RunDet 执行检测模型: 输入[1,3,h,w]，输出[1,1,h,w]概率图
func RunDet(s *ort.DynamicAdvancedSession, tensor []float32, h, w int) ([]float32, error) {
	t, err := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), tensor)
	if err != nil {
		return nil, err
	}
	defer t.Destroy()
	outs := []ort.Value{nil}
	if err := s.Run([]ort.Value{t}, outs); err != nil {
		return nil, fmt.Errorf("det推理失败: %w", err)
	}
	ft, ok := outs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("det输出类型异常")
	}
	defer ft.Destroy()
	res := make([]float32, len(ft.GetData()))
	copy(res, ft.GetData())
	return res, nil
}

// RunRec 执行识别/分类模型: 输入[1,3,48,w]，输出[1,T,C]
func RunRec(s *ort.DynamicAdvancedSession, tensor []float32, h, w int) ([][]float32, error) {
	t, err := ort.NewTensor(ort.NewShape(1, 3, int64(h), int64(w)), tensor)
	if err != nil {
		return nil, err
	}
	defer t.Destroy()
	outs := []ort.Value{nil}
	if err := s.Run([]ort.Value{t}, outs); err != nil {
		return nil, fmt.Errorf("rec推理失败: %w", err)
	}
	ft, ok := outs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, fmt.Errorf("rec输出类型异常")
	}
	defer ft.Destroy()
	shape := ft.GetShape()
	if len(shape) != 3 {
		return nil, fmt.Errorf("rec输出维度异常: %v", shape)
	}
	batch, seq, classes := int(shape[0]), int(shape[1]), int(shape[2])
	data := ft.GetData()
	out := make([][]float32, seq)
	for i := 0; i < seq; i++ {
		row := make([]float32, classes)
		copy(row, data[i*classes:(i+1)*classes])
		out[i] = row
	}
	_ = batch
	return out, nil
}

var _ = binary.BigEndian // 保持与探针验证代码一致的引用习惯
