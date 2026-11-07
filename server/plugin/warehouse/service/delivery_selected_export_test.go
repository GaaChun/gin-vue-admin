package service

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestSelectedDeliveryExportCreatesStyledSheetForEachSelectedNote(t *testing.T) {
	_, delivery := persistedDeliveryFixture(t)
	first := createPersistedDelivery(t, delivery, false, "2", "10")
	second := createPersistedDelivery(t, delivery, true, "3", "12.34")

	contents, err := delivery.ExportSelectedDeliveryExcel(context.Background(), []uint{second.Note.ID, first.Note.ID})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(contents))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if sheets := book.GetSheetList(); len(sheets) != 2 || sheets[0] != second.Note.Number || sheets[1] != first.Note.Number {
		t.Fatalf("selected sheet order = %#v", sheets)
	}
	for _, check := range []struct {
		sheet, title, quantity, total string
	}{
		{second.Note.Number, "送货单  " + second.Note.Number, "3.0000", "12.34"},
		{first.Note.Number, "送货单  " + first.Note.Number, "2.0000", "10.00"},
	} {
		if got, _ := book.GetCellValue(check.sheet, "A1"); got != check.title {
			t.Fatalf("%s title = %q", check.sheet, got)
		}
		if got, _ := book.GetCellValue(check.sheet, "E5", excelize.Options{RawCellValue: true}); got != check.quantity {
			t.Fatalf("%s detail quantity = %q", check.sheet, got)
		}
		if got, _ := book.GetCellValue(check.sheet, "G6", excelize.Options{RawCellValue: true}); got != check.total {
			t.Fatalf("%s detail total = %q", check.sheet, got)
		}
		if got, _ := book.GetCellValue(check.sheet, "G5", excelize.Options{RawCellValue: true}); got != check.total {
			t.Fatalf("%s detail amount = %q", check.sheet, got)
		}
		rows, err := book.GetRows(check.sheet)
		if err != nil || len(rows) != 6 {
			t.Fatalf("%s exported rows = %d, want 6 (err=%v)", check.sheet, len(rows), err)
		}
	}
}

func TestSelectedDeliveryExportRejectsInvalidSelection(t *testing.T) {
	_, delivery := persistedDeliveryFixture(t)
	for _, ids := range [][]uint{nil, {0}, {1, 1}, {999}} {
		if _, err := delivery.ExportSelectedDeliveryExcel(context.Background(), ids); err == nil {
			t.Fatalf("selection %v unexpectedly exported", ids)
		}
	}
}

func TestSelectedDeliveryExportUsesDynamicDetailRows(t *testing.T) {
	for _, count := range []int{0, 3, 40} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			note := model.DeliveryNote{Number: "TEST-DELIVERY"}
			details := make([]selectedDeliveryLine, count)
			for index := range details {
				details[index] = selectedDeliveryLine{
					DeliveryDetail: model.DeliveryDetail{
						Quantity:  decimal.NewFromInt(2),
						UnitPrice: decimal.NewFromInt(3),
						Amount:    decimal.NewFromInt(6),
					},
					MaterialName: fmt.Sprintf("物料%d", index+1),
				}
			}
			contents, err := deliverySelectedWorkbook([]model.DeliveryNote{note}, map[uint][]selectedDeliveryLine{note.ID: details}, nil)
			if err != nil {
				t.Fatal(err)
			}
			book, err := excelize.OpenReader(bytes.NewReader(contents))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			rows, err := book.GetRows(note.Number)
			if err != nil || len(rows) != count+5 {
				t.Fatalf("row count = %d, want %d (err=%v)", len(rows), count+5, err)
			}
			for index := range details {
				cell := fmt.Sprintf("B%d", index+5)
				if got, _ := book.GetCellValue(note.Number, cell); got != details[index].MaterialName {
					t.Fatalf("%s = %q, want %q", cell, got, details[index].MaterialName)
				}
			}
			cell := fmt.Sprintf("G%d", count+5)
			want := decimal.NewFromInt(int64(count * 6)).StringFixed(2)
			if got, _ := book.GetCellValue(note.Number, cell, excelize.Options{RawCellValue: true}); got != want {
				t.Fatalf("%s total = %q, want %q", cell, got, want)
			}
		})
	}
}
