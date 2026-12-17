package initialize

import (
	"strconv"

	adapter "github.com/casbin/gorm-adapter/v3"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"gorm.io/gorm"
)

var ocrActions = []struct{ method, action, label, source string }{
	{"GET", "list", "标注图片列表", "list"},
	{"GET", "detail", "读取标注", "detail"},
	{"GET", "image", "读取标注图片", "detail"},
	{"POST", "upload", "上传训练图片", "create"},
	{"DELETE", "delete", "删除标注图片", "delete"},
	{"PUT", "save", "保存图片标注", "update"},
	{"GET", "export", "导出训练集", "export"},
}

// Seed only on first installation. Subsequent changes in role management must survive restarts.
func seedOCR(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var menus []model.SysBaseMenu
		if err := tx.Where("name IN ?", []string{"orcTraining", "ocrAnnotation"}).Find(&menus).Error; err != nil {
			return err
		}
		if len(menus) != 2 {
			return gorm.ErrRecordNotFound
		}
		var roles []model.SysAuthorityMenu
		if err := tx.Where("sys_base_menu_id IN (?)", tx.Model(&model.SysBaseMenu{}).Select("id").Where("name = ?", "warehouseDelivery")).Find(&roles).Error; err != nil {
			return err
		}
		for _, role := range roles {
			for _, m := range menus {
				grant := model.SysAuthorityMenu{MenuId: strconv.Itoa(int(m.ID)), AuthorityId: role.AuthorityId}
				if err := tx.Where(&grant).FirstOrCreate(&grant).Error; err != nil {
					return err
				}
			}
			for _, a := range ocrActions {
				var count int64
				if err := tx.Model(&adapter.CasbinRule{}).Where("ptype = 'p' AND v0 = ? AND v1 = ? AND v2 = ?", role.AuthorityId, "/warehouse/delivery/"+a.source, a.method).Count(&count).Error; err != nil {
					return err
				}
				if count > 0 {
					rule := adapter.CasbinRule{Ptype: "p", V0: role.AuthorityId, V1: "/warehouse/ocr/" + a.action, V2: a.method}
					if err := tx.Where(&rule).FirstOrCreate(&rule).Error; err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
}

// Existing installations already have the menu. Only inherit once, before this API is registered.
func seedOCRDelete(db *gorm.DB) error {
	const path = "/warehouse/ocr/delete"
	var n int64
	if err := db.Unscoped().Model(&model.SysApi{}).Where("path = ? AND method = ?", path, "DELETE").Count(&n).Error; err != nil || n != 0 {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var roles []string
		readers := tx.Model(&adapter.CasbinRule{}).Select("v0").Where("ptype='p' AND v1=? AND v2='GET'", "/warehouse/ocr/list")
		if err := tx.Model(&adapter.CasbinRule{}).Where("ptype='p' AND v1=? AND v2='DELETE' AND v0 IN (?)", "/warehouse/delivery/delete", readers).Pluck("v0", &roles).Error; err != nil {
			return err
		}
		for _, role := range roles {
			rule := adapter.CasbinRule{Ptype: "p", V0: role, V1: path, V2: "DELETE"}
			if err := tx.Where(&rule).FirstOrCreate(&rule).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
