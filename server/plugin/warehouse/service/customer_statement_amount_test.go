package service

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestStatementAmountRoundingBoundaries(t *testing.T) {
	for _, test := range []struct {
		amount, normal, half, exclusive, inclusive string
	}{
		{"1.49", "1.49", "1.00", "1.00", "1.00"},
		{"1.50", "1.50", "1.50", "1.50", "1.50"},
		{"1.79", "1.79", "1.50", "1.50", "1.50"},
		{"1.80", "1.80", "1.50", "1.50", "2.00"},
		{"1.81", "1.81", "1.50", "2.00", "2.00"},
		{"1.99", "1.99", "1.50", "2.00", "2.00"},
		{"-0.20", "-0.20", "-0.50", "-0.50", "0.00"},
		{"-0.19", "-0.19", "-0.50", "0.00", "0.00"},
		{"0", "0.00", "0.00", "0.00", "0.00"},
	} {
		for mode, want := range map[string]string{"": test.normal, "normal": test.normal, "floorHalf": test.half, "xinhuiDengjiaosha": test.exclusive, "xinhuiDengjiaoshaInclusive": test.inclusive} {
			if got := statementAmount(decimal.RequireFromString(test.amount), mode).StringFixed(2); got != want {
				t.Fatalf("amount=%s mode=%s got=%s want=%s", test.amount, mode, got, want)
			}
		}
	}
}

func TestStatementAggregationRoundsDetailsBeforeGroupingAndOrdersNoteIDsNumerically(t *testing.T) {
	from := time.Date(2024, 1, 1, 0, 0, 0, 0, statementZone)
	lines := []ReconciliationLine{
		{NoteID: 10, DeliveredAt: from, Department: "乙", Amount: decimal.RequireFromString("0.8")},
		{NoteID: 2, DeliveredAt: from, Department: "", Amount: decimal.RequireFromString("0.49")},
		{NoteID: 2, DeliveredAt: from, Department: "", Amount: decimal.RequireFromString("0.49")},
		{NoteID: 3, DeliveredAt: from.AddDate(0, 0, 1), Department: "乙", Amount: decimal.Zero},
	}
	original := append([]ReconciliationLine(nil), lines...)
	for _, mode := range []string{"department", "delivery"} {
		months := aggregateCustomerStatement(from, from.AddDate(0, 2, 0), lines, "floorHalf", mode)
		if len(months) != 2 || len(months[1].columns) != 0 || len(months[1].days) != 0 || !months[1].total.IsZero() {
			t.Fatalf("missing empty month: %+v", months)
		}
		if got := months[0].total.StringFixed(2); got != "0.50" {
			t.Fatalf("rounded aggregate instead of details: %s", got)
		}
		if mode == "delivery" {
			if !reflect.DeepEqual(months[0].columns, []CustomerStatementColumn{{Key: "1", Label: "送货单1"}, {Key: "2", Label: "送货单2"}}) || !months[0].amounts[1]["1"].IsZero() || months[0].amounts[1]["2"].StringFixed(2) != "0.50" {
				t.Fatalf("delivery order/identity: %+v", months[0])
			}
			if _, exists := months[0].amounts[2]["2"]; exists {
				t.Fatal("absent note must remain blank, not zero")
			}
		} else if !reflect.DeepEqual(months[0].columns, []CustomerStatementColumn{{Key: "", Label: "未分部门"}, {Key: "乙", Label: "乙"}}) {
			t.Fatalf("department columns: %+v", months[0].columns)
		}
	}
	if !reflect.DeepEqual(lines, original) {
		t.Fatal("aggregation modified snapshot lines")
	}
}

func TestReconciliationAmountMetricsExportAndPrint(t *testing.T) {
	db, deliveries := persistedDeliveryFixture(t)
	createPersistedDelivery(t, deliveries, true, "1", "0.80")
	createPersistedDelivery(t, deliveries, true, "1", "0.81")
	report := NewReconciliationService(db)
	query := req.ReconciliationQuery{Columns: []string{"amount", "amountFloorHalf", "amountXinhuiDengjiaosha", "amountXinhuiDengjiaoshaInclusive"}}
	projection, err := report.Query(context.Background(), query, false)
	if err != nil || len(projection.List) != 1 {
		t.Fatalf("print projection=%+v err=%v", projection, err)
	}
	want := []string{"1.61", "1.00", "1.50", "2.00"}
	for i, id := range query.Columns {
		if got := value(projection.List[0], id); got != want[i] {
			t.Fatalf("print %s=%s want=%s", id, got, want[i])
		}
	}
	data, err := report.Export(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	labels := []string{"金额", "金额（向下取整至半元）", "金额（超.8进1）", "金额（满.8进1）"}
	for i := range query.Columns {
		for row, expected := range map[int]string{4: labels[i], 5: want[i]} {
			cell, _ := excelize.CoordinatesToCellName(i+1, row)
			got, err := book.GetCellValue("对账表", cell)
			if err != nil || got != expected {
				t.Fatalf("%s=%s want=%s err=%v", cell, got, expected, err)
			}
		}
	}
	for i, expected := range ReportSummaryLines(projection.Summary) {
		cell, _ := excelize.CoordinatesToCellName(1, 8+i)
		got, err := book.GetCellValue("对账表", cell)
		if err != nil || got != expected {
			t.Fatalf("%s=%s want=%s err=%v", cell, got, expected, err)
		}
	}
}
