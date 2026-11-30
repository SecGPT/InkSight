//go:build !linux

// Package mallopt 非 linux 平台 no-op：mallopt(M_TRIM/M_MMAP) 语义为 glibc 专属
// （musl 无害 no-op；darwin/windows 内存分配器不同），返回 false 表示无项生效。
package mallopt

// Apply 非 linux 平台无操作（返回 false, false——main 观测行据此跳过）。
func Apply() (trimSet, mmapSet bool) {
	return false, false
}

// Trim 非 linux 平台无操作（malloc_trim 为 glibc 专属）。
func Trim() {}
