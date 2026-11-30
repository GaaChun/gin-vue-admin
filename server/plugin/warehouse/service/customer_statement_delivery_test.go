package service

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestDeliveryStatementDoesNotRetainTemplateCalculationChain(t *testing.T) {
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, statementZone)
	data, err := buildDeliveryCustomerStatement("客户", from, from.AddDate(0, 2, 0), []ReconciliationLine{
		{NoteID: 1, DeliveredAt: from, Amount: decimal.NewFromInt(3)},
	})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range archive.File {
		if file.Name == "xl/calcChain.xml" {
			t.Fatal("export retains the template's calculation chain after removing its formula")
		}
		if file.Name == "xl/_rels/workbook.xml.rels" {
			reader, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			contents, err := io.ReadAll(reader)
			reader.Close()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(contents), "/calcChain") {
				t.Fatal("export retains a relationship to the removed calculation chain")
			}
		}
	}
}

func TestDeliveryStatementDateSerialAcrossExcelLeapYearBug(t *testing.T) {
	for _, test := range []struct {
		year  int
		month time.Month
		want  string
	}{
		{1900, time.January, "1"},
		{1900, time.March, "61"},
	} {
		from := time.Date(test.year, test.month, 1, 0, 0, 0, 0, statementZone)
		data, err := buildDeliveryCustomerStatement("客户", from, from.AddDate(0, 1, 0), []ReconciliationLine{
			{NoteID: 1, DeliveredAt: from, Amount: decimal.NewFromInt(1)},
		})
		if err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := book.GetCellValue(from.Format("2006-01"), "A3", excelize.Options{RawCellValue: true})
		book.Close()
		if err != nil || got != test.want {
			t.Fatalf("%v serial=%q, want %q: %v", from, got, test.want, err)
		}
	}
}

func TestDeliveryStatementSampleLayoutAndMonthlyGrouping(t *testing.T) {
	original, err := os.ReadFile("../../../../tmp_111.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, statementZone)
	makeLine := func(day int, id uint, amount string) ReconciliationLine {
		return ReconciliationLine{NoteID: id, DeliveredAt: from.AddDate(0, 0, day-1), Amount: decimal.RequireFromString(amount)}
	}
	lines := []ReconciliationLine{makeLine(1, 2, "2"), makeLine(1, 1, "1.2"), makeLine(1, 1, "0.3"), makeLine(2, 3, "0"), makeLine(2, 4, "5"), makeLine(2, 5, "7")}
	data, err := buildDeliveryCustomerStatement("客户", from, from.AddDate(0, 2, 0), lines)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if !reflect.DeepEqual(book.GetSheetList(), []string{"2024-01", "2024-02"}) {
		t.Fatalf("sheets=%v", book.GetSheetList())
	}
	for cell, want := range map[string]string{"A1": "客户", "A2": "日期", "B2": "送货单金额", "E2": "小计", "B3": "1.50", "C3": "2.00", "D3": "", "E3": "3.50", "B4": "0.00", "C4": "5.00", "D4": "7.00", "E4": "12.00", "A5": "合计", "E5": "15.50"} {
		if got := statementCell(t, book, "2024-01", cell); got != want {
			t.Errorf("%s=%q want %q", cell, got, want)
		}
	}
	for _, test := range []struct {
		sheet string
		want  []string
	}{
		{"2024-01", []string{"A1:E1", "B2:D2", "A5:D5"}},
		{"2024-02", []string{"A1:B1"}},
	} {
		merges, err := book.GetMergeCells(test.sheet)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(merges))
		for _, m := range merges {
			got = append(got, m.GetStartAxis()+":"+m.GetEndAxis())
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s merges=%v want %v", test.sheet, got, test.want)
		}
	}
	if got := statementCell(t, book, "2024-02", "B3"); got != "0.00" {
		t.Errorf("empty month total=%q", got)
	}
	date, err := book.GetCellValue("2024-01", "A3")
	if err != nil || date != "1月1日" {
		t.Errorf("sample date format=%q err=%v", date, err)
	}
	sample, err := excelize.OpenReader(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	defer sample.Close()
	for _, col := range []string{"A", "B", "C", "D", "E"} {
		got, gotErr := book.GetColWidth("2024-01", col)
		want, wantErr := sample.GetColWidth("Sheet1", col)
		if gotErr != nil || wantErr != nil || got != want {
			t.Errorf("column %s width=%v want %v", col, got, want)
		}
	}
	for _, row := range []int{1, 2} {
		got, _ := book.GetRowHeight("2024-01", row)
		want, _ := sample.GetRowHeight("Sheet1", row)
		if got != want {
			t.Errorf("row %d height=%v want %v", row, got, want)
		}
	}
	for _, pair := range [][2]string{{"A1", "A1"}, {"A2", "A2"}, {"A3", "A3"}, {"B3", "B3"}, {"E3", "E3"}, {"A4", "A9"}, {"B4", "B9"}, {"E4", "E9"}, {"A5", "A10"}, {"E5", "E10"}} {
		gotID, _ := book.GetCellStyle("2024-01", pair[0])
		wantID, _ := sample.GetCellStyle("Sheet1", pair[1])
		got, gotErr := book.GetStyle(gotID)
		want, wantErr := sample.GetStyle(wantID)
		if gotErr != nil || wantErr != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("style %s differs from sample %s", pair[0], pair[1])
		}
	}
}

