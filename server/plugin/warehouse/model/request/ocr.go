package request

import "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"

type OCRSearch struct {
	PageQuery
	Keyword string `form:"keyword" binding:"max=200"`
}

type OCRSave struct {
	ID      uint           `json:"id" binding:"required"`
	Version uint64         `json:"version" binding:"required"`
	Boxes   []model.OCRBox `json:"boxes" binding:"required,max=300"`
}

type OCRDeleteItem struct {
	ID      uint   `json:"id" binding:"required,gt=0"`
	Version uint64 `json:"version" binding:"required,gt=0"`
}
type OCRDelete struct {
	Items []OCRDeleteItem `json:"items" binding:"required,min=1,max=100,dive"`
}
