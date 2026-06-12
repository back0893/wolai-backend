package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LocalStorage 本地文件存储
type LocalStorage struct {
	basePath string
}

// NewLocalStorage 创建 LocalStorage 实例
func NewLocalStorage(basePath string) *LocalStorage {
	return &LocalStorage{basePath: basePath}
}

// Save 保存文件并返回 SHA256 哈希值
// 使用流式计算，避免将大文件全部读入内存
func (s *LocalStorage) Save(reader io.Reader) (string, error) {
	hash := sha256.New()
	tee := io.TeeReader(reader, hash)

	// 写入临时文件
	tmpFile, err := os.CreateTemp(s.basePath, "upload-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	defer tmpFile.Close()

	if _, err := io.Copy(tmpFile, tee); err != nil {
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpFile.Close()

	hashHex := hex.EncodeToString(hash.Sum(nil))
	finalPath := filepath.Join(s.basePath, hashHex)

	// 如果目标文件已存在，删除临时文件
	if _, err := os.Stat(finalPath); err == nil {
		os.Remove(tmpFile.Name())
		return hashHex, nil
	}

	// 将临时文件重命名为最终路径
	if err := os.Rename(tmpFile.Name(), finalPath); err != nil {
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("failed to rename file: %w", err)
	}

	return hashHex, nil
}

// Read 读取文件，返回文件流、文件大小和错误
func (s *LocalStorage) Read(hash string) (io.ReadCloser, int64, error) {
	path := filepath.Join(s.basePath, hash)
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, fmt.Errorf("file not found: %s", hash)
		}
		return nil, 0, fmt.Errorf("failed to open file: %w", err)
	}

	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, fmt.Errorf("failed to stat file: %w", err)
	}

	return file, stat.Size(), nil
}

// CalculateHash 计算文件的 SHA256 哈希值（流式计算）
func CalculateHash(reader io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, reader); err != nil {
		return "", fmt.Errorf("failed to calculate hash: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
