// Package config 负责读取 oci-help.ini 并提供进程级配置。
// 账号与任务等持久化数据以 SQLite 为准（见 internal/store），INI 仅用于：
//   - 首次运行导入账号配置
//   - [INSTANCE] 实例模板（全局模板 + 账号级子段）
//   - CLI/面板的全局参数（代理、Telegram、Web 监听等）
package config

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/ini.v1"
)

const (
	// ConfigFileName 是默认配置文件名。
	ConfigFileName = "oci-help.ini"
	// DBFileName 是默认数据库文件名。
	DBFileName = "oci-help.db"
	// DataDirName 是与可执行文件同级的程序数据目录名。
	DataDirName = "data"
	// IPsFilePrefix 是导出实例公共 IP 列表时的文件名前缀。
	IPsFilePrefix = "IPs"
)

// C 是进程级默认配置，由程序入口加载后赋值；各内部包只读使用。
var C *Config

// Oracle 是 oci-help.ini 账号段中的 API 签名凭证。
type Oracle struct {
	User         string `ini:"user"`
	Fingerprint  string `ini:"fingerprint"`
	Tenancy      string `ini:"tenancy"`
	Region       string `ini:"region"`
	Key_file     string `ini:"key_file"`
	Key_password string `ini:"key_password"`
}

// Instance 是创建实例所用的模板，来自 [INSTANCE] 及其子段。
type Instance struct {
	AvailabilityDomain     string  `ini:"availabilityDomain"`
	SSH_Public_Key         string  `ini:"ssh_authorized_key"`
	VcnDisplayName         string  `ini:"vcnDisplayName"`
	SubnetDisplayName      string  `ini:"subnetDisplayName"`
	Shape                  string  `ini:"shape"`
	OperatingSystem        string  `ini:"OperatingSystem"`
	OperatingSystemVersion string  `ini:"OperatingSystemVersion"`
	InstanceDisplayName    string  `ini:"instanceDisplayName"`
	Ocpus                  float32 `ini:"cpus"`
	MemoryInGBs            float32 `ini:"memoryInGBs"`
	Burstable              string  `ini:"burstable"`
	BootVolumeSizeInGBs    int64   `ini:"bootVolumeSizeInGBs"`
	Sum                    int32   `ini:"sum"`
	Each                   int32   `ini:"each"`
	Retry                  int32   `ini:"retry"`
	CloudInit              string  `ini:"cloud-init"`
	// RootPassword 是本次创建要设置的 root 密码（空 = 不设置密码，只靠 SSH 公钥登录）。
	// 抢机任务用它生成 cloud-init，并在抢到实例的通知里一并发送。
	RootPassword string `ini:"rootPassword"`
	MinTime      int32  `ini:"minTime"`
	MaxTime      int32  `ini:"maxTime"`
	// RetryMinTime / RetryMaxTime 是失败重试的等待区间（秒），随机取值；
	// <=0 时回退到 MinTime/MaxTime。仅作用于失败重试，不影响成功后的连创间隔。
	RetryMinTime int32 `ini:"retryMinTime"`
	RetryMaxTime int32 `ini:"retryMaxTime"`
}

// Config 是进程级配置快照。File 保留原始 INI 句柄，
// 供实例模板等按段读取（INI 即模板的唯一来源）。
type Config struct {
	FilePath string // INI 路径
	DBPath   string // SQLite 路径（入口加载后填充）

	Proxy string // 全局代理
	Cmd   string // 抢到实例后执行的命令（CLI 批量创建用）

	Token   string // Telegram bot token
	ChatID  string // Telegram chat_id
	Each    bool   // 是否逐台发送 Telegram 通知
	SendURL string // sendMessage 接口地址
	EditURL string // editMessageText 接口地址

	UpdateRepo string // 自动更新仓库（owner/name），空表示用默认值
	WebEnabled bool   // INI 是否启用 Web 面板（[web] enabled=1 或默认段 web=1）

	File *ini.File
}

// ExeDir 返回可执行文件所在目录（取不到时返回 "."）。
func ExeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// DataDir 返回程序数据目录：可执行文件同级目录下的 data 文件夹。
// 配置文件、数据库、上传的私钥、导出的 IP 列表等程序产生的文件都放在该目录。
func DataDir() string {
	return filepath.Join(ExeDir(), DataDirName)
}

