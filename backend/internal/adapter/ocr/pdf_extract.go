// Package ocr - pdf_extract.go PDF输入解析：扫描型提取页面图像走OCR；文本型提取文字层
//
// 图像提取基于 pdfcpu（纯Go）：正规页树解析、对象流/交叉引用流、DCT/Flate/LZW/
// CCITT 过滤链与常规色彩空间，页面图像交给现有OCR管线逐页识别。
// 文本提取基于 dslipak/pdf（纯Go、零依赖）：按内容流绘制位置重建行序，
// 数字版PDF（Word导出等）直接取文字，毫秒级。
//
// 边界：加密PDF不支持；既无内嵌图像也无文本层的PDF明确报错。
package ocr

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	dpdf "github.com/dslipak/pdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"golang.org/x/image/tiff"
)

const (
	pdfMinSide  = 50 // 小于此边长的图像视为logo/装饰，跳过
	pdfMaxPages = 50 // 单个PDF最多识别页数上限
)

// pageImg 提取出的图像引用：所在页码 + 页内序号 + 文件名
type pageImg struct {
	page, idx int
	name      string
}

// ExtractPDFPages 从PDF提取页面图像（按pdfcpu页树解析的顺序）
func ExtractPDFPages(data []byte, maxPixels int64) ([]*Image, []string, error) {
	if len(data) < 5 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, nil, errors.New("不是有效的PDF文件")
	}

	pageCnt, err := api.PageCount(bytes.NewReader(data), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("PDF解析失败：%v", pdfFriendlyErr(err))
	}

	tmp, err := os.MkdirTemp("", "ocrpdf_")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(tmp)
	inFile := filepath.Join(tmp, "in.pdf")
	if err := os.WriteFile(inFile, data, 0o644); err != nil {
		return nil, nil, err
	}
	outDir := filepath.Join(tmp, "img")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, nil, err
	}
	// 不支持的内嵌资源会被跳过（其余图像照常导出）
	if err := api.ExtractImagesFile(inFile, outDir, nil, nil); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "unsupported") {
			return nil, nil, fmt.Errorf("PDF图像提取失败：%v", pdfFriendlyErr(err))
		}
	}

	refs := listExtractedImages(outDir)
	var pages []*Image
	var notes []string
	for _, r := range refs {
		img, err := decodeImageFile(filepath.Join(outDir, r.name), maxPixels)
		if err != nil {
			continue // 单张解码失败跳过，不阻断整本
		}
		if img.Width < pdfMinSide || img.Height < pdfMinSide {
			continue
		}
		pages = append(pages, img)
		if len(pages) >= pdfMaxPages {
			notes = append(notes, fmt.Sprintf("页面图像数超过%d，仅识别前%d张", pdfMaxPages, pdfMaxPages))
			break
		}
	}

	if len(pages) == 0 {
		return nil, nil, fmt.Errorf("该PDF共%d页但未提取到内嵌页面图像（矢量/文本型PDF不支持OCR识别）", pageCnt)
	}
	if imgPages := countPages(refs); imgPages < pageCnt {
		notes = append(notes, fmt.Sprintf("共%d页，其中%d页无内嵌图像已跳过", pageCnt, pageCnt-imgPages))
	}
	return pages, notes, nil
}

