package initialize

import (
	"context"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/plugin-tool/utils"
	apputils "github.com/flipped-aurora/gin-vue-admin/server/utils"
	"go.uber.org/zap"
)

func Api(_ context.Context) {
	entities := []model.SysApi{
		api("POST", "/warehouse/master/mnemonic", "生成助记符建议"),
		api("POST", "/warehouse/master/reserveCode", "预占基础资料流水编号"),
		api("GET", "/warehouse/master/categories/tree", "查询类别树"),
		api("POST", "/warehouse/master/materials/uploadImage", "上传物料图片"),
		api("POST", "/warehouse/delivery/reserveNumber", "预占送货单号"),
		api("POST", "/warehouse/delivery/create", "创建送货单"),
		api("PUT", "/warehouse/delivery/update", "更新送货单"),
		api("DELETE", "/warehouse/delivery/delete", "删除送货单"),
		api("POST", "/warehouse/delivery/review", "审核送货单"),
		api("POST", "/warehouse/delivery/unreview", "反审核送货单"),
		api("POST", "/warehouse/delivery/reReview", "复审送货单"),
		api("POST", "/warehouse/delivery/cancelReReview", "取消复审送货单"),
		api("GET", "/warehouse/delivery/list", "查询送货单"),
		api("GET", "/warehouse/delivery/departments", "查询历史部门候选"),
		api("GET", "/warehouse/delivery/detail", "查询送货单详情"),
		api("GET", "/warehouse/delivery/template", "下载送货单Excel模板"),
		api("POST", "/warehouse/delivery/import", "导入送货单Excel"),
		api("GET", "/warehouse/delivery/export", "导出送货单Excel"),
		api("POST", "/warehouse/delivery/exportSelected", "导出所选送货单Excel"),
		api("GET", "/warehouse/reconciliation/options", "查询历史快照筛选选项"),
		api("POST", "/warehouse/reconciliation/query", "查询对账表"),
		api("POST", "/warehouse/reconciliation/export", "导出全量对账表"),
		api("POST", "/warehouse/reconciliation/customerStatement", "导出客户月度对账表"),
		api("POST", "/warehouse/reconciliation/printData", "打印全量对账表"),
		api("GET", "/warehouse/schemes/list", "查询报表方案"),
		api("GET", "/warehouse/schemes/detail", "读取报表方案"),
		api("POST", "/warehouse/schemes/create", "创建报表方案"),
		api("PUT", "/warehouse/schemes/update", "修改报表方案"),
		api("DELETE", "/warehouse/schemes/delete", "删除报表方案"),
		api("POST", "/warehouse/schemes/publish", "管理共享报表方案"),
		api("GET", "/warehouse/master/departments/list", "查询部门"),
		api("GET", "/warehouse/master/departments/detail", "查询部门详情"),
		api("POST", "/warehouse/master/departments/create", "创建部门"),
		api("PUT", "/warehouse/master/departments/update", "更新部门"),
		api("DELETE", "/warehouse/master/departments/delete", "删除部门"),
	}
	for _, resource := range []struct{ path, label string }{
		{"units", "单位"}, {"brands", "客户"}, {"categories", "类别"}, {"materials", "物料"},
	} {
		prefix := "/warehouse/master/" + resource.path
		entities = append(entities,
			api("GET", prefix+"/list", "查询"+resource.label),
			api("GET", prefix+"/detail", "查询"+resource.label+"详情"),
			api("POST", prefix+"/create", "创建"+resource.label),
			api("PUT", prefix+"/update", "更新"+resource.label),
			api("DELETE", prefix+"/delete", "删除"+resource.label),
			api("GET", prefix+"/template", "下载"+resource.label+"模板"),
			api("POST", prefix+"/import", "导入"+resource.label),
			api("GET", prefix+"/export", "导出"+resource.label),
		)
	}
	for _, a := range ocrActions {
		entities = append(entities, api(a.method, "/warehouse/ocr/"+a.action, a.label))
	}
	if err := seedOCRDelete(global.GVA_DB); err != nil {
		zap.L().Error("初始化标注删除权限失败", zap.Error(err))
	}
	utils.RegisterApis(entities...)
	if err := registerDepartmentPermissions(global.GVA_DB); err != nil {
		zap.L().Error("追加部门接口权限失败", zap.Error(err))
	}
	if enforcer := apputils.GetCasbin(); enforcer != nil {
		if err := enforcer.LoadPolicy(); err != nil {
			zap.L().Error("重新加载仓储接口权限失败", zap.Error(err))
		}
	}
}

func api(method, path, description string) model.SysApi {
	return model.SysApi{Path: path, Method: method, ApiGroup: "仓储管理", Description: description}
}
