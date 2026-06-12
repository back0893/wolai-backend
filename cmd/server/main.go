package main

import (
	"log"
	"os"
	"time"

	"doc-version/internal/handler"
	"doc-version/internal/model"
	"doc-version/internal/storage"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	_ "github.com/mattn/go-sqlite3"
)

func main() {
	// 确保存储目录存在
	if err := os.MkdirAll("./storage", 0755); err != nil {
		log.Fatalf("创建存储目录失败: %v", err)
	}

	// 连接 SQLite 数据库
	db, err := sqlx.Connect("sqlite3", "./doc_versions.db?parseTime=true&loc=UTC")
	if err != nil {
		log.Fatalf("连接数据库失败: %v", err)
	}
	defer db.Close()

	// 创建数据库表
	if err := model.CreateTable(db); err != nil {
		log.Fatalf("创建数据库表失败: %v", err)
	}

	// 初始化各层组件
	store := storage.NewLocalStorage("./storage")
	docModel := model.NewDocumentModel(db)
	docHandler := handler.NewDocumentHandler(docModel, store)

	// 初始化 Echo
	e := echo.New()

	// 配置 Echo 中间件

	// 1. 捕获 panic 错误，防止服务崩溃
	e.Use(middleware.Recover())

	// 2. 处理跨域请求，允许所有来源（本地部署，无需权限控制）
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{echo.GET, echo.POST, echo.DELETE, echo.OPTIONS},
	}))

	// 自定义耗时监控中间件（除内置日志外，增加耗时统计）
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			err := next(c)
			duration := time.Since(start)
			log.Printf("[请求处理完成] %s %s | 耗时: %v", c.Request().Method, c.Request().RequestURI, duration)
			return err
		}
	})

	// 注册路由
	e.GET("/api/v1/documents", docHandler.ListDocuments)
	e.POST("/api/v1/documents", docHandler.CreateDocument)
	e.POST("/api/v1/documents/:uuid", docHandler.UpdateDocument)
	e.GET("/api/v1/documents/:uuid/versions", docHandler.GetVersions)
	e.GET("/api/v1/documents/hash/:hash256", docHandler.DownloadByHash)
	e.DELETE("/api/v1/documents/:uuid", docHandler.DeleteDocument)

	// 启动服务
	log.Println("服务启动于 :8080")
	e.Logger.Fatal(e.Start(":8080"))
}
