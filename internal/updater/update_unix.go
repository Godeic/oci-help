//go:build !windows

package updater

import (
	"os"
	"path/filepath"
	"syscall"
	"time"

	"oci-help/internal/config"
)

// installAndRestart 在类 Unix 系统上原地替换可执行文件，随后用新二进制重新执行自身。
func installAndRestart(newBin []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// 更新产生的临时文件统一放在 <程序目录>/data 下
	dir, err := config.EnsureDataDir()
	if err != nil {
		return err
	}
	base := filepath.Base(exe)
	tmp := filepath.Join(dir, base+".new")
	if err := os.WriteFile(tmp, newBin, 0o755); err != nil {
		return err
	}
	// 先备份旧文件，再原子替换（运行中的文件在 Unix 上允许被重命名/覆盖）。
	_ = os.Rename(exe, filepath.Join(dir, base+".old"))
	if err := os.Rename(tmp, exe); err != nil {
		return err
	}
	time.AfterFunc(time.Second, func() {
		if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
			os.Exit(0)
		}
	})
	return nil
}
