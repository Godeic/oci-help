package main

import (
	"os"
	"path/filepath"
	"testing"

	"oci-help/internal/config"
	"oci-help/internal/store"
)

// TestImportAccountsFromINIAddsNewOnly 回归：数据库已有账号时，
// 配置文件里新增的账号也要导入；已有同名账号保持不变。
func TestImportAccountsFromINIAddsNewOnly(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	db, err := store.OpenStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	oldDB, oldCfg := store.DB, config.C
	store.DB = db
	t.Cleanup(func() {
		store.DB = oldDB
		config.C = oldCfg
		_ = db.Close()
	})

	iniPath := filepath.Join(dir, "oci-help.ini")
	writeINI := func(content string) {
		t.Helper()
		if err := os.WriteFile(iniPath, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(iniPath)
		if err != nil {
			t.Fatal(err)
		}
		cfg.DBPath = dbPath
		config.C = cfg
	}

	writeINI(`[acct1]
user=u1
fingerprint=f1
tenancy=t1
region=ap-tokyo-1
key_file=k1.pem
`)
	if err := importAccountsFromINI(); err != nil {
		t.Fatal(err)
	}
	if n, _ := store.DB.CountTenants(); n != 1 {
		t.Fatalf("首次导入后应有 1 个账号, got %d", n)
	}

	// 新增 acct2，同时修改 acct1 的 region（已有账号不应被 INI 覆盖）
	writeINI(`[acct1]
user=u1
fingerprint=f1
tenancy=t1
region=ap-singapore-1
key_file=k1.pem

[acct2]
user=u2
fingerprint=f2
tenancy=t2
region=us-sanjose-1
key_file=k2.pem
`)
	if err := importAccountsFromINI(); err != nil {
		t.Fatal(err)
	}
	tenants, err := store.DB.ListTenants()
	if err != nil {
		t.Fatal(err)
	}
	if len(tenants) != 2 {
		t.Fatalf("新增后应有 2 个账号, got %d: %+v", len(tenants), tenants)
	}
	byName := map[string]store.Tenant{}
	for _, x := range tenants {
		byName[x.Name] = x
	}
	if byName["acct1"].Region != "ap-tokyo-1" {
		t.Fatalf("已有账号不应被 INI 覆盖: %+v", byName["acct1"])
	}
	if byName["acct2"].Region != "us-sanjose-1" || byName["acct2"].KeyFile != "k2.pem" {
		t.Fatalf("新增账号字段异常: %+v", byName["acct2"])
	}
}
