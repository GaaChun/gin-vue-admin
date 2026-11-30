package service

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	deliverySheetName       = "送货单"
	deliveryDetailSheetName = "送货明细"
)

func deliveryColumns() []excelColumn {
	return []excelColumn{{"单据标识", true}, {"送货单号", false}, {"客户编号", true}, {"部门", false}, {"送货日期", true}, {"版本号", false}}
}

func deliveryDetailColumns() []excelColumn {
	return []excelColumn{{"单据标识", true}, {"物料编号", true}, {"单位名称", true}, {"数量", true}, {"单价", true}, {"金额", false}, {"备注", false}, {"明细ID", false}}
}

// DeliveryTemplate has empty data sheets: downloading it never creates sample business records.
func DeliveryTemplate() ([]byte, error) { return deliveryWorkbook(nil, nil) }

func deliveryWorkbook(notes, details [][]string) ([]byte, error) {
	book := excelize.NewFile()
	defer book.Close()
	if err := writeSheet(book, deliverySheetName, deliveryColumns(), notes); err != nil {
		return nil, err
	}
	if err := writeSheet(book, deliveryDetailSheetName, deliveryDetailColumns(), details); err != nil {
		return nil, err
	}
	instructions := [][]string{
		{"两张数据表中带*的列为必填；不要删除表头。单据标识仅用于本文件分组，每张送货单唯一，明细按出现顺序保存。"},
		{"送货单号留空表示新增，保存时生成正式单号；填写单号只能更新已存在的未审核送货单，不能自定义新单号。"},
		{"更新会完整替换该单全部明细。明细ID为可选列：导出时填写，更新请保留，新增行留空；同物料同单位的重复行重排时必须保留明细ID，否则按原出现顺序匹配。"},
		{"客户编号、物料编号、单位名称使用现有基础资料。导出使用当前编号/单位名称，资料已删除时使用历史快照。"},
		{"送货日期可填YYYY-MM-DD（中国标准时间零点）、RFC3339时间或Excel日期；导出时间含时区并保留精度。"},
		{"数量、单价为普通十进制数，可为负，最多4位小数；金额可空、可为负，最多2位小数。零数量合法，手工金额优先并保留。禁止公式和科学计数法。"},
		{"版本号可空；导出文件包含版本号，更新时必须与当前版本一致。已审核、已复审单据可导出，但不能导入覆盖。"},
		{"整份文件一次事务提交，任何错误都不会保存任何单据、明细、部门或编号预占。"},
	}
	if err := writeSheet(book, "填写说明", []excelColumn{{"说明", false}}, instructions); err != nil {
		return nil, err
	}
	if err := book.DeleteSheet("Sheet1"); err != nil {
		return nil, err
	}
	book.SetActiveSheet(0)
	return workbookBytes(book)
}

type deliveryExcelNote struct {
	row                            int
	key, number, brand, department string
	delivered                      time.Time
	version                        *uint64
	lines                          []deliveryExcelLine
}

type deliveryExcelLine struct {
	row            int
	material, unit string
	input          req.DeliveryDetailInput
}

