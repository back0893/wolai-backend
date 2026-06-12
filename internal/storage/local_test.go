package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupTestStorage 创建临时目录作为存储路径
func setupTestStorage(t *testing.T) *LocalStorage {
	t.Helper()
	basePath := t.TempDir()
	return NewLocalStorage(basePath)
}

// TestSaveAndRead 测试文件的保存和读取
func TestSaveAndRead(t *testing.T) {
	s := setupTestStorage(t)

	content := "hello world, this is a test document"
	reader := strings.NewReader(content)

	hash, err := s.Save(reader)
	if err != nil {
		t.Fatalf("Save 失败: %v", err)
	}

	// 验证哈希值是否正确
	expectedHash := sha256Hex(content)
	if hash != expectedHash {
		t.Errorf("哈希值不匹配\n  got:  %s\n  want: %s", hash, expectedHash)
	}

	// 验证文件是否存在于磁盘
	filePath := filepath.Join(s.basePath, hash)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.Fatal("文件未保存到磁盘")
	}

	// 读取文件并验证内容
	reader2, size, err := s.Read(hash)
	if err != nil {
		t.Fatalf("Read 失败: %v", err)
	}
	defer reader2.Close()

	if size != int64(len(content)) {
		t.Errorf("文件大小不匹配: got %d, want %d", size, len(content))
	}

	data, err := io.ReadAll(reader2)
	if err != nil {
		t.Fatalf("读取文件内容失败: %v", err)
	}
	if string(data) != content {
		t.Errorf("文件内容不匹配\n  got:  %s\n  want: %s", string(data), content)
	}
}

// TestSaveDuplicate 测试相同内容保存两次（文件已存在，返回相同哈希）
func TestSaveDuplicate(t *testing.T) {
	s := setupTestStorage(t)

	content := "deduplicated content"
	hash1, err := s.Save(strings.NewReader(content))
	if err != nil {
		t.Fatalf("第一次 Save 失败: %v", err)
	}

	hash2, err := s.Save(strings.NewReader(content))
	if err != nil {
		t.Fatalf("第二次 Save 失败: %v", err)
	}

	if hash1 != hash2 {
		t.Errorf("相同内容的哈希值应相同: got %s 和 %s", hash1, hash2)
	}

	// 验证磁盘上只有一个文件
	entries, _ := os.ReadDir(s.basePath)
	if len(entries) != 1 {
		t.Errorf("磁盘上应有 1 个文件，got %d", len(entries))
	}
}

// TestSaveLargeContent 测试较大的内容，确保流式计算正常工作
func TestSaveLargeContent(t *testing.T) {
	s := setupTestStorage(t)

	// 生成 1MB 的测试数据
	content := strings.Repeat("ABCDEFGHIJ", 100*1024) // 约 1MB
	reader := strings.NewReader(content)

	hash, err := s.Save(reader)
	if err != nil {
		t.Fatalf("Save 大文件失败: %v", err)
	}

	expectedHash := sha256Hex(content)
	if hash != expectedHash {
		t.Errorf("大文件哈希值不匹配")
	}

	// 验证文件大小
	filePath := filepath.Join(s.basePath, hash)
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatal("大文件未保存到磁盘")
	}
	if info.Size() != int64(len(content)) {
		t.Errorf("大文件大小不匹配: got %d, want %d", info.Size(), len(content))
	}
}

// TestReadNonExistent 测试读取不存在的文件
func TestReadNonExistent(t *testing.T) {
	s := setupTestStorage(t)

	_, _, err := s.Read("non-existent-hash-1234567890abcdef")
	if err == nil {
		t.Fatal("读取不存在的文件应返回错误")
	}
}

// TestSaveBinaryContent 测试二进制文件（非文本）
func TestSaveBinaryContent(t *testing.T) {
	s := setupTestStorage(t)

	// 构造二进制数据
	binaryData := []byte{0x00, 0x01, 0x02, 0xFF, 0xFE, 0xFD, 0xAB, 0xCD}
	reader := bytes.NewReader(binaryData)

	hash, err := s.Save(reader)
	if err != nil {
		t.Fatalf("Save 二进制数据失败: %v", err)
	}

	expectedHash := sha256Hex(string(binaryData))
	if hash != expectedHash {
		t.Errorf("二进制文件哈希值不匹配")
	}

	// 读取验证
	reader2, size, err := s.Read(hash)
	if err != nil {
		t.Fatalf("Read 二进制文件失败: %v", err)
	}
	defer reader2.Close()

	if size != int64(len(binaryData)) {
		t.Errorf("二进制文件大小不匹配: got %d, want %d", size, len(binaryData))
	}

	data, err := io.ReadAll(reader2)
	if err != nil {
		t.Fatalf("读取二进制文件内容失败: %v", err)
	}
	if !bytes.Equal(data, binaryData) {
		t.Errorf("二进制文件内容不匹配")
	}
}

// TestCalculateHash 测试 CalculateHash 独立函数
func TestCalculateHash(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"空内容", ""},
		{"普通文本", "hello world"},
		{"中文文本", "你好，世界！"},
		{"特殊字符", "!@#$%^&*()_+\n\t"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hash, err := CalculateHash(strings.NewReader(tt.content))
			if err != nil {
				t.Fatalf("CalculateHash 失败: %v", err)
			}

			expected := sha256Hex(tt.content)
			if hash != expected {
				t.Errorf("哈希值不匹配\n  got:  %s\n  want: %s", hash, expected)
			}
		})
	}
}

// TestSaveEmptyContent 测试保存空文件
func TestSaveEmptyContent(t *testing.T) {
	s := setupTestStorage(t)

	hash, err := s.Save(strings.NewReader(""))
	if err != nil {
		t.Fatalf("Save 空内容失败: %v", err)
	}

	expectedHash := sha256Hex("")
	if hash != expectedHash {
		t.Errorf("空内容哈希值不匹配: got %s, want %s", hash, expectedHash)
	}
}

// TestSaveAndReadConsistency 多次保存和读取，验证一致性
func TestSaveAndReadConsistency(t *testing.T) {
	s := setupTestStorage(t)

	files := map[string]string{
		"file1": "content alpha",
		"file2": "content beta",
		"file3": "content gamma",
	}

	hashes := make(map[string]string)
	for name, content := range files {
		hash, err := s.Save(strings.NewReader(content))
		if err != nil {
			t.Fatalf("保存 %s 失败: %v", name, err)
		}
		hashes[name] = hash
	}

	// 验证每个文件的内容完整性
	for name, content := range files {
		hash := hashes[name]
		reader, _, err := s.Read(hash)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		defer reader.Close()

		data, _ := io.ReadAll(reader)
		if string(data) != content {
			t.Errorf("%s 内容不匹配: got %s, want %s", name, string(data), content)
		}
	}
}

// sha256Hex 辅助函数：计算字符串的 SHA256 十六进制值
func sha256Hex(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}