func TestDeliveryStatementSingleNoteMerges(t *testing.T) {
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, statementZone)
	data, err := buildDeliveryCustomerStatement("客户", from, from.AddDate(0, 1, 0), []ReconciliationLine{
		{NoteID: 1, DeliveredAt: from, Amount: decimal.NewFromInt(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	merges, err := book.GetMergeCells("2024-01")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(merges))
	for _, merge := range merges {
		got = append(got, merge.GetStartAxis()+":"+merge.GetEndAxis())
	}
	if !reflect.DeepEqual(got, []string{"A1:C1", "A4:B4"}) {
		t.Fatalf("merges=%v", got)
	}
	if got := statementCell(t, book, "2024-01", "B2"); got != "送货单金额" {
		t.Fatalf("header=%q", got)
	}
}

func TestDeliveryStatementFiltersAndRoundsEachDetail(t *testing.T) {
	db, deliveries := persistedDeliveryFixture(t)
	ctx := context.Background()
	add := func(date, amount string, reviewed bool) *DeliveryDetail {
		t.Helper()
		note := createPersistedDelivery(t, deliveries, reviewed, "1", amount)
		day, err := time.Parse(time.RFC3339, date)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.DeliveryNote{}).Where("id = ?", note.Note.ID).Update("delivered_at", day.UTC()).Error; err != nil {
			t.Fatal(err)
		}
		return note
	}
	first := add("2024-01-01T00:00:00+08:00", "10.4", true)
	copyDetail := first.Details[0]
	copyDetail.BusinessModel = model.BusinessModel{}
	copyDetail.LineNo = 2
	copyDetail.Amount = decimal.RequireFromString("10.99")
	if err := db.Create(&copyDetail).Error; err != nil {
		t.Fatal(err)
	}
	add("2024-01-01T01:00:00+08:00", "2.8", true)
	zero := add("2024-01-02T00:00:00+08:00", "0", true)
	if _, err := deliveries.ReReview(ctx, 4, req.ReReviewDeliveryInput{VersionedID: req.VersionedID{ID: zero.Note.ID}}); err != nil {
		t.Fatal(err)
	}
	add("2023-12-31T23:59:59+08:00", "100", true)
	add("2024-02-01T00:00:00+08:00", "100", true)
	add("2024-01-01T00:00:00+08:00", "100", false)
	deleted := add("2024-01-01T00:00:00+08:00", "100", true)
	if err := db.Delete(&model.DeliveryNote{}, deleted.Note.ID).Error; err != nil {
		t.Fatal(err)
	}
	deletedDetail := add("2024-01-01T00:00:00+08:00", "100", true)
	if err := db.Delete(&model.DeliveryDetail{}, deletedDetail.Details[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	flagged := add("2024-01-01T00:00:00+08:00", "100", true)
	if err := db.Model(&model.DeliveryNote{}).Where("id = ?", flagged.Note.ID).Update("is_deleted", true).Error; err != nil {
		t.Fatal(err)
	}
	flaggedDetail := add("2024-01-01T00:00:00+08:00", "100", true)
	if err := db.Model(&model.DeliveryDetail{}).Where("id = ?", flaggedDetail.Details[0].ID).Update("is_deleted", true).Error; err != nil {
		t.Fatal(err)
	}
	other := add("2024-01-01T00:00:00+08:00", "100", true)
	if err := db.Model(&model.DeliveryNote{}).Where("id = ?", other.Note.ID).Update("brand_id", 999).Error; err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ mode, first, second, total string }{{"normal", "21.39", "2.80", "24.19"}, {"floorHalf", "20.50", "2.50", "23.00"}} {
		data, err := NewReconciliationService(db).CustomerStatement(ctx, req.CustomerStatementInput{BrandID: 1, MonthFrom: "2024-01", MonthTo: "2024-01", DailyTotalMode: "delivery", AmountMode: test.mode})
		if err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for cell, want := range map[string]string{"B3": test.first, "C3": test.second, "D3": test.total, "B4": "0.00", "C4": "", "D5": test.total} {
			if got := statementCell(t, book, "2024-01", cell); got != want {
				t.Errorf("mode=%s %s=%q want %q", test.mode, cell, got, want)
			}
		}
		book.Close()
	}
}
