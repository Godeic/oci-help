package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathExplicit(t *testing.T) {
	const p = "/custom/path/oci-help.ini"
	if got := ResolvePath(p); got != p {
		t.Fatalf("ResolvePath(%q) = %q, want unchanged", p, got)
	}
}

func TestDataDir(t *testing.T) {
	dir := DataDir()
	if filepath.Base(dir) != DataDirName {
		t.Fatalf("DataDir() = %q, 末级目录应为 %q", dir, DataDirName)
	}
	if filepath.Dir(dir) != ExeDir() {
		t.Fatalf("DataDir() = %q, 应位于可执行文件目录 %q 下", dir, ExeDir())
	}
}

func TestMigrateLegacyDB(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "legacy")
	newDir := filepath.Join(root, "exe", DataDirName)
	newDB := filepath.Join(newDir, DBFileName)

	writeFile(t, filepath.Join(legacy, DBFileName), "db")
	writeFile(t, filepath.Join(legacy, DBFileName+"-wal"), "wal")
	writeFile(t, filepath.Join(legacy, DBFileName+"-shm"), "shm")
	writeFile(t, filepath.Join(legacy, "keys", "a.pem"), "key")

	if !MigrateLegacyDB(newDB, []string{legacy}) {
		t.Fatal("应迁移旧数据库")
	}
	for name, want := range map[string]string{
		DBFileName:          "db",
		DBFileName + "-wal": "wal",
		DBFileName + "-shm": "shm",
		"keys/a.pem":        "key",
	} {
		data, err := os.ReadFile(filepath.Join(newDir, name))
		if err != nil {
			t.Fatalf("迁移后缺少 %s: %v", name, err)
		}
		if string(data) != want {
			t.Fatalf("%s 内容 = %q, want %q", name, data, want)
		}
	}
	if _, err := os.Stat(filepath.Join(legacy, DBFileName)); !os.IsNotExist(err) {
		t.Fatalf("旧数据库应已移走, err=%v", err)
	}
	if MigrateLegacyDB(newDB, []string{legacy}) {
		t.Fatal("新数据库已存在时不应再次迁移")
	}
}

func TestMigrateLegacyDBSkipsWhenNewDBExists(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "legacy")
	newDir := filepath.Join(root, "exe", DataDirName)
	newDB := filepath.Join(newDir, DBFileName)

	writeFile(t, filepath.Join(legacy, DBFileName), "old")
	writeFile(t, newDB, "new")

	if MigrateLegacyDB(newDB, []string{legacy}) {
		t.Fatal("新数据库已存在时不应迁移")
	}
	data, err := os.ReadFile(newDB)
	if err != nil || string(data) != "new" {
		t.Fatalf("新数据库不应被覆盖: %q, err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(legacy, DBFileName)); err != nil {
		t.Fatalf("旧数据库应保留: %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
