package ocr

import "encoding/json"

// MarshalBoxes 行结果序列化（用于历史记录持久化）。
func MarshalBoxes(boxes []TextBox) string {
	b, _ := json.Marshal(boxes)
	return string(b)
}

// UnmarshalBoxes 行结果反序列化；无效 JSON 返回空列表。
func UnmarshalBoxes(s string) []TextBox {
	var boxes []TextBox
	_ = json.Unmarshal([]byte(s), &boxes)
	return boxes
}
