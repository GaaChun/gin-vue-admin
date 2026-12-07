package service

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func statementCell(t *testing.T, book *excelize.File, sheet, cell string) string {
	t.Helper()
	value, err := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestCustomerStatementUsesSuppliedTemplateAndDynamicMonthlySheets(t *testing.T) {
	original, err := os.ReadFile("../../../resource/excel/customer_statement_template.xlsx")
	if err != nil || !bytes.Equal(original, customerStatementTemplate) {
		t.Fatalf("shared embedded workbook must match the supplied template: %v", err)
	}
	db, deliveries := persistedDeliveryFixture(t)
	ctx := context.Background()
	add := func(date, department, amount string, reviewed bool) *DeliveryDetail {
		t.Helper()
		note := createPersistedDelivery(t, deliveries, reviewed, "1", amount)
		day, err := time.Parse(time.RFC3339, date)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.DeliveryNote{}).Where("id = ?", note.Note.ID).Updates(map[string]any{"delivered_at": day.UTC(), "department": department}).Error; err != nil {
			t.Fatal(err)
		}
		return note
	}
	for _, department := range []string{"中厨", "福食", "点心", "烧味", "刺身", "西厨", "酒吧"} {
		add("2024-01-01T00:00:00+08:00", department, "0.10", true)
	}
	add("2024-01-01T01:00:00+08:00", "中厨", "0.20", true)
	feb := add("2024-02-29T23:59:59+08:00", "点心", "1.23", true)
	if _, err := deliveries.ReReview(ctx, 4, req.ReReviewDeliveryInput{VersionedID: req.VersionedID{ID: feb.Note.ID}}); err != nil {
		t.Fatal(err)
	}
	add("2023-12-31T23:59:59+08:00", "越界", "100", true)
	add("2024-04-01T00:00:00+08:00", "越界", "100", true)
	add("2024-01-01T00:00:00+08:00", "未审核", "100", false)
	deleted := add("2024-01-01T00:00:00+08:00", "已删单据", "100", true)
	if err := db.Delete(&model.DeliveryNote{}, deleted.Note.ID).Error; err != nil {
		t.Fatal(err)
	}
	deletedDetail := add("2024-01-01T00:00:00+08:00", "已删明细", "100", true)
	if err := db.Delete(&model.DeliveryDetail{}, deletedDetail.Details[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	otherCustomer := add("2024-01-01T00:00:00+08:00", "其他客户", "100", true)
	if err := db.Model(&model.DeliveryNote{}).Where("id = ?", otherCustomer.Note.ID).Update("brand_id", 999).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Brand{}).Where("id = ?", 1).Update("name", "当前客户名称").Error; err != nil {
		t.Fatal(err)
	}
	data, err := NewReconciliationService(db).CustomerStatement(ctx, req.CustomerStatementInput{BrandID: 1, MonthFrom: "2024-01", MonthTo: "2024-03"})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if !reflect.DeepEqual(book.GetSheetList(), []string{"2024-01", "2024-02", "2024-03"}) {
		t.Fatalf("sheets=%v", book.GetSheetList())
	}
	for _, check := range []struct{ sheet, end, total, value string }{
		{"2024-01", "I1", "I6", "0.90"},
		{"2024-02", "C1", "C6", "1.23"},
		{"2024-03", "B1", "B5", "0.00"},
	} {
		if got := statementCell(t, book, check.sheet, "A1"); got != "当前客户名称" {
			t.Fatalf("%s customer=%s", check.sheet, got)
		}
		merges, err := book.GetMergeCells(check.sheet)
		if err != nil || len(merges) != 1 || merges[0].GetStartAxis() != "A1" || merges[0].GetEndAxis() != check.end {
			t.Fatalf("%s title merges=%v err=%v", check.sheet, merges, err)
		}
		got := statementCell(t, book, check.sheet, check.total)
		if !decimal.RequireFromString(got).Equal(decimal.RequireFromString(check.value)) {
			t.Fatalf("%s total=%s expected=%s", check.sheet, got, check.value)
		}
		cellType, err := book.GetCellType(check.sheet, check.total)
		if err != nil || (cellType != excelize.CellTypeNumber && cellType != excelize.CellTypeUnset) {
			t.Fatalf("total must be numeric: type=%v err=%v", cellType, err)
		}
	}
	if got := statementCell(t, book, "2024-02", "B2"); got != "点心" {
		t.Fatalf("monthly departments leaked: %s", got)
	}
	if got := statementCell(t, book, "2024-02", "B3"); got != "1.23" {
		t.Fatalf("leap-day amount=%s", got)
	}
	dateSerial := decimal.RequireFromString(statementCell(t, book, "2024-01", "A3")).InexactFloat64()
	date, err := excelize.ExcelDateToTime(dateSerial, false)
	if err != nil || date.Format("2006-01-02") != "2024-01-01" {
		t.Fatalf("Shanghai month boundary date=%s err=%v", date, err)
	}
	if got, err := book.GetCellValue("2024-02", "A3"); err != nil || got != "2024年2月29日" {
		t.Fatalf("Chinese date=%q err=%v", got, err)
	}
	for _, sheet := range book.GetSheetList() {
		rows, err := book.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		for row, values := range rows {
			for col := range values {
				cell, _ := excelize.CoordinatesToCellName(col+1, row+1)
				id, _ := book.GetCellStyle(sheet, cell)
				style, err := book.GetStyle(id)
				if err != nil || style.Alignment == nil || style.Alignment.Horizontal != "center" || style.Alignment.Vertical != "center" {
					t.Fatalf("uncentered %s/%s: %v", sheet, cell, err)
				}
			}
		}
	}
	if got := statementCell(t, book, "2024-01", "A4"); got != "" {
		t.Fatalf("empty date retained: %s", got)
	}
	for _, cell := range []string{"J2", "M5", "R38"} {
		if got := statementCell(t, book, "2024-01", cell); got != "" {
			t.Fatalf("template sample survived at %s: %s", cell, got)
		}
	}
}

func TestCustomerStatementRejectsInvalidInputs(t *testing.T) {
	for _, in := range []req.CustomerStatementInput{
		{MonthFrom: "2024-01", MonthTo: "2024-01"},
		{BrandID: 1, MonthFrom: "2024-13", MonthTo: "2024-01"},
		{BrandID: 1, MonthFrom: "2024-02", MonthTo: "2024-01"},
		{BrandID: 1, MonthFrom: "24-01", MonthTo: "2024-01"},
		{BrandID: 1, MonthFrom: "1899-01", MonthTo: "2024-01"},
		{BrandID: 1, MonthFrom: "2024-01", MonthTo: "2024-01", AmountMode: "unknown"},
		{BrandID: 1, MonthFrom: "2024-01", MonthTo: "2024-01", DailyTotalMode: "unknown"},
	} {
		if _, err := NewReconciliationService(nil).CustomerStatement(context.Background(), in); err == nil {
			t.Fatalf("invalid input accepted: %+v", in)
		}
	}
}

func TestCustomerStatementMissingCustomerAndHistoricalNameFallback(t *testing.T) {
	db, deliveries := persistedDeliveryFixture(t)
	s := NewReconciliationService(db)
	input := req.CustomerStatementInput{BrandID: 999, MonthFrom: "2026-10", MonthTo: "2026-10"}
	if _, err := s.CustomerStatement(context.Background(), input); err == nil {
		t.Fatal("unknown customer accepted")
	}
	note := createPersistedDelivery(t, deliveries, true, "1", "3")
	if err := db.Delete(&model.Brand{}, 1).Error; err != nil {
		t.Fatal(err)
	}
	input.BrandID = 1
	data, err := s.CustomerStatement(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if got := statementCell(t, book, "2026-10", "A1"); got != note.Note.BrandNameSnapshot {
		t.Fatalf("historical customer=%s expected=%s", got, note.Note.BrandNameSnapshot)
	}
}

func TestCustomerStatementCrossYearAndEmptyDepartmentRetainTextAndLayout(t *testing.T) {
	from := time.Date(2023, 12, 1, 0, 0, 0, 0, statementZone)
	item := line("件", 1, "1", "1", "0.00", "1")
	item.DeliveredAt = time.Date(2024, 1, 1, 0, 0, 0, 0, statementZone)
	item.Department = ""
	data, err := buildCustomerStatement("=客户名称", from, from.AddDate(0, 2, 0), []ReconciliationLine{item})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if !reflect.DeepEqual(book.GetSheetList(), []string{"2023-12", "2024-01"}) {
		t.Fatalf("cross-year sheets=%v", book.GetSheetList())
	}
	if got := statementCell(t, book, "2024-01", "B2"); got != "未填写部门" {
		t.Fatalf("empty department lost: %s", got)
	}
	if got := statementCell(t, book, "2024-01", "B3"); got != "0.00" {
		t.Fatalf("actual zero amount must not be blank: %s", got)
	}
	if got := statementCell(t, book, "2024-01", "B4"); got != "" {
		t.Fatalf("missing amount must be blank: %s", got)
	}
	if formula, err := book.GetCellFormula("2024-01", "A1"); err != nil || formula != "" {
		t.Fatalf("customer name became formula: %s err=%v", formula, err)
	}
	template, err := excelize.OpenReader(bytes.NewReader(customerStatementTemplate))
	if err != nil {
		t.Fatal(err)
	}
	defer template.Close()
	for _, pair := range [][2]string{{"A", "A"}, {"B", "B"}, {"C", "G"}} {
		got, _ := book.GetColWidth("2024-01", pair[0])
		want, _ := template.GetColWidth("8月", pair[1])
		if got != want {
			t.Fatalf("width %s=%v expected template %s=%v", pair[0], got, pair[1], want)
		}
	}
}

func TestCustomerStatementAmountModesRoundLinesBeforeSumming(t *testing.T) {
	for _, test := range []struct {
		name      string
		amounts   []string
		floor     string
		normal    string
		xinhui    string
		inclusive string
	}{
		{"whole", []string{"10"}, "10", "10", "10", "10"},
		{"below half", []string{"10.4"}, "10", "10.4", "10", "10"},
		{"exact half", []string{"10.5"}, "10.5", "10.5", "10.5", "10.5"},
		{"below threshold", []string{"10.79"}, "10.5", "10.79", "10.5", "10.5"},
		{"exact threshold", []string{"10.8"}, "10.5", "10.8", "10.5", "11"},
		{"above threshold", []string{"10.81"}, "10.5", "10.81", "11", "11"},
		{"below next whole", []string{"10.99"}, "10.5", "10.99", "11", "11"},
		{"round each line not aggregate", []string{"10.4", "10.8"}, "20.5", "21.2", "20.5", "21"},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, deliveries := persistedDeliveryFixture(t)
			for _, amount := range test.amounts {
				note := createPersistedDelivery(t, deliveries, true, "1", amount)
				day := time.Date(2026, 10, 1, 0, 0, 0, 0, statementZone)
				if err := db.Model(&model.DeliveryNote{}).Where("id = ?", note.Note.ID).Update("delivered_at", day.UTC()).Error; err != nil {
					t.Fatal(err)
				}
			}
			service := NewReconciliationService(db)
			for _, mode := range []string{"floorHalf", "normal", "", "xinhuiDengjiaosha", "xinhuiDengjiaoshaInclusive"} {
				input := req.CustomerStatementInput{BrandID: 1, MonthFrom: "2026-10", MonthTo: "2026-10", AmountMode: mode}
				data, err := service.CustomerStatement(context.Background(), input)
				if err != nil {
					t.Fatal(err)
				}
				book, err := excelize.OpenReader(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				want := test.normal
				if mode == "floorHalf" {
					want = test.floor
				}
				if mode == "xinhuiDengjiaosha" {
					want = test.xinhui
				}
				if mode == "xinhuiDengjiaoshaInclusive" {
					want = test.inclusive
				}
				for _, cell := range []string{"B3", "C3", "B6", "C6"} {
					got := statementCell(t, book, "2026-10", cell)
					if !decimal.RequireFromString(got).Equal(decimal.RequireFromString(want)) {
						t.Fatalf("mode=%q cell=%s amount=%s want=%s", mode, cell, got, want)
					}
				}
				book.Close()
			}
			var details []model.DeliveryDetail
			if err := db.Order("id").Find(&details).Error; err != nil {
				t.Fatal(err)
			}
			for i, detail := range details {
				if !detail.Amount.Equal(decimal.RequireFromString(test.amounts[i])) {
					t.Fatalf("export modified persisted amount: %s", detail.Amount)
				}
			}
		})
	}
}
