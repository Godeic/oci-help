// Command oci-help 是甲骨文云（OCI）实例管理工具。
//
// 单个静态链接的 Go 二进制，内含两种形态：
//   - CLI 交互菜单（默认）
//   - 内嵌 Web 管理面板（-web / -addr，或配置 [web] enabled=1）
//
// 包结构与依赖关系见 doc.go。
package main

import (
	"flag"
	"fmt"
	"path/filepath"

	"oci-help/internal/applog"
	"oci-help/internal/cli"
	"oci-help/internal/config"
	"oci-help/internal/oci"
	"oci-help/internal/store"
	"oci-help/internal/task"
	"oci-help/internal/web"
)

func main() {
	var (
		configFilePath string
		dbFilePath     string
		flagWeb        bool
		webAddr        string
		noBrowser      bool
	)
	flag.StringVar(&configFilePath, "config", "", "配置文件路径 (默认 <程序目录>/data/oci-help.ini)")
	flag.StringVar(&configFilePath, "c", "", "配置文件路径 (默认 <程序目录>/data/oci-help.ini)")
	flag.StringVar(&dbFilePath, "db", "", "本地数据库路径 (默认 <程序目录>/data/oci-help.db)")
	flag.BoolVar(&flagWeb, "web", false, "启动 Web 管理界面")
	flag.BoolVar(&flagWeb, "w", false, "启动 Web 管理界面")
	flag.StringVar(&webAddr, "addr", "", "Web 监听地址, 例如 :8080 (默认取配置文件或 127.0.0.1:8080)")
	flag.BoolVar(&noBrowser, "no-browser", false, "启动 Web 界面时不自动打开浏览器")
	flag.Parse()

	// 程序产生的文件统一放在可执行文件同级目录的 data 文件夹下。
	if _, err := config.EnsureDataDir(); err != nil {
		applog.ErrExit("创建数据目录失败", err.Error())
	}

	// 未显式指定配置文件时使用 <程序目录>/data/oci-help.ini，
	// 旧位置（程序同级/当前目录）的 oci-help.ini 会自动迁移/复制到 data 下。
	configFilePath = config.ResolvePath(configFilePath)

	cfg, err := config.Load(configFilePath)
	if err != nil {
		applog.ErrExit("配置文件读取失败", err.Error()+"；可用 -c 指定配置文件路径")
	}
	config.C = cfg

	// 打开本地数据库（账号配置与抢机任务都持久化在此）。
	// 默认放在 <程序目录>/data/oci-help.db；旧版放在配置文件同目录的数据库会自动迁移过来。
	if dbFilePath == "" {
		dbFilePath = filepath.Join(config.DataDir(), config.DBFileName)
		config.MigrateLegacyDB(dbFilePath, []string{
			filepath.Dir(configFilePath),
			config.ExeDir(),
			".",
		})
	}
	cfg.DBPath = dbFilePath
	st, err := store.OpenStore(dbFilePath)
	if err != nil {
		applog.ErrExit("数据库打开失败", err.Error()+"；可用 -db 指定数据库路径")
	}
	store.DB = st

	// 首次运行：把 oci-help.ini 中的账号导入数据库（之后以数据库为准）。
	if err := importAccountsFromINI(); err != nil {
		applog.ErrExit("导入账号配置失败", err.Error())
	}

	if err := oci.LoadTenants(); err != nil {
		applog.ErrExit("读取账号配置失败", err.Error())
	}
	if len(oci.Tenants()) == 0 {
		applog.ErrExit("未找到正确的配置信息",
			"请在 "+configFilePath+" 中至少配置一个账号的 user/fingerprint/tenancy/region/key_file，"+
				"或在 Web 界面的「租户管理」中添加账号")
	}

	// 恢复本地数据库中持久化的抢机任务（断点续抢）。
	task.StartTaskManager()

	// 启动 Web：-web / -addr 优先，其次配置文件中的 web=1 / [web] enabled=1。
	web.Addr = webAddr
	web.NoBrowser = noBrowser
	if flagWeb || cfg.WebEnabled || webAddr != "" {
		if err := web.Run(); err != nil {
			applog.Errf("Web 服务启动失败", err.Error())
		}
		return
	}

	cli.Run()
}

// importAccountsFromINI 启动时把 oci-help.ini 中新增的账号导入数据库。
// 数据库中已有的同名账号保持不变（以数据库/Web 界面为准），只补充新增账号。
func importAccountsFromINI() error {
	tenants, err := store.DB.ListTenants()
	if err != nil {
		return err
	}
	existing := make(map[string]bool, len(tenants))
	for _, t := range tenants {
		existing[t.Name] = true
	}
	imported := 0
	for _, sec := range config.C.File.Sections() {
		if len(sec.ParentKeys()) != 0 {
			continue
		}
		name := sec.Name()
		if existing[name] {
			continue
		}
		user := sec.Key("user").Value()
		fingerprint := sec.Key("fingerprint").Value()
		tenancy := sec.Key("tenancy").Value()
		region := sec.Key("region").Value()
		keyFile := sec.Key("key_file").Value()
		if user == "" || fingerprint == "" || tenancy == "" || region == "" || keyFile == "" {
			continue
		}
		t := store.Tenant{
			Name:        name,
			User:        user,
			Fingerprint: fingerprint,
			Tenancy:     tenancy,
			Region:      region,
			KeyFile:     keyFile,
			KeyPassword: sec.Key("key_password").Value(),
			Proxy:       sec.Key("proxy").Value(),
		}
		if _, err := store.DB.UpsertTenant(t); err != nil {
			return err
		}
		existing[name] = true
		imported++
	}
	if imported > 0 {
		fmt.Printf("已从 %s 导入 %d 个新增账号配置到数据库 %s\n", config.C.FilePath, imported, config.C.DBPath)
	}
	return nil
}
