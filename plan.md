# 极简文档版本管理系统 - API 后台

使用 Go + Echo v4 + SQLite3(sqlx) 开发的本地部署文档版本管理系统。

---

## 1. 项目整体目标

开发一个轻量、无依赖、可直接运行的本地文档版本管理系统，支持文档的上传、下载、版本历史查看和删除，通过 SHA256 哈希值实现天然去重，无需用户权限控制。

## 2. 技术栈要求

- 语言：Go 1.20+
- 框架：Echo v4
- 数据库：SQLite3 + sqlx（**禁止使用 gorm 或其他 ORM**）
- 数据库驱动：github.com/mattn/go-sqlite3（含 CGO）
- sqlx 版本：github.com/jmoiron/sqlx
- 依赖：尽可能少，只使用必要的第三方库
- 部署：单二进制文件，运行时自动创建数据库和存储目录

## 3. 核心业务规则（必须严格遵守）

1. 任何文档上传/更新操作都先计算文件的 SHA256 哈希值
2. 如果新文件的哈希值与该文档最新版本的哈希值相同，不生成新版本，直接返回最新版本信息
3. 所有修改都是追加新版本，历史版本永远只读，不可修改
4. 删除文档会删除该文档所有版本的数据库记录（不删除存储文件）
5. 所有文件以 SHA256 哈希值为文件名存储在本地 `./storage` 目录下
6. 版本号由后端自动生成，每个文档独立从 1 开始自增，前端只读
7. 无用户认证和权限控制，所有接口都可以匿名访问

## 4. Echo 中间件配置

| 顺序 | 中间件 | 功能 |
|------|--------|------|
| 1 | `middleware.Recover()` | 捕获 panic 错误，返回 500 而非服务崩溃 |
| 2 | `middleware.CORS(...)` | 允许所有来源跨域请求（本地部署场景） |
| 3 | `middleware.Logger(...)` | 内置日志：记录方法、路径、状态码、耗时 |
| 4 | 自定义耗时中间件 | 额外 `log.Printf` 打印请求处理耗时 |

中间件执行顺序：`Recover → CORS → Logger → 自定义耗时 → 路由处理 → 响应返回`

日志输出示例：
```
2026-06-11T12:00:00Z | GET /api/v1/documents → 200 | 2.345ms       ← 内置日志
2026/06/11 12:00:00 [请求处理完成] GET /api/v1/documents | 耗时: 2.345ms  ← 自定义耗时
```

## 5. 数据库表结构

```sql
CREATE TABLE IF NOT EXISTS document_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    uuid TEXT NOT NULL,           -- 文档集合唯一标识(UUID v4)
    version INTEGER NOT NULL,     -- 该文档的版本号，独立自增
    filename TEXT NOT NULL,       -- 文件名(包含扩展名)
    hash TEXT NOT NULL UNIQUE,    -- SHA256哈希值，唯一约束
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(uuid, version)         -- 同一个文档的版本号不能重复
);
```

- 连接参数：`./doc_versions.db?parseTime=true&loc=UTC`
- `parseTime=true`：使 go-sqlite3 将 DATETIME 自动解析为 `time.Time`
- `loc=UTC`：时间统一使用 UTC 时区

## 6. 完整 API 接口定义

所有接口统一返回 JSON 格式，遵循统一响应结构：

```json
{
  "code": 200,
  "message": "success",
  "data": {}
}
```

错误时返回对应的 HTTP 状态码：
- `400 Bad Request`：请求参数错误（如未上传文件）
- `404 Not Found`：文档/文件不存在
- `500 Internal Server Error`：服务器内部错误

### 6.1 获取所有文档列表（仅返回最新版本）

- 方法：`GET`
- 路径：`/api/v1/documents`
- 说明：按创建时间降序排列，每个文档只返回最新的一个版本
- SQL 实现：使用子查询 `SELECT uuid, MAX(version) ... GROUP BY uuid` 找到每个文档的最新版本
- 空表返回：`data: []`（空数组而非 null）

响应示例：
```json
{
  "code": 200,
  "message": "success",
  "data": [
    {
      "uuid": "550e8400-e29b-41d4-a716-446655440000",
      "version": 2,
      "filename": "最终设计稿.pdf",
      "hash": "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2",
      "created_at": "2026-06-11T15:30:00Z"
    }
  ]
}
```

### 6.2 创建新文档（首次上传）

- 方法：`POST`
- 路径：`/api/v1/documents`
- 请求：`multipart/form-data`，文件字段名：`file`
- 响应：
  - 成功：返回新创建的文档版本信息
  - 文件内容已存在（hash 唯一约束冲突）：返回已有版本信息，message 设为 "文件内容已存在，返回已有版本信息"
  - 未上传文件：返回 400

