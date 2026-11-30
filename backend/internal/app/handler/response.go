// Package handler - response.go 响应写助手（OK/Fail 家族）。
// 响应结构与业务码目录在 internal/schema（纯数据零 HTTP 依赖），本文件持有 gin 写出逻辑。
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"inksight/backend/internal/application/apperr"
	"inksight/backend/internal/schema"
)

// OK 成功响应（Code=0，业务数据全部置于 Payload）
func OK(c *gin.Context, message string, payload interface{}) {
	c.JSON(http.StatusOK, schema.Response{Code: schema.CodeOK, Message: message, Payload: payload})
}

// Fail 失败响应（HTTP 状态表达传输层结果，code 为业务错误码；Payload 恒为 null）。
// 常规路径建议直接用 FailBiz / FailBizMsg
func Fail(c *gin.Context, httpStatus, code int, message string) {
	c.JSON(httpStatus, schema.Response{Code: code, Message: message})
}

// FailBiz 按错误目录响应；detail 非空时以「文案: detail」追加底层信息（如 err.Error()）
func FailBiz(c *gin.Context, e schema.ErrDef, detail ...string) {
	msg := e.Message
	if len(detail) > 0 && detail[0] != "" {
		msg += ": " + detail[0]
	}
	c.JSON(e.HTTP, schema.Response{Code: e.Code, Message: msg})
}

// FailBizMsg 以自定义文案响应（完全覆盖默认文案）
func FailBizMsg(c *gin.Context, e schema.ErrDef, message string) {
	c.JSON(e.HTTP, schema.Response{Code: e.Code, Message: message})
}

// FailApp 将应用层错误映射为既有业务错误码；fallback 用于上下文相关错误（如文件/记录不存在）。
func FailApp(c *gin.Context, err error, fallback schema.ErrDef) {
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		FailBiz(c, fallback)
		return
	}
	switch ae.Kind {
	case apperr.InvalidVersion:
		FailBizMsg(c, schema.ErrOCRVersionInvalid, ae.Detail)
	case apperr.FileTooLarge:
		FailBizMsg(c, schema.ErrOCRFileTooLarge, ae.Detail)
	case apperr.InputMissing:
		FailBiz(c, schema.ErrOCRInputMissing)
	case apperr.FileEmpty:
		FailBiz(c, schema.ErrOCRFileEmpty)
	case apperr.FileRead:
		FailBiz(c, schema.ErrOCRFileReadFail)
	case apperr.HashMiss:
		FailBiz(c, schema.ErrOCRHashMiss)
	case apperr.DecodeFailed:
		FailBizMsg(c, schema.ErrOCRDecodeFail, ae.Detail)
	case apperr.SaveFailed:
		FailBiz(c, schema.ErrFileSaveFail)
	case apperr.Busy:
		FailBiz(c, schema.ErrOCRBusy)
	case apperr.RecognizeFailed:
		FailBiz(c, fallback)
	case apperr.SettingsInvalid:
		FailBizMsg(c, schema.ErrSettingsInvalid, ae.Detail)
	case apperr.PageRange:
		FailBizMsg(c, schema.ErrFilePageRange, ae.Detail)
	case apperr.ImageFailed:
		FailBizMsg(c, schema.ErrFileImageFail, ae.Detail)
	default:
		FailBiz(c, fallback)
	}
}
