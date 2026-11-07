package service

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	sharedexcel "github.com/flipped-aurora/gin-vue-admin/server/resource/excel"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type selectedDeliveryLine struct {
	model.DeliveryDetail
	MaterialCode  string
	MaterialName  string
	Specification string
	UnitName      string
}

// ExportSelectedDeliveryExcel exports one worksheet for each explicitly selected note.
func (s *DeliveryService) ExportSelectedDeliveryExcel(ctx context.Context, selectedIDs []uint) ([]byte, error) {
	if len(selectedIDs) == 0 {
		return nil, domainError(ValidationFailed, "请至少选择一张送货单", "ids")
	}
	seen := make(map[uint]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		if id == 0 || seen[id] {
			return nil, domainError(ValidationFailed, "送货单ID必须为正整数且不能重复", "ids")
		}
		seen[id] = true
	}

	var notes []model.DeliveryNote
	var lines []selectedDeliveryLine
	brands := make(map[uint]model.Brand)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id IN ?", selectedIDs).Find(&notes).Error; err != nil {
			return err
		}
		if len(notes) != len(selectedIDs) {
			return domainError(NotFound, "所选送货单不存在或已删除", "ids")
		}
		byID := make(map[uint]model.DeliveryNote, len(notes))
		for _, note := range notes {
			byID[note.ID] = note
		}
		ordered := make([]model.DeliveryNote, 0, len(selectedIDs))
		for _, id := range selectedIDs {
			note, ok := byID[id]
			if !ok {
				return domainError(NotFound, "所选送货单不存在或已删除", "ids")
			}
			ordered = append(ordered, note)
		}
		notes = ordered

		var rows []model.Brand
		if err := tx.Where("id IN (SELECT brand_id FROM wh_delivery_notes WHERE id IN ?)", selectedIDs).Find(&rows).Error; err != nil {
			return err
		}
		for _, brand := range rows {
			brands[brand.ID] = brand
		}
		return tx.Model(&model.DeliveryDetail{}).
			Select("wh_delivery_details.*, COALESCE(m.code, wh_delivery_details.material_code_snapshot) AS material_code, COALESCE(m.name, wh_delivery_details.material_name_snapshot) AS material_name, COALESCE(m.specification, wh_delivery_details.specification_snapshot) AS specification, COALESCE(u.name, wh_delivery_details.unit_name_snapshot) AS unit_name").
			Joins("LEFT JOIN wh_materials m ON m.id = wh_delivery_details.material_id AND m.deleted_at IS NULL AND m.is_deleted = FALSE").
			Joins("LEFT JOIN wh_units u ON u.id = wh_delivery_details.unit_id AND u.deleted_at IS NULL AND u.is_deleted = FALSE").
			Where("wh_delivery_details.note_id IN ?", selectedIDs).
			Order("wh_delivery_details.note_id, wh_delivery_details.line_no, wh_delivery_details.id").Find(&lines).Error
	})
	if err != nil {
		return nil, err
	}
	byNote := make(map[uint][]selectedDeliveryLine, len(notes))
	for _, line := range lines {
		byNote[line.NoteID] = append(byNote[line.NoteID], line)
	}
	return deliverySelectedWorkbook(notes, byNote, brands)
}

// deliverySelectedWorkbook uses the supplied eight-column delivery template.
func deliverySelectedWorkbook(notes []model.DeliveryNote, lines map[uint][]selectedDeliveryLine, brands map[uint]model.Brand) ([]byte, error) {
	book, err := excelize.OpenReader(bytes.NewReader(sharedexcel.DeliveryTemplate))
	if err != nil {
		return nil, err
	}
	defer book.Close()
	source := book.GetSheetList()[0]
	type templateRow struct {
		styles [8]int
		height float64
	}
	layouts := make(map[int]templateRow, 4)
	for _, row := range []int{5, 6, 36, 37} {
		var layout templateRow
		layout.height, err = book.GetRowHeight(source, row)
		if err != nil {
			return nil, err
		}
		for col := 1; col <= 8; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			layout.styles[col-1], err = book.GetCellStyle(source, cell)
			if err != nil {
				return nil, err
			}
		}
		layouts[row] = layout
	}
	// Remove sample details and totals before duplicating the clean template.
	for row := 38; row >= 5; row-- {
		if err := book.RemoveRow(source, row); err != nil {
			return nil, err
		}
	}
	sourceIndex, err := book.GetSheetIndex(source)
	if err != nil {
		return nil, err
	}
	for index := 1; index < len(notes); index++ {
		destination, err := book.NewSheet(fmt.Sprintf("导出副本%d", index))
		if err != nil {
			return nil, err
		}
		if err := book.CopySheet(sourceIndex, destination); err != nil {
			return nil, err
		}
	}
	sheets := book.GetSheetList()
	for index, note := range notes {
		if err := book.SetSheetName(sheets[index], note.Number); err != nil {
			return nil, err
		}
		sheet := note.Number
		brandName := note.BrandNameSnapshot
		if brand, ok := brands[note.BrandID]; ok && brand.Name != "" {
			brandName = brand.Name
		}
		for _, item := range [][2]string{
			{"A1", "送货单  " + note.Number}, {"B2", note.Number},
			{"D2", brandName}, {"F2", note.Department},
		} {
			if err := book.SetCellStr(sheet, item[0], item[1]); err != nil {
				return nil, err
			}
		}
		if err := book.SetCellValue(sheet, "H2", note.DeliveredAt.In(statementZone)); err != nil {
			return nil, err
		}
		applyRow := func(row, sourceRow int) error {
			layout := layouts[sourceRow]
			if err := book.SetRowHeight(sheet, row, layout.height); err != nil {
				return err
			}
			for col, style := range layout.styles {
				cell, _ := excelize.CoordinatesToCellName(col+1, row)
				if err := book.SetCellStyle(sheet, cell, cell, style); err != nil {
					return err
				}
			}
			return nil
		}
		details := lines[note.ID]
		var total decimal.Decimal
		for index, line := range details {
			row, sourceRow := index+5, 6
			if index == 0 {
				sourceRow = 5
			} else if index == len(details)-1 {
				sourceRow = 36
			}
			if err := applyRow(row, sourceRow); err != nil {
				return nil, err
			}
			values := []string{
				strconv.Itoa(index + 1), line.MaterialName, line.Specification, line.UnitName,
				line.Quantity.StringFixed(4), line.UnitPrice.StringFixed(4), line.Amount.StringFixed(2), line.Remark,
			}
			for col, value := range values {
				cell, _ := excelize.CoordinatesToCellName(col+1, row)
				if col >= 4 && col <= 6 {
					err = book.SetCellDefault(sheet, cell, value)
				} else {
					err = book.SetCellStr(sheet, cell, value)
				}
				if err != nil {
					return nil, err
				}
			}
			total = total.Add(line.Amount)
		}
		totalRow := len(details) + 5
		if err := applyRow(totalRow, 37); err != nil {
			return nil, err
		}
		if err := book.SetCellStr(sheet, fmt.Sprintf("A%d", totalRow), "合计"); err != nil {
			return nil, err
		}
		if err := book.SetCellDefault(sheet, fmt.Sprintf("G%d", totalRow), total.StringFixed(2)); err != nil {
			return nil, err
		}
	}
	book.SetActiveSheet(0)
	return workbookBytes(book)
}
