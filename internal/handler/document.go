package handler

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"doc-version/internal/model"
	"doc-version/internal/storage"

	"github.com/labstack/echo/v4"
	"github.com/mattn/go-sqlite3"
)

// Response 统一响应格式
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

// DocumentHandler 文档 HTTP 请求处理器
type DocumentHandler struct {
	model   *model.DocumentModel
	storage *storage.LocalStorage
}

// NewDocumentHandler 创建 DocumentHandler 实例
func NewDocumentHandler(model *model.DocumentModel, storage *storage.LocalStorage) *DocumentHandler {
	return &DocumentHandler{model: model, storage: storage}
}

// ListDocuments 获取所有文档列表（仅返回最新版本）
// GET /api/v1/documents
func (h *DocumentHandler) ListDocuments(c echo.Context) error {
	docs, err := h.model.GetAllLatest()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "获取文档列表失败",
			Data:    nil,
		})
	}

	if docs == nil {
		docs = []model.DocumentVersion{}
	}

	return c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "success",
		Data:    docs,
	})
}

// CreateDocument 创建新文档（首次上传）
// POST /api/v1/documents
func (h *DocumentHandler) CreateDocument(c echo.Context) error {
	file, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, Response{
			Code:    http.StatusBadRequest,
			Message: "请上传文件",
			Data:    nil,
		})
	}

	src, err := file.Open()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "读取文件失败",
			Data:    nil,
		})
	}
	defer src.Close()

	hash, err := h.storage.Save(src)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "保存文件失败",
			Data:    nil,
		})
	}

	uuid := newUUID()
	now := time.Now().UTC()

	doc := &model.DocumentVersion{
		UUID:      uuid,
		Version:   1,
		Filename:  file.Filename,
		Hash:      hash,
		CreatedAt: now,
	}

	if err := h.model.Insert(doc); err != nil {
		// 处理唯一约束冲突（相同哈希值已存在）
		if isUniqueConstraintError(err) {
			existing, lookupErr := h.model.GetByHash(hash)
			if lookupErr == nil && existing != nil {
				return c.JSON(http.StatusOK, Response{
					Code:    http.StatusOK,
					Message: "文件内容已存在，返回已有版本信息",
					Data:    existing,
				})
			}
		}
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "创建文档失败",
			Data:    nil,
		})
	}

	// 重新查询以获取完整的创建时间
	created, err := h.model.GetLatestByUUID(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "创建文档失败",
			Data:    nil,
		})
	}

	return c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "success",
		Data:    created,
	})
}

// UpdateDocument 更新文档（上传新版本）
// POST /api/v1/documents/:uuid
func (h *DocumentHandler) UpdateDocument(c echo.Context) error {
	uuid := c.Param("uuid")

	// 检查文档是否存在
	latest, err := h.model.GetLatestByUUID(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "查询文档失败",
			Data:    nil,
		})
	}
	if latest == nil {
		return c.JSON(http.StatusNotFound, Response{
			Code:    http.StatusNotFound,
			Message: "文档不存在",
			Data:    nil,
		})
	}

	file, err := c.FormFile("file")
	if err != nil {
		return c.JSON(http.StatusBadRequest, Response{
			Code:    http.StatusBadRequest,
			Message: "请上传文件",
			Data:    nil,
		})
	}

	src, err := file.Open()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "读取文件失败",
			Data:    nil,
		})
	}
	defer src.Close()

	// 使用 TeeReader 同时计算哈希和保存文件
	hash, err := h.storage.Save(src)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "保存文件失败",
			Data:    nil,
		})
	}

	// 如果哈希值与最新版本相同，不生成新版本
	if hash == latest.Hash {
		return c.JSON(http.StatusOK, Response{
			Code:    http.StatusOK,
			Message: "内容未变更，未生成新版本",
			Data:    latest,
		})
	}

	// 获取新的版本号
	maxVersion, err := h.model.GetMaxVersion(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "获取版本号失败",
			Data:    nil,
		})
	}

	now := time.Now().UTC()
	doc := &model.DocumentVersion{
		UUID:      uuid,
		Version:   maxVersion + 1,
		Filename:  file.Filename,
		Hash:      hash,
		CreatedAt: now,
	}

	if err := h.model.Insert(doc); err != nil {
		// 处理唯一约束冲突
		if isUniqueConstraintError(err) {
			existing, lookupErr := h.model.GetByHash(hash)
			if lookupErr == nil && existing != nil {
				return c.JSON(http.StatusOK, Response{
					Code:    http.StatusOK,
					Message: "文件内容已存在，返回已有版本信息",
					Data:    existing,
				})
			}
		}
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "更新文档失败",
			Data:    nil,
		})
	}

	// 重新查询获取完整信息
	created, err := h.model.GetLatestByUUID(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "更新文档失败",
			Data:    nil,
		})
	}

	return c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "success",
		Data:    created,
	})
}