// EnsureDataDir 确保数据目录存在并返回其路径。
func EnsureDataDir() (string, error) {
	dir := DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// DataFilePath 返回 data 目录下指定文件名的完整路径（自动创建 data 目录）。
func DataFilePath(name string) string {
	dir, err := EnsureDataDir()
	if err != nil {
		return filepath.Join(DataDir(), name)
	}
	return filepath.Join(dir, name)
}

// ResolvePath 解析配置文件路径。
// 显式指定（非空）时原样返回；未指定时默认使用 <可执行文件目录>/data/oci-help.ini。
// 若 data 下尚无配置：可执行文件同级的旧 oci-help.ini 会被移入 data；
// 当前目录的旧 oci-help.ini 会被复制到 data（不删除原文件，避免影响仓库内示例配置）。
func ResolvePath(p string) string {
	if p != "" {
		return p
	}
	dir, err := EnsureDataDir()
	if err != nil {
		dir = DataDir()
	}
	target := filepath.Join(dir, ConfigFileName)
	if fileExists(target) {
		return target
	}
	legacyExe := filepath.Join(ExeDir(), ConfigFileName)
	if fileExists(legacyExe) {
		if err := moveFile(legacyExe, target); err == nil {
			return target
		}
		return legacyExe
	}
	if fileExists(ConfigFileName) {
		if data, err := os.ReadFile(ConfigFileName); err == nil {
			if err := os.WriteFile(target, data, 0o600); err == nil {
				return target
			}
		}
		return ConfigFileName
	}
	return target
}

// MigrateLegacyDB 在新数据库文件尚不存在时，按顺序从旧目录把 oci-help.db（含 -wal/-shm）
// 以及 keys 私钥目录迁移到新数据库所在目录（即 data 目录），兼容旧版本升级。
// 返回是否发生了迁移。
func MigrateLegacyDB(newDBPath string, legacyDirs []string) bool {
	if fileExists(newDBPath) {
		return false
	}
	newDir := filepath.Dir(newDBPath)
	for _, dir := range legacyDirs {
		if dir == "" || sameDir(dir, newDir) {
			continue
		}
		legacyDB := filepath.Join(dir, filepath.Base(newDBPath))
		if !fileExists(legacyDB) {
			continue
		}
		if err := moveFile(legacyDB, newDBPath); err != nil {
			continue
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			moveIfExists(legacyDB+suffix, newDBPath+suffix)
		}
		moveDirIfMissing(filepath.Join(dir, "keys"), filepath.Join(newDir, "keys"))
		return true
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func sameDir(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

// moveFile 把 src 移动到 dst；跨盘移动失败时退化为复制后删除。
func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return err
	}
	return os.Remove(src)
}

func moveIfExists(src, dst string) {
	if fileExists(src) && !fileExists(dst) {
		_ = moveFile(src, dst)
	}
}

// moveDirIfMissing 把 src 目录下的文件迁移到 dst（目标已存在同名文件时跳过）。
func moveDirIfMissing(src, dst string) {
	if !dirExists(src) {
		return
	}
	if !dirExists(dst) {
		if err := os.Rename(src, dst); err == nil {
			return
		}
		_ = os.MkdirAll(dst, 0o700)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		moveIfExists(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name()))
	}
	_ = os.Remove(src) // 仅在已清空时成功
}

// Load 读取并解析配置文件。Telegram 配置优先取 [Telegram] 段，
// 为兼容旧配置，段不存在时回退到默认段顶部的 token/chat_id。
func Load(path string) (*Config, error) {
	cfg, err := ini.Load(path)
	if err != nil {
		return nil, err
	}
	c := &Config{FilePath: path, File: cfg, Each: true}

	def := cfg.Section(ini.DefaultSection)
	c.Proxy = def.Key("proxy").Value()
	c.Cmd = def.Key("cmd").Value()

	if tg, e := cfg.GetSection("Telegram"); e == nil {
		c.Token = tg.Key("token").Value()
		c.ChatID = tg.Key("chat_id").Value()
	}
	if c.Token == "" && c.ChatID == "" {
		c.Token = def.Key("token").Value()
		c.ChatID = def.Key("chat_id").Value()
	}
	if def.HasKey("EACH") {
		c.Each, _ = def.Key("EACH").Bool()
	}
	c.SendURL = "https://api.telegram.org/bot" + c.Token + "/sendMessage"
	c.EditURL = "https://api.telegram.org/bot" + c.Token + "/editMessageText"

	if sec := cfg.Section("update"); sec != nil {
		if v := strings.TrimSpace(sec.Key("repo").Value()); v != "" {
			c.UpdateRepo = v
		}
	}

	if sec := cfg.Section("web"); sec != nil {
		if enabled, _ := sec.Key("enabled").Bool(); enabled {
			c.WebEnabled = true
		}
	}
	if def.HasKey("web") {
		if b, err := def.Key("web").Bool(); err == nil && b {
			c.WebEnabled = true
		}
	}
	return c, nil
}

// InstanceTemplates 汇总全局 [INSTANCE] 与指定账号段（iniSec）下的实例模板。
// 只依赖 INI，不需要构造 OCI 客户端；iniSec 为 nil 时只返回全局模板。
func (c *Config) InstanceTemplates(iniSec *ini.Section) []*ini.Section {
	if c == nil || c.File == nil {
		return nil
	}
	var out []*ini.Section
	if base := c.File.Section("INSTANCE"); base != nil {
		out = append(out, base.ChildSections()...)
	}
	if iniSec != nil {
		out = append(out, iniSec.ChildSections()...)
	}
	return out
}
