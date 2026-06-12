package model

import (
	"database/sql"
	"time"

	"github.com/jmoiron/sqlx"
)

// DocumentVersion 文档版本数据模型
type DocumentVersion struct {
	ID        int64     `db:"id" json:"-"`
	UUID      string    `db:"uuid" json:"uuid"`
	Version   int       `db:"version" json:"version"`
	Filename  string    `db:"filename" json:"filename"`
	Hash      string    `db:"hash" json:"hash"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// DocumentModel 文档数据库操作
type DocumentModel struct {
	db *sqlx.DB
}

// NewDocumentModel 创建 DocumentModel 实例
func NewDocumentModel(db *sqlx.DB) *DocumentModel {
	return &DocumentModel{db: db}
}

// CreateTable 创建数据库表
func CreateTable(db *sqlx.DB) error {
	query := `CREATE TABLE IF NOT EXISTS document_versions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		uuid TEXT NOT NULL,
		version INTEGER NOT NULL,
		filename TEXT NOT NULL,
		hash TEXT NOT NULL UNIQUE,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(uuid, version)
	)`
	_, err := db.Exec(query)
	return err
}

// GetLatestByUUID 获取指定文档的最新版本
func (m *DocumentModel) GetLatestByUUID(uuid string) (*DocumentVersion, error) {
	var doc DocumentVersion
	err := m.db.Get(&doc, `SELECT * FROM document_versions WHERE uuid = ? ORDER BY version DESC LIMIT 1`, uuid)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

// GetMaxVersion 获取指定文档的最大版本号
func (m *DocumentModel) GetMaxVersion(uuid string) (int, error) {
	var maxVersion sql.NullInt64
	err := m.db.Get(&maxVersion, `SELECT MAX(version) FROM document_versions WHERE uuid = ?`, uuid)
	if err != nil {
		return 0, err
	}
	if !maxVersion.Valid {
		return 0, nil
	}
	return int(maxVersion.Int64), nil
}

// Insert 插入新的文档版本记录
func (m *DocumentModel) Insert(doc *DocumentVersion) error {
	_, err := m.db.Exec(
		`INSERT INTO document_versions (uuid, version, filename, hash) VALUES (?, ?, ?, ?)`,
		doc.UUID, doc.Version, doc.Filename, doc.Hash,
	)
	return err
}

// GetAllLatest 获取所有文档的最新版本，按创建时间降序排列
func (m *DocumentModel) GetAllLatest() ([]DocumentVersion, error) {
	var docs []DocumentVersion
	err := m.db.Select(&docs, `
		SELECT d.* FROM document_versions d
		INNER JOIN (
			SELECT uuid, MAX(version) as max_version
			FROM document_versions
			GROUP BY uuid
		) latest ON d.uuid = latest.uuid AND d.version = latest.max_version
		ORDER BY d.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	if docs == nil {
		docs = []DocumentVersion{}
	}
	return docs, nil
}

// GetVersionsByUUID 获取指定文档的所有历史版本，按版本号降序排列
func (m *DocumentModel) GetVersionsByUUID(uuid string) ([]DocumentVersion, error) {
	var docs []DocumentVersion
	err := m.db.Select(&docs, `SELECT * FROM document_versions WHERE uuid = ? ORDER BY version DESC`, uuid)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// GetByHash 通过哈希值获取文档版本
func (m *DocumentModel) GetByHash(hash string) (*DocumentVersion, error) {
	var doc DocumentVersion
	err := m.db.Get(&doc, `SELECT * FROM document_versions WHERE hash = ?`, hash)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &doc, nil
}

// DeleteByUUID 删除指定文档的所有版本记录
func (m *DocumentModel) DeleteByUUID(uuid string) error {
	_, err := m.db.Exec(`DELETE FROM document_versions WHERE uuid = ?`, uuid)
	return err
}
