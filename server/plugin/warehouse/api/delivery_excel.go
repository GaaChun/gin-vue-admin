package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/service"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

// Template 下载送货单Excel模板
// @Summary 下载送货单Excel模板及填写说明
// @Tags warehouse-delivery
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Success 200 {file} binary
// @Security ApiKeyAuth
// @Router /warehouse/delivery/template [get]
func (a DeliveryAPI) Template(c *gin.Context) {
	contents, err := service.DeliveryTemplate()
	if err != nil {
		a.fail(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=delivery-template.xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", contents)
}

// ImportExcel 导入送货单，任一行失败整文件回滚
// @Summary 导入送货单Excel，按单号更新未审核单据，空单号创建新单
// @Tags warehouse-delivery
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "送货单xlsx文件（最大20MiB）"
// @Success 200 {object} response.Response
// @Security ApiKeyAuth
// @Router /warehouse/delivery/import [post]
func (a DeliveryAPI) ImportExcel(c *gin.Context) {
	const maxUpload = 20 << 20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUpload+(1<<20))
	header, err := c.FormFile("file")
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	if err != nil || header == nil {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "请选择有效的Excel文件，最大20MiB").WithField("file"))
		return
	}
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".xlsx") || header.Size > maxUpload {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "仅支持.xlsx文件，最大20MiB").WithField("file"))
		return
	}
	file, err := header.Open()
	if err != nil {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "读取Excel失败").WithField("file"))
		return
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil || len(contents) > maxUpload {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "读取Excel失败或文件超过20MiB").WithField("file"))
		return
	}
	result, err := a.service.ImportDeliveryExcel(c, utils.GetUserID(c), utils.GetUserName(c), contents)
	if err != nil {
		a.fail(c, err)
		return
	}
	response.OkWithDetailed(result, "导入成功", c)
}

// ExportExcel 导出筛选结果的全部送货单及明细
// @Summary 导出送货单Excel，使用列表筛选和排序，不受分页限制
// @Tags warehouse-delivery
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param query query request.DeliveryListQuery false "筛选与排序"
// @Success 200 {file} binary
// @Security ApiKeyAuth
// @Router /warehouse/delivery/export [get]
func (a DeliveryAPI) ExportExcel(c *gin.Context) {
	var query req.DeliveryListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "导出筛选无效").WithField("query"))
		return
	}
	contents, err := a.service.ExportDeliveryExcel(c, query)
	if err != nil {
		a.fail(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=delivery.xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", contents)
}

// ExportSelected exports one worksheet for each selected delivery note.
// @Summary 导出所选送货单，每张单据生成一个工作表
// @Tags warehouse-delivery
// @Accept json
// @Produce application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
// @Param body body request.ExportSelectedDeliveryInput true "送货单ID"
// @Success 200 {file} binary
// @Security ApiKeyAuth
// @Router /warehouse/delivery/exportSelected [post]
func (a DeliveryAPI) ExportSelected(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var input req.ExportSelectedDeliveryInput
	if err := c.ShouldBindJSON(&input); err != nil {
		a.fail(c, service.NewDomainError(service.ValidationFailed, "导出所选送货单参数无效").WithField("ids"))
		return
	}
	contents, err := a.service.ExportSelectedDeliveryExcel(c, input.IDs)
	if err != nil {
		a.fail(c, err)
		return
	}
	c.Header("Content-Disposition", "attachment; filename=delivery-selected.xlsx")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", contents)
}
