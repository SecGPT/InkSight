// Package schema - errcode.go 业务错误码目录（唯一权威）
//
// code 为业务错误码，不与 HTTP 状态码复用：HTTP 状态表达传输层结果（4xx/5xx），
// code 表达业务语义，客户端按 code 分支处理。分段编排（5 位，万位为模块号）：
//
//	0              成功
//	10001~10999    通用（参数/路由/内部兜底）
//	20001~20999    识别（OCR 同步/流式/批量）
//	30001~30999    文件
//	40001~40999    识别历史
//	50001~50999    设置与系统
//
// 新增错误：在对应分段取未用号，同步补 ErrXxx 与默认文案（docs/02 错误码表同步）；
// 不得跨段挪用语义。响应写助手见 internal/app/handler/response.go。
package schema

import "net/http"

// 业务错误码（CodeOK=0 成功，其余按模块分段）
const (
	CodeOK = 0

	// 10xxx 通用
	CodeInvalidParam  = 10001 // 参数错误/请求体解析失败
	CodeRouteNotFound = 10003 // 接口不存在（路由未匹配）
	CodeInternal      = 10999 // 服务内部错误（兜底）

	// 20xxx 识别
	CodeOCRVersionInvalid = 20001 // 识别版本无效/模型未就绪
	CodeOCRFailed         = 20002 // 识别失败（推理/管线错误）
	CodeOCRBusy           = 20003 // 并发任务已达上限
	CodeOCRInputMissing   = 20004 // 缺少识别输入（file/hash 均未提供）
	CodeOCRFileTooLarge   = 20005 // 文件超过大小限制
	CodeOCRFileEmpty      = 20006 // 上传文件内容为空
	CodeOCRFileReadFail   = 20007 // 读取上传/已存储文件失败
	CodeOCRHashMiss       = 20008 // 秒传 hash 未命中
	CodeOCRDecodeFail     = 20009 // 输入解码失败（图片格式无法识别/PDF 解析失败）
	CodeOCRStreamFail     = 20010 // 流式响应不可用

	// 30xxx 文件
	CodeFileNotFound   = 30001 // 文件不存在
	CodeFileDeleteFail = 30002 // 文件删除失败
	CodeFileImageFail  = 30003 // 文件图像读取/编码失败
	CodeFilePageRange  = 30004 // 页码超出范围
	CodeFileSaveFail   = 30005 // 文件/图像保存失败

	// 40xxx 识别历史
	CodeHistoryNotFound   = 40001 // 识别记录不存在
	CodeHistorySaveFail   = 40002 // 识别记录保存失败（含人工修正）
	CodeHistoryDeleteFail = 40003 // 识别记录删除失败

	// 50xxx 设置与系统
	CodeSettingsInvalid = 50001 // 设置项无效（未知字段/取值非法）
)

// ErrDef 业务错误定义：业务码 + HTTP 状态 + 默认文案（纯数据，无方法）
type ErrDef struct {
	Code    int
	HTTP    int
	Message string
}

// 错误目录：按分段编排，文案为缺省提示（与 docs/02 错误码表保持同步）
var (
	ErrInvalidParam  = ErrDef{CodeInvalidParam, http.StatusBadRequest, "参数错误"}
	ErrRouteNotFound = ErrDef{CodeRouteNotFound, http.StatusNotFound, "接口不存在"}
	ErrInternal      = ErrDef{CodeInternal, http.StatusInternalServerError, "服务内部错误"}

	ErrOCRVersionInvalid = ErrDef{CodeOCRVersionInvalid, http.StatusBadRequest, "识别版本无效"}
	ErrOCRFailed         = ErrDef{CodeOCRFailed, http.StatusInternalServerError, "识别失败"}
	ErrOCRBusy           = ErrDef{CodeOCRBusy, http.StatusTooManyRequests, "并发任务已达上限，请稍后重试"}
	ErrOCRInputMissing   = ErrDef{CodeOCRInputMissing, http.StatusBadRequest, "请提供 file（上传）或 hash（秒传）参数"}
	ErrOCRFileTooLarge   = ErrDef{CodeOCRFileTooLarge, http.StatusBadRequest, "文件超过大小限制"}
	ErrOCRFileEmpty      = ErrDef{CodeOCRFileEmpty, http.StatusBadRequest, "文件内容为空"}
	ErrOCRFileReadFail   = ErrDef{CodeOCRFileReadFail, http.StatusInternalServerError, "读取文件失败"}
	ErrOCRHashMiss       = ErrDef{CodeOCRHashMiss, http.StatusNotFound, "服务器不存在该文件（hash未命中），请改用上传模式"}
	ErrOCRDecodeFail     = ErrDef{CodeOCRDecodeFail, http.StatusBadRequest, "文件解码失败"}
	ErrOCRStreamFail     = ErrDef{CodeOCRStreamFail, http.StatusInternalServerError, "流式响应不可用"}

	ErrFileNotFound   = ErrDef{CodeFileNotFound, http.StatusNotFound, "文件不存在"}
	ErrFileDeleteFail = ErrDef{CodeFileDeleteFail, http.StatusNotFound, "文件不存在或删除失败"}
	ErrFileImageFail  = ErrDef{CodeFileImageFail, http.StatusInternalServerError, "读取图片失败"}
	ErrFilePageRange  = ErrDef{CodeFilePageRange, http.StatusNotFound, "页码超出范围"}
	ErrFileSaveFail   = ErrDef{CodeFileSaveFail, http.StatusInternalServerError, "文件保存失败"}

	ErrHistoryNotFound   = ErrDef{CodeHistoryNotFound, http.StatusNotFound, "记录不存在"}
	ErrHistorySaveFail   = ErrDef{CodeHistorySaveFail, http.StatusInternalServerError, "保存失败"}
	ErrHistoryDeleteFail = ErrDef{CodeHistoryDeleteFail, http.StatusInternalServerError, "删除失败"}

	ErrSettingsInvalid = ErrDef{CodeSettingsInvalid, http.StatusBadRequest, "设置项无效"}
)
