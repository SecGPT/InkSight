package settings

// Repository 设置仓储端口。
type Repository interface {
	All() ([]Setting, error)
	SaveSetting(s Setting) error
}
