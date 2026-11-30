// Package settings 定义运行时 KV 设置及其仓储端口。
package settings

// Setting 运行时设置项（持久化，重启保留）。
type Setting struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	UpdatedAt int64  `json:"updated_at"`
}
