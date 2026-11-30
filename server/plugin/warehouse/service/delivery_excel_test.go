package service

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func deliveryExcelFile(t *testing.T, notes, lines [][]string) []byte {
	t.Helper()
	data, err := deliveryWorkbook(notes, lines)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func editDeliveryExcel(t *testing.T, data []byte, change func(*excelize.File)) []byte {
	t.Helper()
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	change(book)
	result, err := workbookBytes(book)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func setDeliveryExcelCell(t *testing.T, book *excelize.File, sheet, cell, value string) {
	t.Helper()
	if err := book.SetCellStr(sheet, cell, value); err != nil {
		t.Fatal(err)
	}
}

func requireDeliveryExcelProblem(t *testing.T, err error, sheet string, row int, column string) *DomainError {
	t.Helper()
	domain, ok := AsDomainError(err)
	if !ok || domain.Code != ImportFailed {
		t.Fatalf("expected import failure, got %v", err)
	}
	for _, problem := range domain.Errors {
		if problem.Sheet == sheet && problem.LineNo == row && problem.Column == column && problem.Message != "" {
			return problem
		}
	}
	t.Fatalf("missing %s row %d column %s in %#v", sheet, row, column, domain.BusinessError())
	return nil
}

func countDeliveryRows(t *testing.T, db *gorm.DB, dest interface{}) int64 {
	t.Helper()
	var count int64
	if err := db.Model(dest).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestDeliveryExcelTemplateAndMultiNoteImport(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	template, err := DeliveryTemplate()
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(template))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, tc := range []struct {
		sheet   string
		headers []string
	}{
		{deliverySheetName, []string{"单据标识*", "送货单号", "客户编号*", "部门", "送货日期*", "版本号"}},
		{deliveryDetailSheetName, []string{"单据标识*", "物料编号*", "单位名称*", "数量*", "单价*", "金额", "备注", "明细ID"}},
	} {
		rows, err := book.GetRows(tc.sheet)
		if err != nil || len(rows) != 1 {
			t.Fatalf("template rows=%#v err=%v", rows, err)
		}
		if fmt.Sprint(rows[0]) != fmt.Sprint(tc.headers) {
			t.Fatalf("headers=%#v", rows[0])
		}
	}
	instructions, err := book.GetRows("填写说明")
	if err != nil || len(instructions) < 2 {
		t.Fatalf("instructions=%#v err=%v", instructions, err)
	}
	data := deliveryExcelFile(t,
		[][]string{{"first", "", "b1", "新部门", "2026-10-31", ""}, {"second", "", "B1", "", "2026-10-31T09:30:00.123456+08:00", ""}},
		[][]string{{"first", "m1", "斤", "3", "9", "10", "首行"}, {"second", "M1", "斤", "0", "0", "12.34", "零数量"}, {"first", "M1", "斤", "2", "1.2345", "", "计算金额"}})
	// The documented seven-column input works without the optional identity header.
	data = editDeliveryExcel(t, data, func(book *excelize.File) {
		if err := book.RemoveCol(deliveryDetailSheetName, "H"); err != nil {
			t.Fatal(err)
		}
	})
	result, err := s.ImportDeliveryExcel(context.Background(), 4, "导入人", data)
	if err != nil || result.CreatedCount != 2 || result.UpdatedCount != 0 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	page, err := s.List(context.Background(), req.DeliveryListQuery{SortQuery: req.SortQuery{SortBy: "number", SortOrder: "ascending"}})
	if err != nil || len(page.List) != 2 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	first, err := s.Detail(context.Background(), page.List[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Details) != 2 || first.Note.Status != "draft" || first.Note.TotalAmount.StringFixed(2) != "12.47" || first.Details[0].UnitPrice.StringFixed(4) != "3.3333" || first.Details[0].Remark != "首行" || first.Details[1].Remark != "计算金额" {
		t.Fatalf("first=%#v", first)
	}
	wantDate := time.Date(2026, 10, 30, 16, 0, 0, 0, time.UTC)
	if !first.Note.DeliveredAt.Equal(wantDate) {
		t.Fatalf("date=%s", first.Note.DeliveredAt)
	}
	second, err := s.Detail(context.Background(), page.List[1].ID)
	if err != nil || len(second.Details) != 1 || !second.Details[0].Quantity.IsZero() || second.Details[0].Amount.StringFixed(2) != "12.34" {
		t.Fatalf("second=%#v err=%v", second, err)
	}
	if countDeliveryRows(t, db, &model.NumberReservation{}) != 2 || countDeliveryRows(t, db, &model.DeliveryDetail{}) != 3 {
		t.Fatal("missing persisted lines or reservations")
	}
}

func TestDeliveryExcelRoundTripKeepsDuplicateLineIdentityAndSnapshots(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	data := deliveryExcelFile(t, [][]string{{"one", "", "B1", "销售部", "2026-10-31", ""}}, [][]string{{"one", "M1", "斤", "1", "2", "", "first"}, {"one", "M1", "斤", "2", "3", "", "second"}})
	if _, err := s.ImportDeliveryExcel(ctx, 4, "编辑人", data); err != nil {
		t.Fatal(err)
	}
	page, err := s.List(ctx, req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Detail(ctx, page.List[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	// Give duplicate identities distinct historical snapshots, then change all live labels.
	if err := db.Model(&model.DeliveryDetail{}).Where("id = ?", before.Details[1].ID).Updates(map[string]interface{}{"factor": "7", "material_name_snapshot": "第二行历史名称"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		dest   interface{}
		fields map[string]interface{}
	}{
		{&model.Material{}, map[string]interface{}{"code": "M-new", "name": "当前名称"}},
		{&model.Unit{}, map[string]interface{}{"name": "新单位"}},
		{&model.Brand{}, map[string]interface{}{"code": "B-new", "name": "当前客户"}},
		{&model.MaterialUnit{}, map[string]interface{}{"factor": "9", "enabled": false}},
	} {
		if err := db.Model(change.dest).Where("id = 1").Updates(change.fields).Error; err != nil {
			t.Fatal(err)
		}
	}
	exported, err := s.ExportDeliveryExcel(ctx, req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	edited := editDeliveryExcel(t, exported, func(book *excelize.File) {
		rows, err := book.GetRows(deliveryDetailSheetName)
		if err != nil {
			t.Fatal(err)
		}
		if rows[1][1] != "M-new" || rows[1][2] != "新单位" {
			t.Fatalf("export current refs=%#v", rows)
		}
		for row, values := range [][]string{rows[2], rows[1]} {
			for column, value := range values {
				cell, _ := excelize.CoordinatesToCellName(column+1, row+2)
				setDeliveryExcelCell(t, book, deliveryDetailSheetName, cell, value)
			}
		}
		setDeliveryExcelCell(t, book, deliveryDetailSheetName, "D2", "4")
		setDeliveryExcelCell(t, book, deliveryDetailSheetName, "F2", "11.11")
	})
	result, err := s.ImportDeliveryExcel(ctx, 4, "更新人", edited)
	if err != nil || result.UpdatedCount != 1 || result.CreatedCount != 0 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	after, err := s.Detail(ctx, before.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Note.Version != before.Note.Version+1 || after.Note.Number != before.Note.Number || after.Note.BrandCodeSnapshot != before.Note.BrandCodeSnapshot {
		t.Fatalf("note changed=%#v", after.Note)
	}
	if len(after.Details) != 2 || after.Details[0].ID != before.Details[1].ID || after.Details[1].ID != before.Details[0].ID || after.Details[0].Factor.String() != "7" || after.Details[0].BaseQuantity.String() != "28" || after.Details[0].MaterialNameSnapshot != "第二行历史名称" || after.Details[0].Amount.StringFixed(2) != "11.11" || after.Details[1].Factor.String() != "1" {
		t.Fatalf("snapshot identity=%#v", after.Details)
	}
	_, err = s.ImportDeliveryExcel(ctx, 4, "过期人", exported)
	problem := requireDeliveryExcelProblem(t, err, deliverySheetName, 2, "版本号")
	if problem.Code != VersionConflict || problem.CurrentVersion != after.Note.Version {
		t.Fatalf("version conflict=%#v", problem)
	}
}

func TestDeliveryExcelWholeFileRollbackIncludesUpdatesDepartmentsAndNumbers(t *testing.T) {
	for _, failure := range []string{"unknown material", "unknown number", "database write"} {
		t.Run(failure, func(t *testing.T) {
			db, s := persistedDeliveryFixture(t)
			before := createPersistedDelivery(t, s, false, "1", "2")
			reservations := countDeliveryRows(t, db, &model.NumberReservation{})
			departments := countDeliveryRows(t, db, &model.Department{})
			imports := countDeliveryRows(t, db, &model.DepartmentImport{})
			var counterBefore model.NumberCounter
			if err := db.First(&counterBefore).Error; err != nil {
				t.Fatal(err)
			}
			notes := [][]string{{"edit", before.Note.Number, "B1", "事务新增部门", "2026-10-31", strconv.FormatUint(before.Note.Version, 10)}, {"new", "", "B1", "事务新增部门", "2026-10-31", ""}, {"bad", "", "B1", "", "2026-10-31", ""}}
			lines := [][]string{{"edit", "M1", "斤", "7", "8", "", "changed"}, {"new", "M1", "斤", "1", "2", "", ""}, {"bad", "M1", "斤", "2", "3", "", "reject"}}
			if failure == "unknown material" {
				lines[2][1] = "missing"
			}
			if failure == "unknown number" {
				notes[2][1] = "SK000000000001"
			}
			if failure == "database write" {
				if err := db.Exec("CREATE TRIGGER reject_excel_line BEFORE INSERT ON wh_delivery_details WHEN NEW.remark = 'reject' BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
					t.Fatal(err)
				}
			}
			result, err := s.ImportDeliveryExcel(context.Background(), 4, "导入人", deliveryExcelFile(t, notes, lines))
			if err == nil || result.CreatedCount != 0 || result.UpdatedCount != 0 {
				t.Fatalf("failed import result=%#v err=%v", result, err)
			}
			if failure == "unknown material" {
				requireDeliveryExcelProblem(t, err, deliveryDetailSheetName, 4, "物料编号")
			}
			if failure == "unknown number" {
				requireDeliveryExcelProblem(t, err, deliverySheetName, 4, "送货单号")
			}
			after, err := s.Detail(context.Background(), before.Note.ID)
			if err != nil || after.Note.Version != before.Note.Version || after.Note.Department != before.Note.Department || len(after.Details) != 1 || after.Details[0].ID != before.Details[0].ID || !after.Details[0].Amount.Equal(before.Details[0].Amount) {
				t.Fatalf("partial update=%#v err=%v", after, err)
			}
			if countDeliveryRows(t, db, &model.DeliveryNote{}) != 1 || countDeliveryRows(t, db, &model.DeliveryDetail{}) != 1 || countDeliveryRows(t, db, &model.NumberReservation{}) != reservations || countDeliveryRows(t, db, &model.Department{}) != departments || countDeliveryRows(t, db, &model.DepartmentImport{}) != imports {
				t.Fatal("partial transaction rows survived")
			}
			var counterAfter model.NumberCounter
			if err := db.First(&counterAfter).Error; err != nil || counterAfter.LastValue != counterBefore.LastValue {
				t.Fatalf("number counter=%#v err=%v", counterAfter, err)
			}
		})
	}
}

func TestDeliveryExcelReviewedExportCannotOverwriteAndRollsBackEarlierNote(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	for _, reviewed := range []bool{true, false} {
		note := createPersistedDelivery(t, s, reviewed, "1", "2")
		if !reviewed {
			if _, err := s.Review(ctx, 4, "审核人", req.ReviewDeliveryInput{VersionedID: req.VersionedID{ID: note.Note.ID}}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ReReview(ctx, 4, req.ReReviewDeliveryInput{VersionedID: req.VersionedID{ID: note.Note.ID}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	exported, err := s.ExportDeliveryExcel(ctx, req.DeliveryListQuery{PageQuery: req.PageQuery{Page: 99, PageSize: 1}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseDeliveryWorkbook(exported)
	if err != nil || len(parsed) != 2 {
		t.Fatalf("export ignored pagination=%#v err=%v", parsed, err)
	}
	for _, note := range parsed {
		data := deliveryExcelFile(t, [][]string{{"new", "", "B1", "不能保存", "2026-10-31", ""}, {"existing", note.number, "B1", "", "2026-10-31", ""}}, [][]string{{"new", "M1", "斤", "1", "2", "", ""}, {"existing", "M1", "斤", "1", "2", "", ""}})
		_, err := s.ImportDeliveryExcel(ctx, 4, "导入人", data)
		problem := requireDeliveryExcelProblem(t, err, deliverySheetName, 3, "送货单号")
		if problem.Code != StateConflict || countDeliveryRows(t, db, &model.DeliveryNote{}) != 2 || countDeliveryRows(t, db, &model.NumberReservation{}) != 2 {
			t.Fatalf("review overwrite/rollback=%#v", problem)
		}
	}
}

func TestDeliveryExcelExportUsesListFiltersAndSortWithoutPagination(t *testing.T) {
	_, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	data := deliveryExcelFile(t, [][]string{{"a", "", "B1", "目标部门", "2026-10-29", ""}, {"b", "", "B1", "目标部门", "2026-10-30", ""}, {"c", "", "B1", "其他部门", "2026-10-31", ""}}, [][]string{{"a", "M1", "斤", "1", "2", "", "查找"}, {"b", "M1", "斤", "2", "2", "", "查找"}, {"c", "M1", "斤", "3", "2", "", "无关"}})
	if _, err := s.ImportDeliveryExcel(ctx, 4, "导入人", data); err != nil {
		t.Fatal(err)
	}
	query := req.DeliveryListQuery{Department: "目标", MaterialIDs: "1", DetailRemark: "查找", Status: "draft", UpdatedBy: "修改人", SortQuery: req.SortQuery{SortBy: "number", SortOrder: "ascending"}, PageQuery: req.PageQuery{Page: 2, PageSize: 1}}
	listed, err := s.List(ctx, query)
	if err != nil || listed.Total != 2 || len(listed.List) != 1 {
		t.Fatalf("list=%#v err=%v", listed, err)
	}
	data, err = s.ExportDeliveryExcel(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseDeliveryWorkbook(data)
	if err != nil || len(parsed) != 2 || parsed[1].number != listed.List[0].Number || parsed[0].number >= parsed[1].number {
		t.Fatalf("export=%#v err=%v", parsed, err)
	}
	query.MaterialIDs = "0"
	if _, err := s.ExportDeliveryExcel(ctx, query); err == nil {
		t.Fatal("export bypassed list validation")
	}
	query.MaterialIDs, query.SortBy = "1", "injected"
	if _, err := s.ExportDeliveryExcel(ctx, query); err == nil {
		t.Fatal("export bypassed sort validation")
	}
}

func TestDeliveryExcelImportsNegativeValues(t *testing.T) {
	_, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	data := deliveryExcelFile(t, [][]string{{"one", "", "B1", "", "2026-10-31", ""}}, [][]string{
		{"one", "M1", "斤", "-3", "1", "10", ""},
		{"one", "M1", "斤", "2", "-1.25", "", ""},
		{"one", "M1", "斤", "2", "1", "-4", ""},
	})
	if _, err := s.ImportDeliveryExcel(ctx, 4, "导入人", data); err != nil { t.Fatal(err) }
	page, err := s.List(ctx, req.DeliveryListQuery{})
	if err != nil || len(page.List) != 1 { t.Fatalf("page=%#v err=%v", page, err) }
	result, err := s.Detail(ctx, page.List[0].ID)
	if err != nil || len(result.Details) != 3 { t.Fatalf("detail=%#v err=%v", result, err) }
	if result.Details[0].UnitPrice.StringFixed(4) != "-3.3333" || result.Details[1].Amount.StringFixed(2) != "-2.50" || result.Details[2].UnitPrice.StringFixed(4) != "-2.0000" || result.Note.TotalAmount.StringFixed(2) != "3.50" {
		t.Fatalf("negative values not preserved: %#v", result)
	}
}

func TestDeliveryExcelValidationLocations(t *testing.T) {
	for _, tc := range []struct {
		name, sheet, cell, value, column string
		row                              int
	}{
		{"unknown brand", deliverySheetName, "C2", "missing", "客户编号", 2},
		{"unknown material", deliveryDetailSheetName, "B2", "missing", "物料编号", 2},
		{"unknown unit", deliveryDetailSheetName, "C2", "missing", "单位名称", 2},
		{"invalid signed quantity", deliveryDetailSheetName, "D2", "--1", "数量", 2},
		{"scientific price", deliveryDetailSheetName, "E2", "1e3", "单价", 2},
		{"bad price despite amount", deliveryDetailSheetName, "E2", "NaN", "单价", 2},
		{"precision quantity", deliveryDetailSheetName, "D2", "0.00001", "数量", 2},
		{"precision amount", deliveryDetailSheetName, "F2", "1.001", "金额", 2},
		{"zero version", deliverySheetName, "F2", "0", "版本号", 2},
		{"invalid date", deliverySheetName, "E2", "NaN", "送货日期", 2},
		{"orphan line", deliveryDetailSheetName, "A2", "missing", "单据标识", 2},
		{"foreign detail", deliveryDetailSheetName, "H2", "999", "明细ID", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, s := persistedDeliveryFixture(t)
			data := deliveryExcelFile(t, [][]string{{"one", "", "B1", "", "2026-10-31", ""}}, [][]string{{"one", "M1", "斤", "1", "2", "3", ""}})
			data = editDeliveryExcel(t, data, func(book *excelize.File) { setDeliveryExcelCell(t, book, tc.sheet, tc.cell, tc.value) })
			_, err := s.ImportDeliveryExcel(context.Background(), 4, "导入人", data)
			requireDeliveryExcelProblem(t, err, tc.sheet, tc.row, tc.column)
			if countDeliveryRows(t, db, &model.DeliveryNote{}) != 0 || countDeliveryRows(t, db, &model.NumberReservation{}) != 0 {
				t.Fatal("invalid file wrote business data")
			}
		})
	}
}

func TestDeliveryExcelDeletedReusedCodeKeepsExplicitHistoricalIdentity(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	created := createPersistedDelivery(t, s, false, "3", "10")
	if err := db.Delete(&model.Material{}, 1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.MaterialUnit{}).Where("id = 1").Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	replacement := model.Material{Code: "M1", Name: "新实体", BrandID: 1, CategoryID: 1}
	if err := db.Create(&replacement).Error; err != nil {
		t.Fatal(err)
	}
	data, err := s.ExportDeliveryExcel(ctx, req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ImportDeliveryExcel(ctx, 4, "导入人", data)
	if err != nil || result.UpdatedCount != 1 {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	after, err := s.Detail(ctx, created.Note.ID)
	if err != nil || after.Details[0].ID != created.Details[0].ID || after.Details[0].MaterialID != created.Details[0].MaterialID || after.Details[0].MaterialNameSnapshot != created.Details[0].MaterialNameSnapshot || after.Details[0].MaterialID == replacement.ID {
		t.Fatalf("reused code changed history=%#v err=%v", after, err)
	}
}

func TestDeliveryExcelRejectsFormulaAndDuplicateIdentifiers(t *testing.T) {
	for _, kind := range []string{"formula", "duplicate key", "duplicate number", "duplicate detail ID"} {
		t.Run(kind, func(t *testing.T) {
			_, s := persistedDeliveryFixture(t)
			created := createPersistedDelivery(t, s, false, "1", "2")
			notes := [][]string{{"a", created.Note.Number, "B1", "", "2026-10-31", ""}, {"b", "", "B1", "", "2026-10-31", ""}}
			lines := [][]string{{"a", "M1", "斤", "1", "2", "", "", strconv.FormatUint(uint64(created.Details[0].ID), 10)}, {"b", "M1", "斤", "1", "2", "", ""}}
			sheet, row, column := deliveryDetailSheetName, 2, "数量"
			if kind == "duplicate key" {
				notes[1][0] = "a"
				sheet, row, column = deliverySheetName, 3, "单据标识"
			}
			if kind == "duplicate number" {
				notes[1][1] = created.Note.Number
				sheet, row, column = deliverySheetName, 3, "送货单号"
			}
			if kind == "duplicate detail ID" {
				lines = append(lines, append([]string(nil), lines[0]...))
				row, column = 4, "明细ID"
			}
			data := deliveryExcelFile(t, notes, lines)
			if kind == "formula" {
				data = editDeliveryExcel(t, data, func(book *excelize.File) {
					if err := book.SetCellFormula(deliveryDetailSheetName, "D2", "1+1"); err != nil {
						t.Fatal(err)
					}
				})
			}
			_, err := s.ImportDeliveryExcel(context.Background(), 4, "导入人", data)
			requireDeliveryExcelProblem(t, err, sheet, row, column)
		})
	}
}

func TestDeliveryExcelReplacementAndChangedReferenceRefreshSnapshot(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	ctx := context.Background()
	data := deliveryExcelFile(t, [][]string{{"one", "", "B1", "", "2026-10-31", ""}}, [][]string{{"one", "M1", "斤", "1", "2", "", "keep"}, {"one", "M1", "斤", "2", "3", "", "remove"}})
	if _, err := s.ImportDeliveryExcel(ctx, 4, "导入人", data); err != nil {
		t.Fatal(err)
	}
	page, err := s.List(ctx, req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Detail(ctx, page.List[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	material := model.Material{Code: "M2", Name: "新物料", BrandID: 1, CategoryID: 1}
	if err := db.Create(&material).Error; err != nil {
		t.Fatal(err)
	}
	binding := model.MaterialUnit{MaterialID: material.ID, UnitID: 1, Factor: decimalValue("5"), IsBase: true, Enabled: true}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}
	exported, err := s.ExportDeliveryExcel(ctx, req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	edited := editDeliveryExcel(t, exported, func(book *excelize.File) {
		if err := book.RemoveRow(deliveryDetailSheetName, 3); err != nil {
			t.Fatal(err)
		}
		setDeliveryExcelCell(t, book, deliveryDetailSheetName, "B2", "M2")
		setDeliveryExcelCell(t, book, deliveryDetailSheetName, "D2", "4")
		setDeliveryExcelCell(t, book, deliveryDetailSheetName, "F2", "")
	})
	if _, err := s.ImportDeliveryExcel(ctx, 4, "导入人", edited); err != nil {
		t.Fatal(err)
	}
	after, err := s.Detail(ctx, before.Note.ID)
	if err != nil || len(after.Details) != 1 || after.Details[0].ID != before.Details[0].ID || after.Details[0].MaterialID != material.ID || after.Details[0].MaterialUnitID != binding.ID || after.Details[0].MaterialNameSnapshot != material.Name || after.Details[0].Factor.String() != "5" || after.Details[0].BaseQuantity.String() != "20" {
		t.Fatalf("replacement=%#v err=%v", after, err)
	}
	var removed model.DeliveryDetail
	if err := db.Unscoped().First(&removed, before.Details[1].ID).Error; err != nil || !removed.DeletedAt.Valid || removed.DeletedBy == nil || *removed.DeletedBy != 4 {
		t.Fatalf("removed detail audit=%#v err=%v", removed, err)
	}
}

func TestDeliveryExcelStaleLaterNoteRollsBackEarlierCreation(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	created := createPersistedDelivery(t, s, false, "1", "2")
	if _, err := s.Update(context.Background(), 4, "编辑人", req.UpdateDeliveryInput{VersionedID: req.VersionedID{ID: created.Note.ID}, BrandID: 1, DeliveredAt: created.Note.DeliveredAt, Details: deliveryInput("", "2", "3").Details}); err != nil {
		t.Fatal(err)
	}
	data := deliveryExcelFile(t, [][]string{{"new", "", "B1", "新部门", "2026-10-31", ""}, {"stale", created.Note.Number, "B1", "", "2026-10-31", strconv.FormatUint(created.Note.Version, 10)}}, [][]string{{"new", "M1", "斤", "1", "2", "", ""}, {"stale", "M1", "斤", "2", "3", "", ""}})
	_, err := s.ImportDeliveryExcel(context.Background(), 4, "导入人", data)
	problem := requireDeliveryExcelProblem(t, err, deliverySheetName, 3, "版本号")
	if problem.Code != VersionConflict || countDeliveryRows(t, db, &model.DeliveryNote{}) != 1 || countDeliveryRows(t, db, &model.NumberReservation{}) != 1 {
		t.Fatalf("version rollback=%#v", problem)
	}
}

func TestDeliveryExcelSerialDatesHonorWorkbookEpoch(t *testing.T) {
	for _, date1904 := range []bool{false, true} {
		t.Run(strconv.FormatBool(date1904), func(t *testing.T) {
			data := deliveryExcelFile(t, [][]string{{"one", "", "B1", "", "1", ""}}, [][]string{{"one", "M1", "斤", "0", "0", "", ""}})
			data = editDeliveryExcel(t, data, func(book *excelize.File) {
				if err := book.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &date1904}); err != nil {
					t.Fatal(err)
				}
			})
			parsed, err := parseDeliveryWorkbook(data)
			want, dateErr := excelize.ExcelDateToTime(1, date1904)
			if dateErr != nil {
				t.Fatal(dateErr)
			}
			want = time.Date(want.Year(), want.Month(), want.Day(), 0, 0, 0, 0, time.FixedZone("Asia/Shanghai", 8*60*60)).UTC()
			if err != nil || len(parsed) != 1 || !parsed[0].delivered.Equal(want) {
				t.Fatalf("epoch=%t parsed=%#v err=%v", date1904, parsed, err)
			}
		})
	}
}
