package service

import (
	"bytes"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/resource/excel"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// buildDeliveryCustomerStatement groups detail amounts by delivery identity, not
// department or position; note IDs also provide a stable order within each day.
func buildDeliveryCustomerStatement(customer string, from, until time.Time, lines []ReconciliationLine) ([]byte, error) {
	return buildDeliveryStatementWorkbook(customer, aggregateCustomerStatement(from, until, lines, "", "delivery"))
}

func buildDeliveryStatementWorkbook(customer string, months []*statementMonth) ([]byte, error) {
	book, err := excelize.OpenReader(bytes.NewReader(excel.CustomerStatementDeliveryTemplate))
	if err != nil {
		return nil, err
	}
	defer book.Close()
	source := book.GetSheetList()[0]
	// The sample's E10 formula is replaced by computed totals in every sheet.
	// Remove it before copying so its calculation-chain entry is removed too.
	if err := book.SetCellFormula(source, "E10", ""); err != nil {
		return nil, err
	}
	styles := make(map[string]int)
	for _, cell := range []string{"A1", "A2", "A3", "B3", "E3", "A4", "B4", "E4", "A9", "B9", "E9", "A10", "E10"} {
		styles[cell], err = book.GetCellStyle(source, cell)
		if err != nil {
			return nil, err
		}
	}
	width, err := book.GetColWidth(source, "B")
	if err != nil {
		return nil, err
	}
	sourceIndex, err := book.GetSheetIndex(source)
	if err != nil {
		return nil, err
	}
	for _, data := range months {
		month := data.month
		sheet := month.Format("2006-01")
		index, err := book.NewSheet(sheet)
		if err != nil {
			return nil, err
		}
		if err = book.CopySheet(sourceIndex, index); err != nil {
			return nil, err
		}
		if err = fillDeliveryStatementMonth(book, sheet, customer, month, data, styles, width); err != nil {
			return nil, err
		}
	}
	if err := book.DeleteSheet(source); err != nil {
		return nil, err
	}
	book.SetActiveSheet(0)
	return workbookBytes(book)
}

func fillDeliveryStatementMonth(book *excelize.File, sheet, customer string, month time.Time, data *statementMonth, styles map[string]int, width float64) error {
	maxNotes := len(data.columns)
	if maxNotes > 16382 {
		return domainError(ValidationFailed, "送货单数量超出Excel列数限制", "dailyTotalMode")
	}
	lastCol := maxNotes + 2
	lastName, err := excelize.ColumnNumberToName(lastCol)
	if err != nil {
		return err
	}
	for _, merge := range [][2]string{{"A1", "E1"}, {"B2", "D2"}, {"A10", "D10"}} {
		if err := book.UnmergeCell(sheet, merge[0], merge[1]); err != nil {
			return err
		}
	}
	// Remove all sample rows, including its cached total formula and blank styles.
	for row := 24; row >= 1; row-- {
		if err := book.RemoveRow(sheet, row); err != nil {
			return err
		}
	}
	for col := 2; col <= lastCol; col++ {
		name, _ := excelize.ColumnNumberToName(col)
		if err := book.SetColWidth(sheet, name, name, width); err != nil {
			return err
		}
	}
	var writeErr error
	put := func(col, row int, value any, style int) {
		if writeErr != nil {
			return
		}
		cell, err := excelize.CoordinatesToCellName(col, row)
		if err == nil {
			err = book.SetCellStyle(sheet, cell, cell, style)
		}
		if err == nil {
			if amount, ok := value.(decimal.Decimal); ok {
				err = book.SetCellDefault(sheet, cell, amount.StringFixed(2))
			} else {
				err = book.SetCellValue(sheet, cell, value)
			}
		}
		writeErr = err
	}
	for col := 1; col <= lastCol; col++ {
		put(col, 1, "", styles["A1"])
		put(col, 2, "", styles["A2"])
	}
	put(1, 1, customer, styles["A1"])
	put(1, 2, "日期", styles["A2"])
	if maxNotes > 0 {
		put(2, 2, "送货单金额", styles["A2"])
	}
	put(lastCol, 2, "小计", styles["A2"])
	if err := book.MergeCell(sheet, "A1", lastName+"1"); err != nil {
		return err
	}
	if maxNotes > 1 {
		end, _ := excelize.CoordinatesToCellName(lastCol-1, 2)
		if err := book.MergeCell(sheet, "B2", end); err != nil {
			return err
		}
	}
	if err := book.SetRowHeight(sheet, 1, 15.75); err != nil {
		return err
	}
	if err := book.SetRowHeight(sheet, 2, 15.75); err != nil {
		return err
	}
	dayNumbers := data.days
	for index, day := range dayNumbers {
		row := index + 3
		dateStyle, amountStyle, subtotalStyle := styles["A4"], styles["B4"], styles["E4"]
		if index == 0 {
			dateStyle, amountStyle, subtotalStyle = styles["A3"], styles["B3"], styles["E3"]
		} else if index == len(dayNumbers)-1 {
			dateStyle, amountStyle, subtotalStyle = styles["A9"], styles["B9"], styles["E9"]
		}
		date := time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.UTC)
		serial := (date.Unix() - time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Unix()) / 86400
		if date.Before(time.Date(1900, 3, 1, 0, 0, 0, 0, time.UTC)) {
			serial-- // Excel reserves serial 60 for its fictitious 1900-02-29.
		}
		put(1, row, serial, dateStyle)
		for i, column := range data.columns {
			if amount, exists := data.amounts[day][column.Key]; exists {
				put(i+2, row, amount, amountStyle)
			} else {
				put(i+2, row, "", amountStyle)
			}
		}
		put(lastCol, row, data.dayTotals[day], subtotalStyle)
	}
	totalRow := len(dayNumbers) + 3
	if err := book.SetRowHeight(sheet, totalRow, 15.75); err != nil {
		return err
	}
	for col := 1; col < lastCol; col++ {
		put(col, totalRow, "", styles["A10"])
	}
	put(1, totalRow, "合计", styles["A10"])
	put(lastCol, totalRow, data.total, styles["E10"])
	if lastCol > 2 {
		end, _ := excelize.CoordinatesToCellName(lastCol-1, totalRow)
		start, _ := excelize.CoordinatesToCellName(1, totalRow)
		if err := book.MergeCell(sheet, start, end); err != nil {
			return err
		}
	}
	return writeErr
}