// GetVersions 获取单个文档的所有历史版本
// GET /api/v1/documents/:uuid/versions
func (h *DocumentHandler) GetVersions(c echo.Context) error {
	uuid := c.Param("uuid")

	docs, err := h.model.GetVersionsByUUID(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "获取版本列表失败",
			Data:    nil,
		})
	}

	if len(docs) == 0 {
		return c.JSON(http.StatusNotFound, Response{
			Code:    http.StatusNotFound,
			Message: "文档不存在",
			Data:    nil,
		})
	}

	return c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "success",
		Data:    docs,
	})
}

// DownloadByHash 下载文件（通过哈希值）
// GET /api/v1/documents/hash/:hash256
func (h *DocumentHandler) DownloadByHash(c echo.Context) error {
	hash := c.Param("hash256")

	// 查询数据库获取文件名
	doc, err := h.model.GetByHash(hash)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "查询文件失败",
			Data:    nil,
		})
	}
	if doc == nil {
		return c.JSON(http.StatusNotFound, Response{
			Code:    http.StatusNotFound,
			Message: "文件不存在",
			Data:    nil,
		})
	}

	// 读取文件
	reader, size, err := h.storage.Read(hash)
	if err != nil {
		return c.JSON(http.StatusNotFound, Response{
			Code:    http.StatusNotFound,
			Message: "文件不存在",
			Data:    nil,
		})
	}
	defer reader.Close()

	// 设置响应头并返回文件流
	c.Response().Header().Set(echo.HeaderContentDisposition,
		fmt.Sprintf(`attachment; filename="%s"`, doc.Filename))
	c.Response().Header().Set(echo.HeaderContentType, "application/octet-stream")
	c.Response().Header().Set(echo.HeaderContentLength, fmt.Sprintf("%d", size))

	io.Copy(c.Response().Writer, reader)
	return nil
}

// DeleteDocument 删除整个文档（包括所有历史版本）
// DELETE /api/v1/documents/:uuid
func (h *DocumentHandler) DeleteDocument(c echo.Context) error {
	uuid := c.Param("uuid")

	// 检查文档是否存在
	latest, err := h.model.GetLatestByUUID(uuid)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "查询文档失败",
			Data:    nil,
		})
	}
	if latest == nil {
		return c.JSON(http.StatusNotFound, Response{
			Code:    http.StatusNotFound,
			Message: "文档不存在",
			Data:    nil,
		})
	}

	if err := h.model.DeleteByUUID(uuid); err != nil {
		return c.JSON(http.StatusInternalServerError, Response{
			Code:    http.StatusInternalServerError,
			Message: "删除文档失败",
			Data:    nil,
		})
	}

	return c.JSON(http.StatusOK, Response{
		Code:    http.StatusOK,
		Message: "success",
		Data: map[string]string{
			"uuid": uuid,
		},
	})
}

// newUUID 使用 crypto/rand 生成 UUID v4
func newUUID() string {
	uuid := make([]byte, 16)
	if _, err := rand.Read(uuid); err != nil {
		// 极端错误情况下使用时间戳作为回退
		t := time.Now().UnixNano()
		for i := range uuid {
			uuid[i] = byte(t >> (i * 8))
		}
	}
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // 版本 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // 变体 10

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// isUniqueConstraintError 检查是否为 SQLite 唯一约束冲突错误
func isUniqueConstraintError(err error) bool {
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) {
		return sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique
	}
	// 检查是否被 sqlx 或其他层包装
	if errors.Is(err, sqlite3.ErrConstraintUnique) {
		return true
	}
	return false
}
