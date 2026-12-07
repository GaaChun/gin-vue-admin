package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/flipped-aurora/gin-vue-admin/server/resource/excel"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// The supplied customer statement workbook lives with shared Excel resources.
var customerStatementTemplate = excel.CustomerStatementTemplate

var statementZone = time.FixedZone("Asia/Shanghai", 8*3600)

func statementMonths(in req.CustomerStatementInput) (time.Time, time.Time, error) {
	from, fromErr := time.ParseInLocation("2006-01", in.MonthFrom, statementZone)
	to, toErr := time.ParseInLocation("2006-01", in.MonthTo, statementZone)
	if in.BrandID == 0 {
		return from, to, domainError(ValidationFailed, "请选择一位客户", "brandId")
	}
	if fromErr != nil || toErr != nil || from.Year() < 1900 || to.Year() > 9999 {
		return from, to, domainError(ValidationFailed, "月份格式必须为YYYY-MM，年份范围1900至9999", "monthFrom")
	}
	if to.Before(from) {
		return from, to, domainError(ValidationFailed, "结束月份不能早于开始月份", "monthTo")
	}
	return from, to.AddDate(0, 1, 0), nil
}

// CustomerStatement uses the report's effective-state snapshot and current-name
// resolution, independently of the page's optional filters, columns or pagination.
func (s *ReconciliationService) CustomerStatement(ctx context.Context, in req.CustomerStatementInput) ([]byte, error) {
	if in.AmountMode != "" && in.AmountMode != "normal" && in.AmountMode != "floorHalf" && in.AmountMode != "xinhuiDengjiaosha" && in.AmountMode != "xinhuiDengjiaoshaInclusive" {
		return nil, domainError(ValidationFailed, "金额模式必须为normal、floorHalf、xinhuiDengjiaosha或xinhuiDengjiaoshaInclusive", "amountMode")
	}
	if in.DailyTotalMode != "" && in.DailyTotalMode != "department" && in.DailyTotalMode != "delivery" {
		return nil, domainError(ValidationFailed, "单日合计模式必须为department或delivery", "dailyTotalMode")
	}
	from, until, err := statementMonths(in)
	if err != nil {
		return nil, err
	}
	var customer model.Brand
	err = s.db.WithContext(ctx).Where("id = ? AND is_deleted = ?", in.BrandID, false).First(&customer).Error
	name := customer.Name
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		// Missing/deleted masters fall back to the same historical name as reports.
		var note model.DeliveryNote
		if err := s.db.WithContext(ctx).Where("brand_id = ?", in.BrandID).Order("id DESC").First(&note).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, domainError(NotFound, "客户不存在且没有可用的送货记录", "brandId")
			}
			return nil, err
		}
		name = note.BrandNameSnapshot
	}
	statuses, _ := reconciliationStatuses(nil)
	var data []byte
	err = s.readSnapshot(ctx, statuses, func(lines []ReconciliationLine) error {
		matched := filterLines(lines, req.ReconciliationFilters{BrandID: &in.BrandID, DeliveredFrom: &from, DeliveredTo: &until, Statuses: statuses})
		if in.AmountMode == "floorHalf" || in.AmountMode == "xinhuiDengjiaosha" || in.AmountMode == "xinhuiDengjiaoshaInclusive" {
			// matched contains value copies, so export rounding cannot modify the snapshot.
			two := decimal.NewFromInt(2)
			for i := range matched {
				amount := matched[i].Amount
				if in.AmountMode == "floorHalf" {
					matched[i].Amount = amount.Mul(two).Floor().Div(two)
				} else {
					whole := amount.Floor()
					fraction := amount.Sub(whole)
					if fraction.GreaterThan(decimal.New(8, -1)) || (in.AmountMode == "xinhuiDengjiaoshaInclusive" && fraction.Equal(decimal.New(8, -1))) {
						whole = whole.Add(decimal.NewFromInt(1))
					} else if fraction.GreaterThanOrEqual(decimal.New(5, -1)) {
						whole = whole.Add(decimal.NewFromFloat(0.5))
					}
					matched[i].Amount = whole
				}
			}
		}
		var err error
		if in.DailyTotalMode == "delivery" {
			data, err = buildDeliveryCustomerStatement(name, from, until, matched)
		} else {
			data, err = buildCustomerStatement(name, from, until, matched)
		}
		return err
	})
	return data, err
}