func parseDeliveryWorkbook(contents []byte) ([]deliveryExcelNote, error) {
	book, err := excelize.OpenReader(bytes.NewReader(contents))
	if err != nil {
		return nil, NewDomainError(ImportFailed, "Excel文件无法读取")
	}
	defer book.Close()
	rows, problems := readRows(book, deliverySheetName, deliveryColumns())
	// 明细ID is optional even as a header, preserving the seven-column data schema.
	lines, lineProblems := readRows(book, deliveryDetailSheetName, deliveryDetailColumns()[:7])
	problems = append(problems, lineProblems...)
	result := make([]deliveryExcelNote, 0, len(rows))
	byKey, numbers := map[string]int{}, map[string]int{}
	props, err := book.GetWorkbookProps()
	if err != nil {
		return nil, err
	}
	date1904 := props.Date1904 != nil && *props.Date1904
	for _, row := range rows {
		value := func(column string) string { return strings.TrimSpace(row.values[column]) }
		key, number := value("单据标识"), value("送货单号")
		if _, exists := byKey[key]; exists {
			problems = append(problems, excelCellError{deliverySheetName, row.number, "单据标识", "单据标识重复"})
		}
		if number != "" {
			if _, exists := numbers[number]; exists {
				problems = append(problems, excelCellError{deliverySheetName, row.number, "送货单号", "同一送货单不能重复导入"})
			}
			numbers[number] = row.number
		}
		version, problem := optionalVersion(deliverySheetName, row.number, "版本号", value("版本号"))
		if problem != nil {
			problems = append(problems, *problem)
		}
		delivered, err := deliveryExcelDate(value("送货日期"), date1904)
		if err != nil {
			problems = append(problems, excelCellError{deliverySheetName, row.number, "送货日期", "送货日期无效"})
		}
		if utf8.RuneCountInString(value("部门")) > 100 {
			problems = append(problems, excelCellError{deliverySheetName, row.number, "部门", "部门不能超过100个字符"})
		}
		byKey[key] = len(result)
		result = append(result, deliveryExcelNote{row: row.number, key: key, number: number, brand: value("客户编号"), department: value("部门"), delivered: delivered, version: version})
	}
	for _, row := range lines {
		value := func(column string) string { return strings.TrimSpace(row.values[column]) }
		index, exists := byKey[value("单据标识")]
		if !exists {
			problems = append(problems, excelCellError{deliveryDetailSheetName, row.number, "单据标识", "找不到对应送货单"})
		}
		input := req.DeliveryDetailInput{Quantity: value("数量"), UnitPrice: value("单价"), Remark: row.values["备注"]}
		if value("明细ID") != "" {
			id, err := strconv.ParseUint(value("明细ID"), 10, strconv.IntSize)
			if err != nil || id == 0 {
				problems = append(problems, excelCellError{deliveryDetailSheetName, row.number, "明细ID", "明细ID必须为正整数"})
			} else {
				parsed := uint(id)
				input.ID = &parsed
			}
		}
		if amount := value("金额"); amount != "" {
			input.Amount = &amount
		}
		for _, cell := range []struct {
			column, value string
			rule          DecimalRule
		}{{"数量", input.Quantity, QuantityRule}, {"单价", input.UnitPrice, PriceRule}} {
			if _, err := ParseDecimal(cell.value, cell.rule, cell.column); err != nil {
				problems = append(problems, excelCellError{deliveryDetailSheetName, row.number, cell.column, domainMessage(err)})
			}
		}
		if input.Amount != nil {
			if _, err := ParseDecimal(*input.Amount, AmountRule, "amount"); err != nil {
				problems = append(problems, excelCellError{deliveryDetailSheetName, row.number, "金额", domainMessage(err)})
			}
		}
		if exists {
			result[index].lines = append(result[index].lines, deliveryExcelLine{row: row.number, material: value("物料编号"), unit: value("单位名称"), input: input})
		}
	}
	for _, note := range result {
		if len(note.lines) == 0 {
			problems = append(problems, excelCellError{deliverySheetName, note.row, "单据标识", "至少需要一条完整明细"})
		}
	}
	if len(result) == 0 {
		problems = append(problems, excelCellError{deliverySheetName, 2, "单据标识", "没有可导入的送货单"})
	}
	if len(problems) > 0 {
		return nil, importProblems(problems)
	}
	return result, nil
}

func deliveryExcelDate(value string, date1904 bool) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC(), nil
	}
	zone := time.FixedZone("Asia/Shanghai", 8*60*60)
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, zone); err == nil {
			return parsed.UTC(), nil
		}
	}
	serial, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(serial) || math.IsInf(serial, 0) || serial <= 0 || serial > 2958465 {
		return time.Time{}, fmt.Errorf("invalid delivery date")
	}
	parsed, err := excelize.ExcelDateToTime(serial, date1904)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), zone).UTC(), nil
}

