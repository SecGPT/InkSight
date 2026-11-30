// Package handler - management.go 文件/历史/设置/系统信息/看板接口。
package handler

import (
	"errors"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"inksight/backend/internal/app/dto"
	"inksight/backend/internal/application/apperr"
	appdashboard "inksight/backend/internal/application/dashboard"
	apphistory "inksight/backend/internal/application/history"
	appsettings "inksight/backend/internal/application/settings"
	appsystem "inksight/backend/internal/application/system"
	"inksight/backend/internal/domain/history"
	"inksight/backend/internal/schema"
)

// ManagementHandler 管理类接口组。
type ManagementHandler struct {
	history   *apphistory.Service
	settings  *appsettings.Service
	system    *appsystem.Service
	dashboard *appdashboard.Service
	log       *slog.Logger
}

// NewManagementHandler 创建管理类接口组。
func NewManagementHandler(history *apphistory.Service, settings *appsettings.Service,
	system *appsystem.Service, dashboard *appdashboard.Service, log *slog.Logger) *ManagementHandler {
	return &ManagementHandler{history: history, settings: settings, system: system, dashboard: dashboard, log: log}
}

func atoi(s string) int {
	v, _ := strconv.Atoi(s)
	return v
}

// ListFiles GET /v1/inksight/files（列筛选行参数与列顺序对应：name/start/end/format/dims/size/remark/keyword）
func (h *ManagementHandler) ListFiles(c *gin.Context) {
	f := history.FileFilter{
		Keyword: c.Query("keyword"), Name: c.Query("name"), Start: c.Query("start"), End: c.Query("end"),
		Format: c.Query("format"), Dims: c.Query("dims"), Size: c.Query("size"), Remark: c.Query("remark"),
	}
	page, err := h.history.ListFiles(f, atoi(c.Query("page")), atoi(c.Query("page_size")))
	if err != nil {
		FailBiz(c, schema.ErrInternal)
		return
	}
	OK(c, "ok", page)
}

// GetFileByHash GET /v1/inksight/files/by-hash/:hash
func (h *ManagementHandler) GetFileByHash(c *gin.Context) {
	f, err := h.history.GetFileByHash(c.Param("hash"))
	if err != nil {
		FailApp(c, err, schema.ErrFileNotFound)
		return
	}
	OK(c, "ok", f)
}

// UpdateFile PUT /v1/inksight/files/:id
func (h *ManagementHandler) UpdateFile(c *gin.Context) {
	id := uint(atoi(c.Param("id")))
	if _, err := h.history.GetFile(id); err != nil {
		FailApp(c, err, schema.ErrFileNotFound)
		return
	}
	var body struct {
		FileName string `json:"file_name"`
		Remark   string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		FailBiz(c, schema.ErrInvalidParam)
		return
	}
	f, err := h.history.UpdateFile(id, body.FileName, body.Remark)
	if err != nil {
		FailApp(c, err, schema.ErrFileNotFound)
		return
	}
	h.log.Info("文件信息已更新", "file_id", id, "request_id", c.GetString("request_id"))
	OK(c, "ok", f)
}

// DeleteFile DELETE /v1/inksight/files/:id
func (h *ManagementHandler) DeleteFile(c *gin.Context) {
	id := atoi(c.Param("id"))
	if err := h.history.DeleteFile(uint(id)); err != nil {
		h.log.Warn("删除文件失败", "file_id", id, "error", err, "request_id", c.GetString("request_id"))
		FailBiz(c, schema.ErrFileDeleteFail)
		return
	}
	h.log.Info("删除文件完成", "file_id", id, "request_id", c.GetString("request_id"))
	OK(c, "删除成功", nil)
}

// GetFileImage GET /v1/inksight/files/:id/image
func (h *ManagementHandler) GetFileImage(c *gin.Context) {
	f, data, err := h.history.ReadFile(uint(atoi(c.Param("id"))))
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Kind == apperr.NotFound {
			FailBiz(c, schema.ErrFileNotFound)
			return
		}
		h.log.Error("读取文件原图失败", "error", err, "request_id", c.GetString("request_id"))
		FailBiz(c, schema.ErrFileImageFail)
		return
	}
	c.Data(200, contentType(f.Format), data)
}

// GetFilePageImage GET /v1/inksight/files/:id/page/:n/image
func (h *ManagementHandler) GetFilePageImage(c *gin.Context) {
	data, isPNG, err := h.history.ReadPageImage(uint(atoi(c.Param("id"))), c.Param("n"))
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			switch ae.Kind {
			case apperr.NotFound:
				FailBiz(c, schema.ErrFileNotFound)
			case apperr.PageRange:
				FailBizMsg(c, schema.ErrFilePageRange, ae.Detail)
			case apperr.DecodeFailed:
				FailBizMsg(c, schema.ErrOCRDecodeFail, ae.Detail)
			default:
				h.log.Error("读取文件页面图像失败", "error", err, "request_id", c.GetString("request_id"))
				FailBiz(c, schema.ErrFileImageFail)
			}
			return
		}
		h.log.Error("读取文件页面图像失败", "error", err, "request_id", c.GetString("request_id"))
		FailBiz(c, schema.ErrFileImageFail)
		return
	}
	if isPNG {
		c.Data(200, "image/png", data)
		return
	}
	c.Data(200, "application/octet-stream", data)
}

func contentType(format string) string {
	switch format {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "bmp":
		return "image/bmp"
	case "webp":
		return "image/webp"
	case "tiff", "tif":
		return "image/tiff"
	}
	return "application/octet-stream"
}