### 6.3 更新文档（上传新版本）

- 方法：`POST`
- 路径：`/api/v1/documents/:uuid`
- 请求：`multipart/form-data`，文件字段名：`file`
- 响应：
  - 内容未变更（hash 与最新版本相同）：返回最新版本信息，message 设为 "内容未变更，未生成新版本"
  - 生成新版本：返回新生成的版本信息
  - 文档不存在：返回 404
  - 文件内容已存在（hash 唯一约束冲突）：返回已有版本信息

### 6.4 获取单个文档的所有历史版本

- 方法：`GET`
- 路径：`/api/v1/documents/:uuid/versions`
- 说明：按版本号降序排列（最新在前）
- 响应：返回该文档的所有版本信息列表；文档不存在返回 404

### 6.5 下载文件（通过哈希值）

- 方法：`GET`
- 路径：`/api/v1/documents/hash/:hash256`
- 响应：
  - 成功：返回文件流，设置 `Content-Disposition: attachment; filename="对应版本的文件名"`
  - 哈希不存在：返回 404

### 6.6 删除整个文档（包括所有历史版本）

- 方法：`DELETE`
- 路径：`/api/v1/documents/:uuid`
- 说明：仅删除数据库记录，不删除存储文件（文件可能被其他文档引用）
- 响应：返回删除成功信息；文档不存在返回 404

## 7. UUID 生成

使用 `crypto/rand` 生成 UUID v4，无需额外依赖：

```
uuid[6] = (uuid[6] & 0x0f) | 0x40  // 设置版本位为 4
uuid[8] = (uuid[8] & 0x3f) | 0x80  // 设置变体位为 10
```

格式：`xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx`

## 8. 项目文件结构

```
doc-version/
├── cmd/
│   └── server/
│       └── main.go                 # 入口：Echo、SQLite、中间件、路由注册
├── internal/
│   ├── handler/
│   │   └── document.go             # HTTP 请求处理器（6个接口实现）
│   ├── model/
│   │   ├── document.go             # DocumentVersion 结构体、sqlx 数据库操作
│   │   └── document_test.go        # 数据库操作单元测试（内存 SQLite）
│   └── storage/
│       ├── local.go                # 文件读写、SHA256 流式哈希计算
│       └── local_test.go           # 文件存储单元测试（临时目录）
├── storage/                        # 文件存储目录（运行时自动创建）
├── go.mod
├── go.sum
└── plan.md                         # 项目说明文档
```

## 9. 实现注意事项

1. **存储目录与数据库**：程序启动时自动检查并创建 `./storage` 目录和 `./doc_versions.db` 数据库
2. **流式哈希计算**：使用 `io.TeeReader` 同时计算 SHA256 和写入临时文件，避免将大文件全部读入内存
3. **文件去重**：目标文件已存在时（同名哈希），删除临时文件直接返回哈希值，不重复写入磁盘
4. **数据库操作**：全部使用原生 SQL + sqlx 的 `Select`/`Get`/`Exec` 方法实现，不使用任何 ORM 框架
5. **唯一约束处理**：捕获 `sqlite3.ErrConstraintUnique`，正确处理并发上传相同文件的情况
6. **错误处理**：所有错误返回统一的 JSON 格式，不直接返回字符串
7. **时间格式**：统一使用 `time.RFC3339` 格式（如 `2026-06-11T15:30:00Z`）
8. **空表处理**：`GetAllLatest()` 在空表时返回空切片 `[]` 而非 `nil`，确保 JSON 序列化为 `[]`
9. **接口耗时监控**：通过自定义中间件记录每个请求的处理时间

## 10. 测试说明

### 10.1 Model 测试（`internal/model/document_test.go`）

- 测试方法：使用内存 SQLite `:memory:`，每个测试独立数据库
- 自动清理：`t.Cleanup(func() { db.Close() })` 测试结束自动关闭
- 测试覆盖：18 个测试用例，涵盖所有 CRUD 操作、唯一约束、边界条件、复杂场景

### 10.2 Storage 测试（`internal/storage/local_test.go`）

- 测试方法：使用 `t.TempDir()` 创建临时目录，测试结束自动清理
- 哈希验证：每个测试独立计算 `sha256.Sum256` 对照验证
- 测试覆盖：8 个测试用例，涵盖文本/二进制/大文件/空文件/重复保存/文件不存在

### 10.3 运行测试

```bash
# 运行所有测试
go test ./...

# 运行单个包测试
go test ./internal/model/ -v
go test ./internal/storage/ -v

# 运行单个测试函数
go test ./internal/model/ -run TestComplexScenario -v
```