// listExtractedImages 列出导出目录中的页面图像，按（页,页内序号）排序
// pdfcpu导出命名：<文件基名>_<页码>_<资源名>.png|.jpg|.tif（如 in_2_Im0.jpg），
// 页码/资源名从尾部解析，兼容基名含下划线的情况
func listExtractedImages(outDir string) []pageImg {
	entries, _ := os.ReadDir(outDir)
	refs := make([]pageImg, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		switch strings.ToLower(filepath.Ext(name)) {
		case ".png", ".jpg", ".jpeg", ".tif", ".tiff":
		default:
			continue
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		i1 := strings.LastIndex(base, "_")
		if i1 < 0 {
			continue
		}
		i2 := strings.LastIndex(base[:i1], "_")
		if i2 < 0 {
			continue
		}
		p, err := strconv.Atoi(base[i2+1 : i1])
		if err != nil {
			continue
		}
		idx := 0
		if n, err := strconv.Atoi(base[i1+1:]); err == nil {
			idx = n
		}
		refs = append(refs, pageImg{p, idx, name})
	}
	sort.Slice(refs, func(a, b int) bool {
		if refs[a].page != refs[b].page {
			return refs[a].page < refs[b].page
		}
		return refs[a].idx < refs[b].idx
	})
	return refs
}

func countPages(refs []pageImg) int {
	seen := map[int]bool{}
	for _, r := range refs {
		seen[r.page] = true
	}
	return len(seen)
}

// decodeImageFile 解码pdfcpu导出的图像文件（PNG/JPEG/TIFF）
func decodeImageFile(path string, maxPixels int64) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var goimg image.Image
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		goimg, err = png.Decode(f)
	case ".jpg", ".jpeg":
		goimg, err = jpeg.Decode(f)
	case ".tif", ".tiff":
		goimg, err = tiff.Decode(f)
	default:
		return nil, fmt.Errorf("不支持的图像格式 %s", filepath.Ext(path))
	}
	if err != nil {
		return nil, err
	}
	img := FromGoImage(goimg)
	if int64(img.Width)*int64(img.Height) > maxPixels {
		return nil, fmt.Errorf("页面图像过大 %dx%d（超过像素上限）", img.Width, img.Height)
	}
	return img, nil
}

func pdfFriendlyErr(err error) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "encrypted") {
		return errors.New("加密PDF暂不支持")
	}
	return err
}

// ImageToPNG 将提取的页面图像编码为PNG（页面图像接口用）
func ImageToPNG(img *Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img.ToGoImage()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---- 文本型PDF：文本层提取（数字版PDF，如Word导出；文字是文本层而非像素） ----

const pdfTextMaxPages = 200 // 文本提取开销毫秒级，放宽页数上限

// ExtractPDFTextPages 按阅读顺序提取文本型PDF的逐页文本行（含行位置与字号，
// 供前端按原版式还原渲染）。行重建基于内容流绘制位置；无法按行解析时整页文本
// 按换行切分并赋予合成几何（自页顶向下堆叠）。
func ExtractPDFTextPages(data []byte) ([]TextPage, error) {
	r, err := dpdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("PDF文本层解析失败：%v", err)
	}
	n := r.NumPage()
	if n > pdfTextMaxPages {
		n = pdfTextMaxPages
	}
	pages := make([]TextPage, 0, n)
	hasText := false
	for i := 1; i <= n; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			pages = append(pages, TextPage{})
			continue
		}
		pw, ph := pageDims(p)
		var lines []TextLine
		if wl, werr := walkTextLines(p); werr == nil && len(wl) > 0 {
			lines = wl
		} else if txt, perr := p.GetPlainText(nil); perr == nil {
			const fs = 12.0
			idx := 0
			for _, ln := range strings.Split(txt, "\n") {
				if s2 := strings.TrimSpace(ln); s2 != "" {
					lines = append(lines, TextLine{X: 40, Y: ph - 40 - float64(idx)*fs*1.35, Size: fs, Text: s2})
					idx++
				}
			}
		}
		// 文本质量检测：字体缺少有效Unicode映射（无ToUnicode等）时解码为乱码
		// （替换符/私用区/控制符/杂项符号占比高），此类页不可用，整页丢弃
		if len(lines) > 0 {
			ss := make([]string, len(lines))
			for i, l := range lines {
				ss[i] = l.Text
			}
			if textReadableRatio(ss) >= 0.85 {
				hasText = true
			} else {
				lines = nil
			}
		}
		pages = append(pages, TextPage{W: pw, H: ph, Lines: lines})
	}
	if !hasText {
		return nil, errors.New("该PDF的文本层无法解码（字体缺少有效的Unicode映射，提取为乱码），且无内嵌页面图像可供OCR。建议改用扫描型PDF或图片，或将文档另存为图片型PDF后重试")
	}
	return pages, nil
}