// ListHistory GET /v1/inksight/history
// ListHistory GET /v1/inksight/history（列筛选行参数与列顺序对应：file_name/version/lines/cost/start/end/keyword/file_id）
func (h *ManagementHandler) ListHistory(c *gin.Context) {
	f := history.RecordFilter{
		Keyword: c.Query("keyword"), FileID: uint(atoi(c.Query("file_id"))), Start: c.Query("start"), End: c.Query("end"),
		FileName: c.Query("file_name"), Version: c.Query("version"), Lines: c.Query("lines"), Cost: c.Query("cost"),
	}
	page, err := h.history.ListRecords(f, atoi(c.Query("page")), atoi(c.Query("page_size")))
	if err != nil {
		FailBiz(c, schema.ErrInternal)
		return
	}
	OK(c, "ok", page)
}

// GetHistory GET /v1/inksight/history/:id
func (h *ManagementHandler) GetHistory(c *gin.Context) {
	it, err := h.history.GetRecord(uint(atoi(c.Param("id"))))
	if err != nil {
		FailApp(c, err, schema.ErrHistoryNotFound)
		return
	}
	OK(c, "ok", it)
}

// SaveCorrection PUT /v1/inksight/history/:id
func (h *ManagementHandler) SaveCorrection(c *gin.Context) {
	var body struct {
		CorrectedText string `json:"corrected_text"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		FailBiz(c, schema.ErrInvalidParam)
		return
	}
	if err := h.history.SaveCorrection(uint(atoi(c.Param("id"))), body.CorrectedText); err != nil {
		FailApp(c, err, schema.ErrHistorySaveFail)
		return
	}
	h.log.Info("识别修正已保存", "record_id", atoi(c.Param("id")), "chars", len([]rune(body.CorrectedText)),
		"request_id", c.GetString("request_id"))
	OK(c, "修正已保存", nil)
}

// DeleteHistory DELETE /v1/inksight/history/:id
func (h *ManagementHandler) DeleteHistory(c *gin.Context) {
	id := atoi(c.Param("id"))
	if err := h.history.DeleteRecord(uint(id)); err != nil {
		FailBiz(c, schema.ErrHistoryNotFound)
		return
	}
	h.log.Info("删除历史记录完成", "record_id", id, "request_id", c.GetString("request_id"))
	OK(c, "删除成功", nil)
}

// GetSettings GET /v1/inksight/settings
func (h *ManagementHandler) GetSettings(c *gin.Context) {
	values, static := h.settings.Get()
	OK(c, "ok", gin.H{"values": values, "static": static})
}

// UpdateSettings PUT /v1/inksight/settings
func (h *ManagementHandler) UpdateSettings(c *gin.Context) {
	var body map[string]string
	if err := c.ShouldBindJSON(&body); err != nil {
		FailBiz(c, schema.ErrInvalidParam)
		return
	}
	applied, err := h.settings.Update(body)
	if err != nil {
		FailBizMsg(c, schema.ErrSettingsInvalid, err.Error())
		return
	}
	h.log.Info("运行时设置更新", "keys", applied, "request_id", c.GetString("request_id"))
	OK(c, "设置已更新", gin.H{"values": applied})
}

// GetSystemInfo GET /v1/inksight/system-info
func (h *ManagementHandler) GetSystemInfo(c *gin.Context) {
	OK(c, "ok", h.system.Info())
}

// HandleDashboard GET /v1/inksight/dashboard
func (h *ManagementHandler) HandleDashboard(c *gin.Context) {
	data, err := h.dashboard.Get()
	if err != nil {
		h.log.Error("看板统计失败", "error", err, "request_id", c.GetString("request_id"))
		FailBiz(c, schema.ErrInternal)
		return
	}
	OK(c, "ok", data)
}

// HandleHistoryBatchDelete POST /v1/inksight/history/batch-delete
func (h *ManagementHandler) HandleHistoryBatchDelete(c *gin.Context) {
	var req dto.IdsRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		FailBiz(c, schema.ErrInvalidParam, "ids 不能为空")
		return
	}
	if len(req.IDs) > 1000 {
		FailBiz(c, schema.ErrInvalidParam, "单次最多删除 1000 条")
		return
	}
	deleted, err := h.history.DeleteRecords(req.IDs)
	if err != nil {
		h.log.Error("批量删除识别记录失败", "error", err, "count", len(req.IDs),
			"request_id", c.GetString("request_id"))
		FailBiz(c, schema.ErrHistoryDeleteFail)
		return
	}
	h.log.Info("批量删除识别记录完成", "deleted", deleted, "request_id", c.GetString("request_id"))
	OK(c, "删除成功", gin.H{"deleted": deleted})
}

// HandleFileBatchDelete POST /v1/inksight/files/batch-delete
func (h *ManagementHandler) HandleFileBatchDelete(c *gin.Context) {
	var req dto.IdsRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		FailBiz(c, schema.ErrInvalidParam, "ids 不能为空")
		return
	}
	if len(req.IDs) > 1000 {
		FailBiz(c, schema.ErrInvalidParam, "单次最多删除 1000 个")
		return
	}
	deleted, fails := h.history.DeleteFiles(req.IDs, c.GetString("request_id"))
	h.log.Info("批量删除文件完成", "deleted", deleted, "fail", len(fails),
		"request_id", c.GetString("request_id"))
	OK(c, "删除完成", gin.H{"deleted": deleted, "fails": fails})
}
