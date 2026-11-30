package ocr

import "testing"

// TestTextReadableRatio 文本层质量检测：正常文本高占比、乱码低占比
func TestTextReadableRatio(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		min   float64 // 正常文本应达到的下限
		max   float64 // 乱码应低于的上限
	}{
		{"中文合同", []string{"合同编号：HT-2026-001", "甲方：某某科技有限公司", "第一条 合同期限自2026年1月1日起。"}, 0.95, 1.0},
		{"英文", []string{"This agreement is made between the two parties.", "Effective date: 2026-01-01."}, 0.99, 1.0},
		{"乱码(替换符/私用区/杂项符号)", []string{"=mJ\uFFFD\uFFFDN\uFFFDC$6\uFFFD.\uFFFD\uFFFD\u2666*\u2666@t\uFFFD\u2666*[]>\u2666\uFFFDQ>.\uFFFD0"}, 0.0, 0.7},
		{"全替换符", []string{"\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD"}, 0.0, 0.1},
		{"私用区", []string{"\uE000\uE001\uF8FF\uE123 \uE456"}, 0.0, 0.3},
	}
	for _, c := range cases {
		r := textReadableRatio(c.lines)
		if r < c.min || r > c.max {
			t.Errorf("%s: ratio=%.2f 不在预期区间[%.2f,%.2f]", c.name, r, c.min, c.max)
		}
	}
}