// pageDims 读取页面MediaBox尺寸（缺失时按A4缺省）
func pageDims(p dpdf.Page) (w, h float64) {
	mb := p.V.Key("MediaBox")
	if mb.Kind() == dpdf.Array && mb.Len() == 4 {
		w = mb.Index(2).Float64() - mb.Index(0).Float64()
		h = mb.Index(3).Float64() - mb.Index(1).Float64()
	}
	if w <= 0 || h <= 0 {
		w, h = 595, 842
	}
	return w, h
}

// textReadableRatio 统计行文本的可读字符占比（CJK/拉丁字母/数字/常规标点空白为可读；
// 替换符、私用区、控制符、几何符号、杂项符号等视为乱码特征）
func textReadableRatio(lines []string) float64 {
	var total, good int
	for _, ln := range lines {
		for _, r := range ln {
			total++
			switch {
			case r >= 0x4E00 && r <= 0x9FFF, // CJK基本
				r >= 0x3400 && r <= 0x4DBF,   // CJK扩展A
				r >= 0x20000 && r <= 0x2FA1F, // CJK扩展B+
				r >= 0x3000 && r <= 0x303F,   // CJK标点
				r >= 0xFF00 && r <= 0xFFEF,   // 全角形式
				r >= 0xAC00 && r <= 0xD7AF,   // 谚文
				r >= 0x3040 && r <= 0x31FF,   // 假名/注音
				r >= 0x00C0 && r <= 0x024F,   // 拉丁扩展（带变音字母等）
				r >= 0x0370 && r <= 0x03FF,   // 希腊
				r >= 0x0400 && r <= 0x04FF,   // 西里尔
				r >= 0x0590 && r <= 0x05FF,   // 希伯来
				r >= 0x0600 && r <= 0x06FF,   // 阿拉伯
				r >= 0x0900 && r <= 0x097F,   // 天城文
				r >= 0x0E00 && r <= 0x0E7F,   // 泰文
				r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
				r == ' ', r == '\t',
				strings.ContainsRune(" \t.,;:!?()[]{}<>/@#$%^&+-_=~*&\"'`|\\。，、；：！？（）【】《》「」『』“”‘’—…·￥％＋－×÷＝", r):
				good++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(good) / float64(total)
}

// ---- 文本行跟踪（自实现，修复上游 Td 相对定位不更新坐标的缺陷） ----

type pdfTextFrag struct {
	x, y, size float64
	s          string
}

// identEncoder 无字体映射时的恒等解码
type identEncoder struct{}

func (identEncoder) Decode(raw string) string { return raw }

// walkTextLines 解释页面内容流，按文本矩阵（Tm/Td/TD/T*/TL）正确跟踪位置，
// 以Y坐标（±2.5pt容差）聚行、行内按X排序、行序自上而下
func walkTextLines(p dpdf.Page) ([]TextLine, error) {
	var frags []pdfTextFrag
	defer func() {
		if r := recover(); r != nil {
			frags = nil
		}
	}()

	fonts := map[string]dpdf.TextEncoding{}
	for _, name := range p.Fonts() {
		fonts[name] = p.Font(name).Encoder()
	}
	enc := dpdf.TextEncoding(identEncoder{})
	var curX, curY float64   // 文本空间当前位置
	var lineX, lineY float64 // 行矩阵（Td/TD 的累计基准）
	var leading float64
	var curSize float64 = 12 // 当前字号（Tf设置）
	appendText := func(s string) {
		if s != "" {
			frags = append(frags, pdfTextFrag{curX, curY, curSize, s})
		}
	}

	dpdf.Interpret(p.V.Key("Contents"), func(stk *dpdf.Stack, op string) {
		n := stk.Len()
		args := make([]dpdf.Value, n)
		for i := n - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		switch op {
		case "BT":
			lineX, lineY = 0, 0
			curX, curY = 0, 0
		case "Tf":
			if len(args) == 2 {
				if sz := args[1].Float64(); sz > 0 {
					curSize = sz
				}
				if e, ok := fonts[args[0].Name()]; ok && e != nil {
					enc = e
				}
			}
		case "TL":
			if len(args) == 1 {
				leading = args[0].Float64()
			}
		case "Tm":
			if len(args) == 6 {
				lineX, lineY = args[4].Float64(), args[5].Float64()
				curX, curY = lineX, lineY
			}
		case "Td", "TD":
			if len(args) == 2 {
				if op == "TD" {
					leading = -args[1].Float64()
				}
				lineX += args[0].Float64()
				lineY += args[1].Float64()
				curX, curY = lineX, lineY
			}
		case "T*":
			lineY -= leading
			curX, curY = lineX, lineY
		case "'":
			if len(args) == 1 {
				lineY -= leading
				curX, curY = lineX, lineY
				appendText(enc.Decode(args[0].RawString()))
			}
		case "\"":
			if len(args) == 3 {
				lineY -= leading
				curX, curY = lineX, lineY
				appendText(enc.Decode(args[2].RawString()))
			}
		case "Tj":
			if len(args) == 1 {
				appendText(enc.Decode(args[0].RawString()))
			}
		case "TJ":
			if len(args) == 1 {
				v := args[0]
				for i := 0; i < v.Len(); i++ {
					if x := v.Index(i); x.Kind() == dpdf.String {
						appendText(enc.Decode(x.RawString()))
					}
				}
			}
		}
	})
	if len(frags) == 0 {
		return nil, errors.New("no text")
	}

	// 按Y聚行：容差取行内字号的35%（且不超过3pt）——小字号密排文档按实际字号聚行，
	// 避免固定容差把相邻行并成一行（表现为还原视图文字错乱）
	sort.SliceStable(frags, func(i, j int) bool { return frags[i].y > frags[j].y })
	type rowT struct {
		y     float64
		size  float64
		frags []pdfTextFrag
	}
	var rows []rowT
	for _, f := range frags {
		if len(rows) > 0 {
			last := &rows[len(rows)-1]
			tol := math.Min(last.size*0.35, 3.0)
			if math.Abs(f.y-last.y) <= tol {
				last.frags = append(last.frags, f)
				if f.size > last.size {
					last.size = f.size
				}
				continue
			}
		}
		rows = append(rows, rowT{y: f.y, size: f.size, frags: []pdfTextFrag{f}})
	}
	lines := make([]TextLine, 0, len(rows))
	for _, r := range rows {
		sort.Slice(r.frags, func(i, j int) bool { return r.frags[i].x < r.frags[j].x })
		var b strings.Builder
		size := 0.0
		for _, f := range r.frags {
			b.WriteString(f.s)
			if f.size > size {
				size = f.size
			}
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			lines = append(lines, TextLine{X: r.frags[0].x, Y: r.y, Size: size, Text: s})
		}
	}
	return lines, nil
}

// DecodePDFInput PDF统一入口：优先提取页面图像（扫描型走OCR）；
// 无内嵌图像时回退文本层提取（数字版直接取文字，毫秒级）
func DecodePDFInput(data []byte, maxPixels int64) (imgs []*Image, textPages []TextPage, err error) {
	imgs, _, err = ExtractPDFPages(data, maxPixels)
	if err == nil && len(imgs) > 0 {
		return imgs, nil, nil
	}
	if tp, terr := ExtractPDFTextPages(data); terr == nil {
		return nil, tp, nil
	} else if strings.Contains(terr.Error(), "无法解码") {
		return nil, nil, terr // 文本层存在但为乱码：该错误信息更具指导性
	}
	return nil, nil, err // 返回原始图像提取错误（含"矢量/文本型"等说明）
}
