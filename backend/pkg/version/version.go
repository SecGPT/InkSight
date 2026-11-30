// Package version 会意 InkSight 统一版本信息。
// 发布与日常构建均由 Makefile 通过 ldflags 注入：
//
//	-ldflags "-X inksight/backend/pkg/version.Version=1.2.0 \
//	          -X inksight/backend/pkg/version.Commit=$(git rev-parse --short HEAD) \
//	          -X inksight/backend/pkg/version.Branch=$(git rev-parse --abbrev-ref HEAD) \
//	          -X inksight/backend/pkg/version.BuildTime=$(TZ=Asia/Shanghai date '+%Y-%m-%dT%H:%M:%S%:z')"
//
// 同一二进制既作后端 API（inksight_server）也作前端托管（inksight_web），
// 因此该组信息对两端同时可见：--version/-v 输出、/v1/inksight/version（兼作存活探针）。
// 注意：-X 的包路径必须与 go.mod module + 目录完全一致，否则静默注入失败。
package version

import "strings"

// 注入字段（默认值仅用于未走 ldflags 的开发构建）。
var (
	// Version 语义化版本号。正式发布以 make pack 注入为准（VERSION=x.y.z）；
	// 此处默认值同时是 Makefile VERSION 的读取来源（sed 本行），改动需保持格式。
	Version = "1.0.0"
	// Commit 构建时的 git 短 sha（未注入时 unknown）。
	Commit = "unknown"
	// Branch 构建时的 git 分支名（未注入时 unknown）。
	Branch = "unknown"
	// BuildTime 构建时间（东八区 RFC3339，未注入时 unknown）。
	BuildTime = "unknown"
)

// Info 结构化版本信息（/v1/inksight/version 与前端展示共用）。
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Branch    string `json:"branch"`
	BuildTime string `json:"build_time"`
}

// Get 返回当前二进制内嵌的版本信息。
func Get() Info {
	return Info{Name: "InkSight", Version: Version, Commit: Commit, Branch: Branch, BuildTime: BuildTime}
}

// String 单行版（日志等紧凑场景）：
// 1.0.0 (a1b2c3d master 2026-10-21T15:00:00+08:00)；开发构建（未注入）仅显示版本号。
func String() string {
	s := Version
	if Commit != "" && Commit != "unknown" {
		s += " (" + Commit
		if Branch != "" && Branch != "unknown" {
			s += " " + Branch
		}
		if BuildTime != "" && BuildTime != "unknown" {
			s += " " + BuildTime
		}
		s += ")"
	}
	return s
}

// Block 多行版（CLI --version/-v 输出）：
//
//	InkSight 1.2.0
//
//	Branch: master
//	Commit: b2d2cfb
//	BuildTime: 2026-10-21T15:59:28+08:00
//
// 未注入的字段（unknown）整行省略；开发构建仅显示版本行。
func Block() string {
	info := Get()
	s := info.Name + " " + info.Version
	var lines []string
	if info.Branch != "" && info.Branch != "unknown" {
		lines = append(lines, "Branch: "+info.Branch)
	}
	if info.Commit != "" && info.Commit != "unknown" {
		lines = append(lines, "Commit: "+info.Commit)
	}
	if info.BuildTime != "" && info.BuildTime != "unknown" {
		lines = append(lines, "BuildTime: "+info.BuildTime)
	}
	if len(lines) == 0 {
		return s
	}
	return s + "\n\n" + strings.Join(lines, "\n")
}
