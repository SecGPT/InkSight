// Package schema 纯数据结构：统一响应体与业务错误码目录。
// 本包零 HTTP 框架依赖（不引入 gin），可被入站接口层与前端托管服务共用；
// 响应写助手（OK/Fail 家族）在 internal/app/handler，业务码分段约定见 errcode.go。
package schema

// Response 统一响应体结构
// 字段说明：
//   - Code: 业务状态码（0 成功；非 0 为业务错误码，分段见 errcode.go，不复用 HTTP 状态码）
//   - Message: 提示信息
//   - Payload: 响应数据
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Payload interface{} `json:"payload"`
}