type statementMonth struct {
	departments map[string]bool
	amounts     map[int]map[string]decimal.Decimal
}

func buildCustomerStatement(customer string, from, until time.Time, lines []ReconciliationLine) ([]byte, error) {
	months := map[string]*statementMonth{}
	for _, line := range lines {
		day := line.DeliveredAt.In(statementZone)
		key := day.Format("2006-01")
		month := months[key]
		if month == nil {
			month = &statementMonth{departments: map[string]bool{}, amounts: map[int]map[string]decimal.Decimal{}}
			months[key] = month
		}
		month.departments[line.Department] = true
		if month.amounts[day.Day()] == nil {
			month.amounts[day.Day()] = map[string]decimal.Decimal{}
		}
		month.amounts[day.Day()][line.Department] = month.amounts[day.Day()][line.Department].Add(line.Amount)
	}
	book, err := excelize.OpenReader(bytes.NewReader(customerStatementTemplate))
	if err != nil {
		return nil, err
	}
	defer book.Close()
	// Keep the supplied August sheet as the immutable style/layout source.
	source := book.GetSheetList()[0]
	for _, sheet := range book.GetSheetList()[1:] {
		if err := book.DeleteSheet(sheet); err != nil {
			return nil, err
		}
	}
	sourceIndex, err := book.GetSheetIndex(source)
	if err != nil {
		return nil, err
	}
	for month := from; month.Before(until); month = month.AddDate(0, 1, 0) {
		sheet := month.Format("2006-01")
		index, err := book.NewSheet(sheet)
		if err != nil {
			return nil, err
		}
		if err := book.CopySheet(sourceIndex, index); err != nil {
			return nil, err
		}
		if err := fillStatementMonth(book, sheet, customer, month, months[sheet]); err != nil {
			return nil, err
		}
	}
	if err := book.DeleteSheet(source); err != nil {
		return nil, err
	}
	book.SetActiveSheet(0)
	return workbookBytes(book)
}