// ImportDeliveryExcel deliberately calls the normal business commands on the outer
// transaction. Their nested transactions are savepoints, never independent commits.
func (s *DeliveryService) ImportDeliveryExcel(ctx context.Context, actor uint, actorName string, contents []byte) (ImportResult, error) {
	notes, err := parseDeliveryWorkbook(contents)
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		working := &DeliveryService{db: tx, now: s.now}
		var brands []model.Brand
		var materials []model.Material
		var units []model.Unit
		var bindings []model.MaterialUnit
		for _, dest := range []interface{}{&brands, &materials, &units, &bindings} {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Find(dest).Error; err != nil {
				return err
			}
		}
		brandIDs, materialIDs, unitIDs := map[string]uint{}, map[string]uint{}, map[string]uint{}
		materialCodes, unitNames := map[uint]string{}, map[uint]string{}
		for _, item := range brands {
			brandIDs[NormalizeUniqueKey(item.Code)] = item.ID
		}
		for _, item := range materials {
			materialIDs[NormalizeUniqueKey(item.Code)] = item.ID
			materialCodes[item.ID] = item.Code
		}
		for _, item := range units {
			unitIDs[NormalizeUniqueKey(item.Name)] = item.ID
			unitNames[item.ID] = item.Name
		}
		type bindingKey struct{ material, unit uint }
		bindingIDs := map[bindingKey]model.MaterialUnit{}
		for _, item := range bindings {
			bindingIDs[bindingKey{item.MaterialID, item.UnitID}] = item
		}
		for _, note := range notes {
			brandID := brandIDs[NormalizeUniqueKey(note.brand)]
			if brandID == 0 {
				return importProblems([]excelCellError{{deliverySheetName, note.row, "客户编号", "客户不存在"}})
			}
			var current model.DeliveryNote
			var existing []model.DeliveryDetail
			if note.number != "" {
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("number = ?", note.number).First(&current).Error; err != nil {
					if err == gorm.ErrRecordNotFound {
						return importProblems([]excelCellError{{deliverySheetName, note.row, "送货单号", "送货单不存在，新增时请留空单号"}})
					}
					return err
				}
				if _, err := PrepareDeliveryCommand(commandOf(current), note.version, actor, s.now(), DeliveryEdit); err != nil {
					return deliveryImportError(err, note)
				}
				if current.BrandID != brandID && NormalizeUniqueKey(current.BrandCodeSnapshot) == NormalizeUniqueKey(note.brand) {
					return importProblems([]excelCellError{{deliverySheetName, note.row, "客户编号", "客户编号已被其他客户复用，不能替换历史客户身份"}})
				}
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("note_id = ?", current.ID).Order("line_no, id").Find(&existing).Error; err != nil {
					return err
				}
			}
			// Match by stable material/binding identity and occurrence, not by row
			// position: inserting or changing a line cannot inherit another line's snapshot.
			type identityKey struct{ material, unit string }
			candidates := map[identityKey][]model.DeliveryDetail{}
			byID := map[uint]model.DeliveryDetail{}
			explicitIDs := map[uint]bool{}
			for _, old := range existing {
				byID[old.ID] = old
			}
			for _, line := range note.lines {
				if line.input.ID == nil {
					continue
				}
				id := *line.input.ID
				if _, exists := byID[id]; !exists || explicitIDs[id] {
					return importProblems([]excelCellError{{deliveryDetailSheetName, line.row, "明细ID", "明细ID不属于当前送货单或重复使用"}})
				}
				explicitIDs[id] = true
			}
			for _, old := range existing {
				code, name := materialCodes[old.MaterialID], unitNames[old.UnitID]
				if code == "" {
					code = old.MaterialCodeSnapshot
				}
				if name == "" {
					name = old.UnitNameSnapshot
				}
				key := identityKey{NormalizeUniqueKey(code), NormalizeUniqueKey(name)}
				candidates[key] = append(candidates[key], old)
			}
			inputs := make([]req.DeliveryDetailInput, 0, len(note.lines))
			for _, line := range note.lines {
				input := line.input
				input.MaterialID = materialIDs[NormalizeUniqueKey(line.material)]
				unitID := unitIDs[NormalizeUniqueKey(line.unit)]
				binding := bindingIDs[bindingKey{input.MaterialID, unitID}]
				input.MaterialUnitID = binding.ID
				if input.ID != nil {
					old := byID[*input.ID]
					code, name := materialCodes[old.MaterialID], unitNames[old.UnitID]
					if code == "" {
						code = old.MaterialCodeSnapshot
					}
					if name == "" {
						name = old.UnitNameSnapshot
					}
					if NormalizeUniqueKey(code) == NormalizeUniqueKey(line.material) {
						input.MaterialID = old.MaterialID
					}
					if NormalizeUniqueKey(name) == NormalizeUniqueKey(line.unit) {
						unitID = old.UnitID
					}
					binding = bindingIDs[bindingKey{input.MaterialID, unitID}]
					input.MaterialUnitID = binding.ID
					if input.MaterialID == old.MaterialID && unitID == old.UnitID {
						input.MaterialUnitID = old.MaterialUnitID
					}
				}
				key := identityKey{NormalizeUniqueKey(line.material), NormalizeUniqueKey(line.unit)}
				for input.ID == nil && len(candidates[key]) > 0 {
					old := candidates[key][0]
					candidates[key] = candidates[key][1:]
					if explicitIDs[old.ID] {
						continue
					}
					if input.MaterialID != 0 && input.MaterialID != old.MaterialID || unitID != 0 && unitID != old.UnitID {
						return importProblems([]excelCellError{{deliveryDetailSheetName, line.row, "明细ID", "历史编号或名称已被复用，请保留导出的明细ID以确认身份"}})
					}
					input.MaterialID, input.MaterialUnitID = old.MaterialID, old.MaterialUnitID
					id := old.ID
					input.ID = &id
					// Consume duplicate identities in their original occurrence order.
					break
				}
				if input.MaterialID == 0 {
					return importProblems([]excelCellError{{deliveryDetailSheetName, line.row, "物料编号", "物料不存在"}})
				}
				if input.MaterialUnitID == 0 || input.ID == nil && !binding.Enabled {
					return importProblems([]excelCellError{{deliveryDetailSheetName, line.row, "单位名称", "物料单位不可用"}})
				}
				inputs = append(inputs, input)
			}
			if note.number == "" {
				reservation, err := working.ReserveNumber(ctx, actor)
				if err != nil {
					return deliveryImportError(err, note)
				}
				_, err = working.Create(ctx, actor, actorName, req.CreateDeliveryInput{ReservationToken: reservation.Token, BrandID: brandID, DeliveredAt: note.delivered, Department: note.department, Details: inputs})
				if err != nil {
					return deliveryImportError(err, note)
				}
				result.CreatedCount++
			} else {
				_, err := working.Update(ctx, actor, actorName, req.UpdateDeliveryInput{VersionedID: req.VersionedID{ID: current.ID, Version: note.version}, BrandID: brandID, DeliveredAt: note.delivered, Department: note.department, Details: inputs})
				if err != nil {
					return deliveryImportError(err, note)
				}
				result.UpdatedCount++
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, dbError(err)
	}
	return result, nil
}

func deliveryImportError(err error, note deliveryExcelNote) error {
	domain, ok := AsDomainError(err)
	if !ok {
		return err
	}
	column := "送货单号"
	if domain.Field == "version" || domain.Code == VersionConflict {
		column = "版本号"
	}
	if domain.Field == "brandId" {
		column = "客户编号"
	}
	if domain.Field == "department" {
		column = "部门"
	}
	sheet, row := deliverySheetName, note.row
	if domain.LineNo > 0 && domain.LineNo <= len(note.lines) {
		sheet, row = deliveryDetailSheetName, note.lines[domain.LineNo-1].row
		column = map[string]string{"quantity": "数量", "unitPrice": "单价", "amount": "金额", "factor": "单位名称", "details": "物料编号"}[domain.Field]
		if column == "" {
			column = "物料编号"
		}
	}
	return NewDomainError(ImportFailed, "导入失败").WithErrors(domain.WithExcelLocation(sheet, row, column))
}

func (s *DeliveryService) ExportDeliveryExcel(ctx context.Context, query req.DeliveryListQuery) ([]byte, error) {
	var noteRows, detailRows [][]string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		db, err := deliveryListDB(tx, query)
		if err != nil {
			return err
		}
		var notes []model.DeliveryNote
		if err := db.Find(&notes).Error; err != nil {
			return err
		}
		if len(notes) == 0 {
			return nil
		}
		ids := make([]uint, 0, len(notes))
		for _, note := range notes {
			ids = append(ids, note.ID)
		}
		var brands []model.Brand
		if err := tx.Where("id IN (SELECT brand_id FROM wh_delivery_notes WHERE id IN ?)", ids).Find(&brands).Error; err != nil {
			return err
		}
		brandCodes := map[uint]string{}
		for _, brand := range brands {
			brandCodes[brand.ID] = brand.Code
		}
		type exportLine struct {
			model.DeliveryDetail
			ExportMaterialCode string
			ExportUnitName     string
		}
		var lines []exportLine
		if err := tx.Model(&model.DeliveryDetail{}).
			Select("wh_delivery_details.*, COALESCE(m.code, wh_delivery_details.material_code_snapshot) AS export_material_code, COALESCE(u.name, wh_delivery_details.unit_name_snapshot) AS export_unit_name").
			Joins("LEFT JOIN wh_materials m ON m.id = wh_delivery_details.material_id AND m.deleted_at IS NULL AND m.is_deleted = FALSE").
			Joins("LEFT JOIN wh_units u ON u.id = wh_delivery_details.unit_id AND u.deleted_at IS NULL AND u.is_deleted = FALSE").
			Where("wh_delivery_details.note_id IN ?", ids).Order("wh_delivery_details.note_id, wh_delivery_details.line_no, wh_delivery_details.id").Find(&lines).Error; err != nil {
			return err
		}
		byNote := map[uint][]exportLine{}
		for _, line := range lines {
			byNote[line.NoteID] = append(byNote[line.NoteID], line)
		}
		for _, note := range notes {
			code := brandCodes[note.BrandID]
			if code == "" {
				code = note.BrandCodeSnapshot
			}
			key := strconv.FormatUint(uint64(note.ID), 10)
			noteRows = append(noteRows, []string{key, note.Number, code, note.Department, note.DeliveredAt.UTC().Format(time.RFC3339Nano), strconv.FormatUint(note.Version, 10)})
			for _, line := range byNote[note.ID] {
				detailRows = append(detailRows, []string{key, line.ExportMaterialCode, line.ExportUnitName, line.Quantity.StringFixed(4), line.UnitPrice.StringFixed(4), line.Amount.StringFixed(2), line.Remark, strconv.FormatUint(uint64(line.ID), 10)})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return deliveryWorkbook(noteRows, detailRows)
}
