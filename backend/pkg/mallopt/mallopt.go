//go:build linux

// Package mallopt glibc malloc 归还策略内建：
// 把 MMAP/TRIM 阈值钉在 glibc 出厂默认 128KB。显式设定的意义不是「调小」而是
// 「冻结」——glibc 默认在 free 大块 mmap 区后动态上调两阈值（上限 32MB），
// onnxruntime 的大块模型张量 free 后即滞留线程 arena 不归还 OS（模型释放后
// RES 高位不回落的根因）；钉住 = 关闭动态自适应，>128KB 分配走 mmap、
// free() 即 munmap、堆顶及时 trim。语义与等价 env（MALLOC_*_）完全一致
// ——env 已显式设置时跳过对应项（运维逃生口，env 优先）。进程级策略，main 在
// 模型加载前调用一次（早于一切 native 大块分配）。
package mallopt

/*
#include <malloc.h>
*/
import "C"
import "os"

// Threshold 定稿阈值 = glibc 出厂默认 128KB（实测：模型释放后 RES 从高位显著回落的根因修复）。
const Threshold = 131072

// env 键（尾下划线 = glibc per-call 覆盖语法，与启动 env 形式一致）。
const (
	envTrim = "MALLOC_TRIM_THRESHOLD_"
	envMmap = "MALLOC_MMAP_THRESHOLD_"
)

// Trim 一次性收顶：malloc_trim(0) 遍历全部 arena 把空闲区归还 OS。
// mallopt 钉阈值只管 free() 当时的堆顶修剪；onnxruntime 的模型内存 free 后
// 以碎片滞留在各线程 arena 中段，释放场景（空闲超时）以本函数兜底归还
// ——空闲态调用毫秒级无感知（实测：释放态 RSS 显著回落）。
func Trim() {
	C.malloc_trim(0)
}

// Apply 钉住两阈值并关闭 glibc 动态上调；env 已设置的项跳过（env 优先）。
// 返回 (trimSet, mmapSet)——main 据此打观测行（false = 该项由 env 接管）。
func Apply() (trimSet, mmapSet bool) {
	if os.Getenv(envTrim) == "" {
		C.mallopt(C.M_TRIM_THRESHOLD, Threshold)
		trimSet = true
	}
	if os.Getenv(envMmap) == "" {
		C.mallopt(C.M_MMAP_THRESHOLD, Threshold)
		mmapSet = true
	}
	return trimSet, mmapSet
}
