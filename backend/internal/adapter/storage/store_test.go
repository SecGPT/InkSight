// store_test.go — 文件存储路径解析测试：历史旧布局路径兼容与目录穿越防护。
package storage

import (
	"os"
	"path/filepath"
	"testing"
)

// newTestStore 建临时存储根并写入一个文件，返回 store 与文件名。
func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	s, err := New(root)
	if err != nil {
		t.Fatalf("创建存储失败: %v", err)
	}
	name := "deadbeef.jpg"
	if err := os.WriteFile(filepath.Join(root, name), []byte("image-bytes"), 0644); err != nil {
		t.Fatalf("写入测试文件失败: %v", err)
	}
	return s, name
}

// TestReadLegacyLayoutPath 项目重组前入库的路径形如 storage/images/<hash>.jpg（不含当前根前缀），
// Read 必须按存储根内文件名解析，保证历史记录可读。
func TestReadLegacyLayoutPath(t *testing.T) {
	s, name := newTestStore(t)
	legacy := filepath.Join("storage", "images", name) // 旧布局相对路径
	data, err := s.Read(legacy)
	if err != nil {
		t.Fatalf("旧布局路径读取失败: %v", err)
	}
	if string(data) != "image-bytes" {
		t.Fatalf("读取内容不符: %q", data)
	}
}

// TestReadCurrentLayoutPath 当前布局路径（含根前缀）继续可读。
func TestReadCurrentLayoutPath(t *testing.T) {
	s, name := newTestStore(t)
	data, err := s.Read(filepath.Join(s.root, name))
	if err != nil {
		t.Fatalf("当前布局路径读取失败: %v", err)
	}
	if string(data) != "image-bytes" {
		t.Fatalf("读取内容不符: %q", data)
	}
}

// TestReadRejectsTraversal 穿越路径不得读出存储根之外的文件。
func TestReadRejectsTraversal(t *testing.T) {
	s, _ := newTestStore(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("top-secret"), 0644); err != nil {
		t.Fatalf("写入根外文件失败: %v", err)
	}
	if _, err := s.Read(filepath.Join("..", filepath.Base(outside))); err == nil {
		t.Fatal("穿越路径应报错")
	}
	// 绝对路径指向根外同样拒绝
	if _, err := s.Read(outside); err == nil {
		t.Fatal("根外绝对路径应报错")
	}
}

// TestDeleteLegacyLayoutPath 删除传入旧布局路径时，应删掉存储根内的真实文件。
func TestDeleteLegacyLayoutPath(t *testing.T) {
	s, name := newTestStore(t)
	legacy := filepath.Join("storage", "images", name)
	if err := s.Delete(legacy); err != nil {
		t.Fatalf("旧布局路径删除失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.root, name)); !os.IsNotExist(err) {
		t.Fatal("存储根内文件未被删除")
	}
}
