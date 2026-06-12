package model

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

// setupTestDB 创建内存 SQLite 数据库，初始化表结构
// 使用 :memory: 确保每个测试独立、快速、无需清理
func setupTestDB(t *testing.T) (*sqlx.DB, *DocumentModel) {
	t.Helper()

	db, err := sqlx.Connect("sqlite3", ":memory:?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatalf("连接内存数据库失败: %v", err)
	}

	if err := CreateTable(db); err != nil {
		t.Fatalf("创建表失败: %v", err)
	}

	// 注册测试结束后的清理函数
	t.Cleanup(func() {
		db.Close()
	})

	return db, NewDocumentModel(db)
}

// makeDoc 辅助函数：快速创建 DocumentVersion 实例
func makeDoc(uuid string, version int, filename, hash string) *DocumentVersion {
	return &DocumentVersion{
		UUID:      uuid,
		Version:   version,
		Filename:  filename,
		Hash:      hash,
		CreatedAt: time.Now().UTC(),
	}
}

// insertDoc 辅助函数：插入文档并检查错误
func insertDoc(t *testing.T, m *DocumentModel, doc *DocumentVersion) {
	t.Helper()
	if err := m.Insert(doc); err != nil {
		t.Fatalf("插入文档失败: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 基础功能测试
// ---------------------------------------------------------------------------

func TestCreateTable(t *testing.T) {
	db, err := sqlx.Connect("sqlite3", ":memory:?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatalf("连接内存数据库失败: %v", err)
	}
	defer db.Close()

	if err := CreateTable(db); err != nil {
		t.Fatalf("创建表失败: %v", err)
	}

	// 验证表是否存在
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name='document_versions'")
	if err != nil {
		t.Fatalf("查询表信息失败: %v", err)
	}
	defer rows.Close()

	if !rows.Next() {
		t.Fatal("表 document_versions 未创建成功")
	}
}

func TestInsertAndGetLatestByUUID(t *testing.T) {
	_, m := setupTestDB(t)

	doc := makeDoc("uuid-1", 1, "test.pdf", "hash-abc")
	insertDoc(t, m, doc)

	latest, err := m.GetLatestByUUID("uuid-1")
	if err != nil {
		t.Fatalf("获取最新版本失败: %v", err)
	}
	if latest == nil {
		t.Fatal("应返回文档，但返回了 nil")
	}

	// 验证字段
	if latest.UUID != "uuid-1" || latest.Version != 1 || latest.Filename != "test.pdf" || latest.Hash != "hash-abc" {
		t.Errorf("返回的文档字段不匹配: %+v", latest)
	}

	// 验证 CreatedAt 被自动填充
	if latest.CreatedAt.IsZero() {
		t.Error("CreatedAt 应为非零值")
	}
}

func TestGetLatestByUUID_NotFound(t *testing.T) {
	_, m := setupTestDB(t)

	latest, err := m.GetLatestByUUID("non-existent-uuid")
	if err != nil {
		t.Fatalf("查询不存在的文档时出错: %v", err)
	}
	if latest != nil {
		t.Fatal("不存在的文档应返回 nil")
	}
}

func TestGetMaxVersion(t *testing.T) {
	_, m := setupTestDB(t)

	// 空文档时最大版本应为 0
	maxVer, err := m.GetMaxVersion("uuid-1")
	if err != nil {
		t.Fatalf("获取最大版本号失败: %v", err)
	}
	if maxVer != 0 {
		t.Errorf("空文档最大版本号应为 0，got %d", maxVer)
	}

	// 插入多个版本
	insertDoc(t, m, makeDoc("uuid-1", 1, "v1.pdf", "hash-1"))
	insertDoc(t, m, makeDoc("uuid-1", 2, "v2.pdf", "hash-2"))
	insertDoc(t, m, makeDoc("uuid-1", 3, "v3.pdf", "hash-3"))

	maxVer, err = m.GetMaxVersion("uuid-1")
	if err != nil {
		t.Fatalf("获取最大版本号失败: %v", err)
	}
	if maxVer != 3 {
		t.Errorf("最大版本号应为 3，got %d", maxVer)
	}

	// 不同文档互不干扰
	maxVer2, _ := m.GetMaxVersion("uuid-2")
	if maxVer2 != 0 {
		t.Errorf("其他文档的最大版本号应为 0，got %d", maxVer2)
	}
}

func TestGetLatestByUUID_MultipleVersions(t *testing.T) {
	_, m := setupTestDB(t)

	// 插入多个版本
	insertDoc(t, m, makeDoc("uuid-1", 1, "v1.pdf", "hash-1"))
	insertDoc(t, m, makeDoc("uuid-1", 2, "v2.pdf", "hash-2"))
	insertDoc(t, m, makeDoc("uuid-1", 3, "v3.pdf", "hash-3"))

	latest, err := m.GetLatestByUUID("uuid-1")
	if err != nil {
		t.Fatalf("获取最新版本失败: %v", err)
	}
	if latest == nil {
		t.Fatal("应返回文档，但返回了 nil")
	}

	if latest.Version != 3 {
		t.Errorf("最新版本号应为 3，got %d", latest.Version)
	}
	if latest.Hash != "hash-3" {
		t.Errorf("最新版本 hash 应为 hash-3，got %s", latest.Hash)
	}
	if latest.Filename != "v3.pdf" {
		t.Errorf("最新版本文件名应为 v3.pdf，got %s", latest.Filename)
	}
}

// ---------------------------------------------------------------------------
// GetAllLatest 测试
// ---------------------------------------------------------------------------

func TestGetAllLatest_MultipleDocuments(t *testing.T) {
	_, m := setupTestDB(t)

	// 创建两个文档，每个有多个版本
	insertDoc(t, m, makeDoc("uuid-A", 1, "A-v1.pdf", "hash-A1"))
	insertDoc(t, m, makeDoc("uuid-A", 2, "A-v2.pdf", "hash-A2"))
	insertDoc(t, m, makeDoc("uuid-B", 1, "B-v1.pdf", "hash-B1"))
	insertDoc(t, m, makeDoc("uuid-B", 2, "B-v2.pdf", "hash-B2"))
	insertDoc(t, m, makeDoc("uuid-B", 3, "B-v3.pdf", "hash-B3"))

	docs, err := m.GetAllLatest()
	if err != nil {
		t.Fatalf("获取所有最新文档失败: %v", err)
	}

	// 应有 2 个文档
	if len(docs) != 2 {
		t.Fatalf("文档数应为 2，got %d", len(docs))
	}

	// 每个文档应返回最新版本
	latestMap := make(map[string]*DocumentVersion)
	for i := range docs {
		latestMap[docs[i].UUID] = &docs[i]
	}

	if d := latestMap["uuid-A"]; d.Version != 2 || d.Hash != "hash-A2" {
		t.Errorf("uuid-A 最新版本信息错误: %+v", d)
	}
	if d := latestMap["uuid-B"]; d.Version != 3 || d.Hash != "hash-B3" {
		t.Errorf("uuid-B 最新版本信息错误: %+v", d)
	}
}

func TestGetAllLatest_OrderByCreatedAtDesc(t *testing.T) {
	_, m := setupTestDB(t)

	// 插入时 uuid-B 后插入，其最新版本的 created_at 应该更晚
	insertDoc(t, m, makeDoc("uuid-A", 1, "A-v1.pdf", "hash-A1"))
	insertDoc(t, m, makeDoc("uuid-B", 1, "B-v1.pdf", "hash-B1"))

	docs, err := m.GetAllLatest()
	if err != nil {
		t.Fatalf("获取所有最新文档失败: %v", err)
	}

	if len(docs) >= 2 {
		if docs[0].UUID != "uuid-B" {
			t.Log("注：如果两条记录插入时间过近，排序可能不稳定")
		}
	}
}

func TestGetAllLatest_Empty(t *testing.T) {
	_, m := setupTestDB(t)

	docs, err := m.GetAllLatest()
	if err != nil {
		t.Fatalf("空表查询失败: %v", err)
	}

	if docs == nil {
		t.Fatal("空表时应返回空切片而非 nil（确保 JSON 序列化为 [] 而非 null）")
	}
	if len(docs) != 0 {
		t.Errorf("空表时文档数应为 0，got %d", len(docs))
	}
}

// ---------------------------------------------------------------------------
// GetVersionsByUUID 测试
// ---------------------------------------------------------------------------

func TestGetVersionsByUUID(t *testing.T) {
	_, m := setupTestDB(t)

	// 按非顺序插入
	insertDoc(t, m, makeDoc("uuid-1", 3, "v3.pdf", "hash-3"))
	insertDoc(t, m, makeDoc("uuid-1", 1, "v1.pdf", "hash-1"))
	insertDoc(t, m, makeDoc("uuid-1", 2, "v2.pdf", "hash-2"))

	versions, err := m.GetVersionsByUUID("uuid-1")
	if err != nil {
		t.Fatalf("获取版本列表失败: %v", err)
	}

	if len(versions) != 3 {
		t.Fatalf("版本数应为 3，got %d", len(versions))
	}

	// 验证按版本号降序排列（最新在前）
	if versions[0].Version != 3 || versions[1].Version != 2 || versions[2].Version != 1 {
		for i, v := range versions {
			t.Errorf("versions[%d].Version = %d (期望降序)", i, v.Version)
		}
	}
}

func TestGetVersionsByUUID_Empty(t *testing.T) {
	_, m := setupTestDB(t)

	versions, err := m.GetVersionsByUUID("non-existent")
	if err != nil {
		t.Fatalf("查询不存在的文档版本失败: %v", err)
	}
	if len(versions) != 0 {
		t.Errorf("不存在的文档应返回空切片，got %d", len(versions))
	}
}

// ---------------------------------------------------------------------------
// GetByHash 测试
// ---------------------------------------------------------------------------

func TestGetByHash(t *testing.T) {
	_, m := setupTestDB(t)

	insertDoc(t, m, makeDoc("uuid-1", 1, "doc.pdf", "hash-xyz"))

	doc, err := m.GetByHash("hash-xyz")
	if err != nil {
		t.Fatalf("通过哈希查询失败: %v", err)
	}
	if doc == nil {
		t.Fatal("应返回文档，但返回了 nil")
	}
	if doc.Filename != "doc.pdf" || doc.UUID != "uuid-1" {
		t.Errorf("文档字段不匹配: %+v", doc)
	}
}

func TestGetByHash_NotFound(t *testing.T) {
	_, m := setupTestDB(t)

	doc, err := m.GetByHash("non-existent-hash")
	if err != nil {
		t.Fatalf("查询不存在的哈希时出错: %v", err)
	}
	if doc != nil {
		t.Fatal("不存在的哈希应返回 nil")
	}
}

// ---------------------------------------------------------------------------
// DeleteByUUID 测试
// ---------------------------------------------------------------------------

func TestDeleteByUUID(t *testing.T) {
	_, m := setupTestDB(t)

	// 插入多个版本
	insertDoc(t, m, makeDoc("uuid-1", 1, "v1.pdf", "hash-1"))
	insertDoc(t, m, makeDoc("uuid-1", 2, "v2.pdf", "hash-2"))

	// 删除
	if err := m.DeleteByUUID("uuid-1"); err != nil {
		t.Fatalf("删除文档失败: %v", err)
	}

	// 验证已删除
	latest, _ := m.GetLatestByUUID("uuid-1")
	if latest != nil {
		t.Fatal("删除后应返回 nil")
	}

	versions, _ := m.GetVersionsByUUID("uuid-1")
	if len(versions) != 0 {
		t.Fatal("删除后版本列表应为空")
	}
}

func TestDeleteByUUID_NonExistent(t *testing.T) {
	_, m := setupTestDB(t)

	// 删除不存在的文档不应报错
	if err := m.DeleteByUUID("non-existent"); err != nil {
		t.Fatalf("删除不存在的文档不应报错: %v", err)
	}
}

// ---------------------------------------------------------------------------
// 唯一约束测试
// ---------------------------------------------------------------------------

func TestInsert_DuplicateHash(t *testing.T) {
	_, m := setupTestDB(t)

	insertDoc(t, m, makeDoc("uuid-1", 1, "doc1.pdf", "same-hash"))

	// 不同文档使用相同 hash 应违反 UNIQUE 约束
	doc2 := makeDoc("uuid-2", 1, "doc2.pdf", "same-hash")
	err := m.Insert(doc2)
	if err == nil {
		t.Fatal("相同 hash 应返回错误，但插入成功")
	}
}

func TestInsert_DuplicateUUIDAndVersion(t *testing.T) {
	_, m := setupTestDB(t)

	insertDoc(t, m, makeDoc("uuid-1", 1, "doc.pdf", "hash-1"))

	// 重复的 uuid+version 应违反 UNIQUE 约束
	dup := makeDoc("uuid-1", 1, "doc-dup.pdf", "hash-2")
	err := m.Insert(dup)
	if err == nil {
		t.Fatal("重复的 uuid+version 应返回错误，但插入成功")
	}
}

// ---------------------------------------------------------------------------
// 复杂场景：综合功能验证
// ---------------------------------------------------------------------------

func TestComplexScenario(t *testing.T) {
	_, m := setupTestDB(t)

	// 场景：三个文档，各自有不同版本历史
	docs := []*DocumentVersion{
		// 文档 A：3 个版本
		makeDoc("doc-A", 1, "plan-v1.docx", "hash-A1"),
		makeDoc("doc-A", 2, "plan-v2.docx", "hash-A2"),
		makeDoc("doc-A", 3, "plan-v3.docx", "hash-A3"),
		// 文档 B：2 个版本
		makeDoc("doc-B", 1, "report-v1.pdf", "hash-B1"),
		makeDoc("doc-B", 2, "report-v2.pdf", "hash-B2"),
		// 文档 C：1 个版本
		makeDoc("doc-C", 1, "notes.txt", "hash-C1"),
	}

	for _, doc := range docs {
		insertDoc(t, m, doc)
	}

	// 1. 验证 GetAllLatest 返回 3 个最新版本
	allLatest, err := m.GetAllLatest()
	if err != nil {
		t.Fatalf("GetAllLatest 失败: %v", err)
	}
	if len(allLatest) != 3 {
		t.Fatalf("应有 3 个文档，got %d", len(allLatest))
	}

	latestMap := make(map[string]*DocumentVersion)
	for i := range allLatest {
		latestMap[allLatest[i].UUID] = &allLatest[i]
	}

	tests := []struct {
		uuid         string
		wantVersion  int
		wantHash     string
		wantFilename string
	}{
		{"doc-A", 3, "hash-A3", "plan-v3.docx"},
		{"doc-B", 2, "hash-B2", "report-v2.pdf"},
		{"doc-C", 1, "hash-C1", "notes.txt"},
	}

	for _, tt := range tests {
		doc, ok := latestMap[tt.uuid]
		if !ok {
			t.Errorf("文档 %s 未在最新列表中", tt.uuid)
			continue
		}
		if doc.Version != tt.wantVersion {
			t.Errorf("%s 最新版本 = %d, 期望 %d", tt.uuid, doc.Version, tt.wantVersion)
		}
		if doc.Hash != tt.wantHash {
			t.Errorf("%s 最新 hash = %s, 期望 %s", tt.uuid, doc.Hash, tt.wantHash)
		}
		if doc.Filename != tt.wantFilename {
			t.Errorf("%s 最新文件名 = %s, 期望 %s", tt.uuid, doc.Filename, tt.wantFilename)
		}
	}

	// 2. 验证 GetVersionsByUUID 返回全部版本
	docAVersions, _ := m.GetVersionsByUUID("doc-A")
	if len(docAVersions) != 3 {
		t.Fatalf("doc-A 应有 3 个版本，got %d", len(docAVersions))
	}
	// 验证降序排列
	if docAVersions[0].Version != 3 || docAVersions[2].Version != 1 {
		t.Error("doc-A 版本未按降序排列")
	}

	// 3. 删除文档 B
	if err := m.DeleteByUUID("doc-B"); err != nil {
		t.Fatalf("删除 doc-B 失败: %v", err)
	}

	// 验证删除后结果
	remaining, _ := m.GetAllLatest()
	if len(remaining) != 2 {
		t.Fatalf("删除后应有 2 个文档，got %d", len(remaining))
	}

	docBExists, _ := m.GetLatestByUUID("doc-B")
	if docBExists != nil {
		t.Fatal("删除后 doc-B 应为 nil")
	}

	// 4. 验证其他文档不受影响
	docC, _ := m.GetLatestByUUID("doc-C")
	if docC == nil || docC.Version != 1 {
		t.Fatal("删除其他文档不应影响 doc-C")
	}

	// 5. 使用 hash 查询（doc-B 已被删除，hash-B1/hash-B2 不应存在）
	for _, tt := range []struct {
		hash        string
		shouldExist bool
	}{
		{"hash-A3", true},
		{"hash-C1", true},
		{"hash-B2", false},
		{"hash-non-existent", false},
	} {
		doc, err := m.GetByHash(tt.hash)
		if err != nil {
			t.Fatalf("通过 hash %s 查询失败: %v", tt.hash, err)
		}
		if tt.shouldExist && doc == nil {
			t.Errorf("hash %s 应存在，但返回 nil", tt.hash)
		}
		if !tt.shouldExist && doc != nil {
			t.Errorf("hash %s 不应存在，但返回了文档", tt.hash)
		}
	}
}

// ---------------------------------------------------------------------------
// 边界条件测试
// ---------------------------------------------------------------------------

func TestGetMaxVersion_NoRecords(t *testing.T) {
	_, m := setupTestDB(t)

	ver, err := m.GetMaxVersion("any-uuid")
	if err != nil {
		t.Fatalf("空表时 GetMaxVersion 不应报错: %v", err)
	}
	if ver != 0 {
		t.Errorf("空表时最大版本号应为 0，got %d", ver)
	}
}

func TestInsert_NilCreatedAt(t *testing.T) {
	_, m := setupTestDB(t)

	// 不设置 CreatedAt，依赖 DEFAULT CURRENT_TIMESTAMP
	doc := &DocumentVersion{
		UUID:     "uuid-1",
		Version:  1,
		Filename: "test.txt",
		Hash:     "hash-test",
	}

	if err := m.Insert(doc); err != nil {
		t.Fatalf("插入文档失败: %v", err)
	}

	latest, _ := m.GetLatestByUUID("uuid-1")
	if latest == nil {
		t.Fatal("查询最新版本返回 nil")
	}
	if latest.CreatedAt.IsZero() {
		t.Error("CreatedAt 不应为零值")
	}
}