// Preserve the supplied template's visual roles while normalizing alignment
// and the date display format for customer statements.
func fillStatementMonth(book *excelize.File, sheet, customer string, month time.Time, data *statementMonth) error {
	styles := map[string]int{}
	for _, cell := range []string{"A1", "B1", "A2", "A3", "B3", "G3", "A4", "B4", "G4", "A34", "B34", "G34", "A35", "B35", "G35", "A36", "B36"} {
		style, err := book.GetCellStyle(sheet, cell)
		if err != nil {
			return err
		}
		definition, err := book.GetStyle(style)
		if err != nil {
			return err
		}
		definition.Alignment = &excelize.Alignment{Horizontal: "center", Vertical: "center"}
		if cell == "A3" || cell == "A4" {
			format := `yyyy"年"m"月"d"日"`
			definition.CustomNumFmt = &format
			definition.NumFmt = 0
		}
		styles[cell], err = book.NewStyle(definition)
		if err != nil {
			return err
		}
	}
	widths := map[string]float64{}
	for _, col := range []string{"B", "C", "D", "E", "F", "G"} {
		width, err := book.GetColWidth(sheet, col)
		if err != nil {
			return err
		}
		widths[col] = width
	}
	heights := map[int]float64{}
	for _, row := range []int{3, 4, 34, 35, 36} {
		height, err := book.GetRowHeight(sheet, row)
		if err != nil {
			return err
		}
		heights[row] = height
	}
	departments := []string{}
	if data != nil {
		for department := range data.departments {
			departments = append(departments, department)
		}
	}
	sort.Strings(departments)
	if len(departments) > 16382 {
		return domainError(ValidationFailed, "部门数量超出Excel列数限制", "department")
	}
	lastCol := len(departments) + 2
	lastName, err := excelize.ColumnNumberToName(lastCol)
	if err != nil {
		return err
	}
	if err := book.UnmergeCell(sheet, "A1", "G1"); err != nil {
		return err
	}
	// Remove template-only sample values, styles and the unrelated M:R sample area.
	for col := 18; col > lastCol; col-- {
		name, _ := excelize.ColumnNumberToName(col)
		if err := book.RemoveCol(sheet, name); err != nil {
			return err
		}
	}
	for row := 1; row <= 38; row++ {
		for col := 1; col <= lastCol; col++ {
			cell, _ := excelize.CoordinatesToCellName(col, row)
			if err := book.SetCellDefault(sheet, cell, ""); err != nil {
				return err
			}
		}
	}
	centerStyle, err := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}})
	if err != nil {
		return err
	}
	if err := book.SetCellStyle(sheet, "A1", lastName+"38", centerStyle); err != nil {
		// Even blank spacer cells use centered alignment.
		return err
	}
	// Retain the source widths for the date, department and total column roles.
	for col := 2; col <= lastCol; col++ {
		name, _ := excelize.ColumnNumberToName(col)
		role := name
		if col > 6 {
			role = "B"
		}
		if col == lastCol {
			role = "G"
		}
		if err := book.SetColWidth(sheet, name, name, widths[role]); err != nil {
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
			if number, ok := value.(decimal.Decimal); ok {
				err = book.SetCellDefault(sheet, cell, number.StringFixed(2))
			} else {
				err = book.SetCellValue(sheet, cell, value)
			}
		}
		writeErr = err
	}
	for col := 1; col <= lastCol; col++ {
		put(col, 1, "", styles["B1"])
		label := "日期"
		if col == lastCol {
			label = "合计"
		} else if col > 1 {
			label = departments[col-2]
			if label == "" {
				label = "未填写部门"
			}
		}
		put(col, 2, label, styles["A2"])
	}
	put(1, 1, customer, styles["A1"])
	if err := book.MergeCell(sheet, "A1", lastName+"1"); err != nil {
		return err
	}
	days := month.AddDate(0, 1, -1).Day()
	totals := make([]decimal.Decimal, len(departments))
	grand := decimal.Zero
	displayedDays := 0
	for day := 1; day <= days; day++ {
		if data == nil || len(data.amounts[day]) == 0 {
			continue
		}
		displayedDays++
		row := displayedDays + 2
		dateStyle, amountStyle, totalStyle := styles["A4"], styles["B4"], styles["G4"]
		height := heights[4]
		if displayedDays == 1 {
			dateStyle, amountStyle, totalStyle = styles["A3"], styles["B3"], styles["G3"]
			height = heights[3]
		}
		if err := book.SetRowHeight(sheet, row, height); err != nil {
			return err
		}
		put(1, row, time.Date(month.Year(), month.Month(), day, 0, 0, 0, 0, time.UTC), dateStyle)
		sum := decimal.Zero
		for i, department := range departments {
			amount, exists := decimal.Zero, false
			if data != nil {
				amount, exists = data.amounts[day][department]
			}
			if exists {
				put(i+2, row, amount, amountStyle)
			} else {
				put(i+2, row, "", amountStyle)
			}
			totals[i] = totals[i].Add(amount)
			sum = sum.Add(amount)
		}
		put(lastCol, row, sum, totalStyle)
		grand = grand.Add(sum)
	}
	for offset, sourceRow := range []int{34, 35} {
		row := displayedDays + 3 + offset
		if err := book.SetRowHeight(sheet, row, heights[sourceRow]); err != nil {
			return err
		}
		for col := 1; col <= lastCol; col++ {
			role := "B"
			if col == 1 {
				role = "A"
			} else if col == lastCol {
				role = "G"
			}
			put(col, row, "", styles[fmt.Sprintf("%s%d", role, sourceRow)])
		}
	}
	totalRow := displayedDays + 5
	if err := book.SetRowHeight(sheet, totalRow, heights[36]); err != nil {
		return err
	}
	put(1, totalRow, "合计", styles["A36"])
	for i, total := range totals {
		put(i+2, totalRow, total, styles["B36"])
	}
	put(lastCol, totalRow, grand, styles["B36"])
	for row := 38; row > totalRow; row-- {
		if err := book.RemoveRow(sheet, row); err != nil {
			return err
		}
	}
	return writeErr
}
