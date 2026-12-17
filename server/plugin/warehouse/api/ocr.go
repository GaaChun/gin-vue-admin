package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/service"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type OCRAPI struct{ service *service.OCRService }

func DefaultOCRAPI() OCRAPI { return OCRAPI{service.DefaultOCRService()} }
func (a OCRAPI) reply(c *gin.Context, data any, err error) {
	if err != nil {
		MasterAPI{}.fail(c, err)
		return
	}
	response.OkWithDetailed(data, "操作成功", c)
}

// List 标注任务
// @Summary 分页查询图片
// @Tags warehouse-ocr
// @Param query query request.OCRSearch false "文件名和分页"
// @Produce json
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/ocr/list [get]
func (a OCRAPI) List(c *gin.Context) {
	var q req.OCRSearch
	if c.ShouldBindQuery(&q) != nil {
		response.FailWithMessage("分页或文件名无效", c)
		return
	}
	page, err := a.service.List(c.Request.Context(), q)
	role := utils.GetUserAuthorityId(c)
	a.reply(c, gin.H{"list": page.List, "page": page.Page, "pageSize": page.PageSize, "total": page.Total, "canExport": service.CanExportOCR(role), "canDelete": service.CanDeleteOCR(role), "canUpload": service.CanUploadOCR(role)}, err)
}

// Detail 标注详情
// @Summary 读取标注和绑定
// @Tags warehouse-ocr
// @Param id query int true "图片 ID"
// @Produce json
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/ocr/detail [get]
func (a OCRAPI) Detail(c *gin.Context) {
	id, ok := detailID(c)
	if !ok {
		return
	}
	p, err := a.service.Detail(c.Request.Context(), id)
	a.reply(c, p, err)
}

// Image 图片
// @Summary 读取压缩图或标注预览
// @Tags warehouse-ocr
// @Param id query int true "图片 ID"
// @Param preview query bool false "读取预览"
// @Produce image/jpeg,json
// @Success 200 {file} binary
// @Security ApiKeyAuth
// @Router /warehouse/ocr/image [get]
func (a OCRAPI) Image(c *gin.Context) {
	id, ok := detailID(c)
	if !ok {
		return
	}
	data, err := a.service.Image(c.Request.Context(), id, c.Query("preview") == "true")
	if err != nil {
		MasterAPI{}.fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(200, "image/jpeg", data)
}

// Upload 上传
// @Summary 上传压缩后的 JPEG
// @Tags warehouse-ocr
// @Accept mpfd
// @Param file formData file true "JPEG"
// @Produce json
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/ocr/upload [post]
func (a OCRAPI) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxPhotoSize+65536)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.FailWithMessage("图片无效或超过 2 MiB", c)
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		response.FailWithMessage("无法读取图片", c)
		return
	}
	p, err := a.service.Upload(c.Request.Context(), utils.GetUserID(c), header.Filename, raw)
	a.reply(c, p, err)
}

// Save 更新
// @Summary 保存标注框与绑定
// @Tags warehouse-ocr
// @Accept json
// @Param body body request.OCRSave true "标注"
// @Produce json
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/ocr/save [put]
func (a OCRAPI) Save(c *gin.Context) {
	var in req.OCRSave
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if !bind(c, &in) {
		return
	}
	p, err := a.service.Save(c.Request.Context(), utils.GetUserID(c), utils.GetUserAuthorityId(c), in)
	a.reply(c, p, err)
}

// Export 导出
// @Summary 下载全部或所选已标注图片的训练集
// @Tags warehouse-ocr
// @Param ids query string false "逗号分隔的图片ID，最多100个，省略时导出全部"
// @Produce application/zip,json
// @Success 200 {file} binary
// @Security ApiKeyAuth
// @Router /warehouse/ocr/export [get]
func (a OCRAPI) Export(c *gin.Context) {
	var ids []uint
	if raw, ok := c.GetQuery("ids"); ok {
		for _, v := range strings.Split(raw, ",") {
			id, err := strconv.ParseUint(v, 10, 64)
			if err != nil || id == 0 || len(ids) >= 100 {
				response.FailWithMessage("选择的图片无效", c)
				return
			}
			ids = append(ids, uint(id))
		}
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", "attachment; filename=ocr-dataset.zip")
	c.Header("X-Accel-Buffering", "no")
	if err := a.service.Export(c.Request.Context(), c.Writer, ids); err != nil {
		if c.Writer.Written() {
			zap.L().Error("导出数据集中断", zap.Error(err))
			panic(http.ErrAbortHandler)
		}
		c.Writer.Header().Del("Content-Disposition")
		c.Writer.Header().Del("Content-Type")
		MasterAPI{}.fail(c, err)
	}
}

// Delete 删除标注图片
// @Summary 按版本软删除一张或多张标注图片
// @Tags warehouse-ocr
// @Accept json
// @Produce json
// @Param body body request.OCRDelete true "图片编号与版本"
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/ocr/delete [delete]
func (a OCRAPI) Delete(c *gin.Context) {
	var in req.OCRDelete
	if !bind(c, &in) {
		return
	}
	a.reply(c, nil, a.service.Delete(c.Request.Context(), utils.GetUserID(c), in))
}
