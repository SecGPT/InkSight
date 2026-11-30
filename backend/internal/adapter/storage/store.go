// Package storage 提供基于本地文件系统的文件字节存储实现。
package storage

import (
	"os"
	"path/filepath"
	"strings"

	"inksight/backend/internal/domain/history"
)

// Store 本地文件存储，实现 history.FileStorage。
type Store struct{ root string }

// New 创建存储目录并返回文件存储。
func New(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) Save(hash string, data []byte, ext string) (string, error) {
	name := hash
	if e := strings.ToLower(strings.TrimPrefix(ext, ".")); e != "" && e != "jpeg" {
		name += "." + e
	} else if e == "jpeg" {
		name += ".jpg"
	}
	dst := filepath.Join(s.root, name)
	if _, err := os.Stat(dst); err == nil {
		return dst, nil // 秒传复用
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return "", err
	}
	return dst, os.Rename(tmp, dst)
}

// resolve 将存量路径归一化为存储根内文件路径。文件在根下平铺存放（Save 以
// hash 命名），历史记录可能残留项目重组前的旧布局前缀（storage/images/…），
// 取文件名重组即可兼容旧记录；Base 剥离目录成分，同时阻断目录穿越。
func (s *Store) resolve(path string) string {
	return filepath.Join(s.root, filepath.Base(path))
}

func (s *Store) Read(path string) ([]byte, error) {
	return os.ReadFile(s.resolve(path))
}

func (s *Store) Delete(path string) error {
	if path == "" {
		return nil
	}
	return os.Remove(s.resolve(path))
}

var _ history.FileStorage = (*Store)(nil)
