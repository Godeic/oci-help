package oci

import (
	"os"
	"path/filepath"
	"testing"

	"oci-help/internal/config"
	"oci-help/internal/store"
)

func TestResolveKeyFile(t *testing.T) {
	// 当前目录存在的文件原样返回
	if got := resolveKeyFile("account.go"); got != "account.go" {
		t.Fatalf("resolveKeyFile(account.go) = %q, want account.go", got)
	}

	dataDir, err := config.EnsureDataDir()
	if err != nil {
		t.Fatal(err)
	}
	name := "test-key-resolve.pem"
	path := filepath.Join(dataDir, name)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })

	// 旧记录里只剩 ./<文件名>，文件已放进 data/ 目录
	if got := resolveKeyFile("./" + name); got != path {
		t.Fatalf("resolveKeyFile(./%s) = %q, want %q", name, got, path)
	}
	// 配置写 ./data/<文件名>，但程序不是从程序目录启动
	if got := resolveKeyFile("./" + config.DataDirName + "/" + name); got != path {
		t.Fatalf("resolveKeyFile(./data/%s) = %q, want %q", name, got, path)
	}
}

// TestResolveTenantKeyFilePersists 回归：数据库里的旧路径找不到、但在 data 目录找到私钥时，
// 应把可用路径写回数据库。
func TestResolveTenantKeyFilePersists(t *testing.T) {
	dir := t.TempDir()
	db, err := store.OpenStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	oldDB := store.DB
	store.DB = db
	t.Cleanup(func() {
		store.DB = oldDB
		_ = db.Close()
	})

	tenant, err := store.DB.UpsertTenant(store.Tenant{
		Name: "acct", User: "u", Fingerprint: "f", Tenancy: "t", Region: "r",
		KeyFile: "./missing-old-key.pem",
	})
	if err != nil {
		t.Fatal(err)
	}

	dataDir, err := config.EnsureDataDir()
	if err != nil {
		t.Fatal(err)
	}
	name := "test-key-persist.pem"
	if err := os.WriteFile(filepath.Join(dataDir, name), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(dataDir, name)) })

	tenant.KeyFile = "./" + name // 旧路径失效，但同名文件已在 data 目录
	got := resolveTenantKeyFile(&tenant)
	want := "./" + config.DataDirName + "/" + name
	if got != want {
		t.Fatalf("resolveTenantKeyFile = %q, want %q", got, want)
	}
	if tenant.KeyFile != want {
		t.Fatalf("内存租户 KeyFile = %q, want %q", tenant.KeyFile, want)
	}
	saved, ok, err := store.DB.GetTenant(tenant.ID)
	if err != nil || !ok {
		t.Fatalf("读取租户失败: ok=%v err=%v", ok, err)
	}
	if saved.KeyFile != want {
		t.Fatalf("数据库 KeyFile = %q, want %q", saved.KeyFile, want)
	}
}
