// Package apperr 定义应用层可识别的错误类别；接口层据此映射业务错误码。
package apperr

// Kind 错误类别（不绑定 HTTP/业务码）。
type Kind string

const (
	InvalidParam    Kind = "invalid_param"
	InvalidVersion  Kind = "invalid_version"
	FileTooLarge    Kind = "file_too_large"
	FileEmpty       Kind = "file_empty"
	FileRead        Kind = "file_read"
	HashMiss        Kind = "hash_miss"
	InputMissing    Kind = "input_missing"
	DecodeFailed    Kind = "decode_failed"
	SaveFailed      Kind = "save_failed"
	Busy            Kind = "busy"
	NotFound        Kind = "not_found"
	Internal        Kind = "internal"
	SettingsInvalid Kind = "settings_invalid"
	StreamFailed    Kind = "stream_failed"
	RecognizeFailed Kind = "recognize_failed"
	PageRange       Kind = "page_range"
	ImageFailed     Kind = "image_failed"
	DeleteFailed    Kind = "delete_failed"
)

// Error 应用层错误：Kind 供接口层映射，Detail 为可安全展示的提示，Err 仅入日志。
type Error struct {
	Kind   Kind
	Detail string
	Err    error
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Kind)
}

func (e *Error) Unwrap() error { return e.Err }

// New 构造应用错误。
func New(kind Kind, detail string, err error) *Error {
	return &Error{Kind: kind, Detail: detail, Err: err}
}
