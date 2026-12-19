// Package buildinfo 提供构建信息，由构建脚本通过
// -ldflags "-X oci-help/internal/buildinfo.Version=..." 注入。
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// fallbackVersion 是既没有 -ldflags 注入、也无法从 Go 构建信息读取版本时的回退版本。
const fallbackVersion = "v0.1.0"

// 构建信息。Makefile 会通过 -ldflags 注入，有 git tag 时 Version 以 tag 为准；
// 直接 go build（未注入）时，init 会从 Go 自动写入的 VCS 构建信息读取版本
// （Go 1.27+ 有 tag 时为 tag，如 v0.1.0；工作区有改动时为 v0.1.0+dirty）。
var (
	Version   = ""
	Commit    = ""
	BuildTime = ""
)

func init() {
	if Version == "" {
		Version = versionFromBuildInfo()
	}
	if Version == "" {
		Version = fallbackVersion
	}
}

// versionFromBuildInfo 从 Go 自动写入的构建信息中读取主模块版本。
// 读不到（未启用 VCS stamping 或旧版 Go 返回 "(devel)"）时返回空串。
func versionFromBuildInfo() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return normalizeVersion(bi.Main.Version)
}

// normalizeVersion 过滤非版本值，并去掉 +dirty 等构建元数据，版本号以 tag 为准。
func normalizeVersion(v string) string {
	if v == "" || v == "(devel)" {
		return ""
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	return v
}
