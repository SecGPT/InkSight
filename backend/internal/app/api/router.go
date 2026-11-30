// Package api 路由注册与 CORS；处理器与响应写助手在 handler 包。
package api

import (
	"github.com/gin-gonic/gin"

	"inksight/backend/internal/app/handler"
	"inksight/backend/internal/app/middleware"
	appdashboard "inksight/backend/internal/application/dashboard"
	apphistory "inksight/backend/internal/application/history"
	appocr "inksight/backend/internal/application/ocr"
	appsettings "inksight/backend/internal/application/settings"
	appsystem "inksight/backend/internal/application/system"
	"inksight/backend/internal/config"
	"inksight/backend/internal/schema"
	"inksight/backend/pkg/logger"
	"inksight/backend/pkg/version"
)

// Services 路由依赖的应用服务集合。
type Services struct {
	OCR       *appocr.Service
	History   *apphistory.Service
	Settings  *appsettings.Service
	System    *appsystem.Service
	Dashboard *appdashboard.Service
}

// NewRouter 构建 gin 引擎并注册全部路由。
func NewRouter(svc Services, cfg *config.Config) *gin.Engine {
	if cfg.Server.Mode == "release" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(middleware.RequestID())
	r.Use(middleware.AccessLog(logger.New("http")))
	r.Use(gin.Recovery())
	r.Use(cors())

	ocr := handler.NewOCRHandler(svc.OCR, logger.New("api"))
	mgmt := handler.NewManagementHandler(svc.History, svc.Settings, svc.System, svc.Dashboard, logger.New("api"))

	v1 := r.Group("/v1/inksight")
	{
		v1.GET("/version", func(c *gin.Context) { handler.OK(c, "ok", version.Get()) })

		v1.POST("/ocr", ocr.HandleOCR)
		v1.POST("/ocr/stream", ocr.HandleOCRStream)
		v1.POST("/ocr/batch", ocr.HandleBatchOCR)

		v1.GET("/files", mgmt.ListFiles)
		v1.GET("/files/by-hash/:hash", mgmt.GetFileByHash)
		v1.GET("/files/:id/image", mgmt.GetFileImage)
		v1.GET("/files/:id/page/:n/image", mgmt.GetFilePageImage)
		v1.PUT("/files/:id", mgmt.UpdateFile)
		v1.DELETE("/files/:id", mgmt.DeleteFile)
		v1.POST("/files/batch-delete", mgmt.HandleFileBatchDelete)

		v1.GET("/history", mgmt.ListHistory)
		v1.GET("/history/:id", mgmt.GetHistory)
		v1.PUT("/history/:id", mgmt.SaveCorrection)
		v1.DELETE("/history/:id", mgmt.DeleteHistory)
		v1.POST("/history/batch-delete", mgmt.HandleHistoryBatchDelete)

		v1.GET("/dashboard", mgmt.HandleDashboard)

		v1.GET("/settings", mgmt.GetSettings)
		v1.PUT("/settings", mgmt.UpdateSettings)
		v1.GET("/system-info", mgmt.GetSystemInfo)
	}

	r.NoRoute(func(c *gin.Context) { handler.FailBiz(c, schema.ErrRouteNotFound) })
	return r
}

func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Content-Length, Authorization, Accept, Origin, X-Requested-With")
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Max-Age", "86400")
		}
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
