package service

import (
	"sort"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
)

// CustomerStatementColumn describes an amount column, excluding dates and totals.
type CustomerStatementColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type statementMonth struct {
	month        time.Time
	columns      []CustomerStatementColumn
	amounts      map[int]map[string]decimal.Decimal
	days         []int
	dayTotals    map[int]decimal.Decimal
	columnTotals []decimal.Decimal
	total        decimal.Decimal
}

// Round each effective detail before grouping, exactly as the statement export
// historically did. Never round a daily, department or delivery-note subtotal.
func statementAmount(amount decimal.Decimal, mode string) decimal.Decimal {
	switch mode {
	case "floorHalf":
		two := decimal.NewFromInt(2)
		return amount.Mul(two).Floor().Div(two)
	case "xinhuiDengjiaosha", "xinhuiDengjiaoshaInclusive":
		whole := amount.Floor()
		fraction := amount.Sub(whole)
		if fraction.GreaterThan(decimal.New(8, -1)) || (mode == "xinhuiDengjiaoshaInclusive" && fraction.Equal(decimal.New(8, -1))) {
			return whole.Add(decimal.NewFromInt(1))
		}
		if fraction.GreaterThanOrEqual(decimal.New(5, -1)) {
			return whole.Add(decimal.New(5, -1))
		}
		return whole
	default:
		return amount
	}
}

// aggregateCustomerStatement calculates amounts and totals for both workbook layouts.
func aggregateCustomerStatement(from, until time.Time, lines []ReconciliationLine, amountMode, dailyMode string) []*statementMonth {
	months := make([]*statementMonth, 0)
	byMonth := make(map[string]*statementMonth)
	for month := from; month.Before(until); month = month.AddDate(0, 1, 0) {
		data := &statementMonth{month: month, columns: []CustomerStatementColumn{}, amounts: make(map[int]map[string]decimal.Decimal), dayTotals: make(map[int]decimal.Decimal)}
		months = append(months, data)
		byMonth[month.Format("2006-01")] = data
	}
	for _, line := range lines {
		date := line.DeliveredAt.In(statementZone)
		data := byMonth[date.Format("2006-01")]
		if data == nil {
			continue
		}
		key := line.Department
		if dailyMode == "delivery" {
			key = strconv.FormatUint(uint64(line.NoteID), 10)
		}
		day := date.Day()
		if data.amounts[day] == nil {
			data.amounts[day] = make(map[string]decimal.Decimal)
			data.days = append(data.days, day)
		}
		data.amounts[day][key] = data.amounts[day][key].Add(statementAmount(line.Amount, amountMode))
	}
	for _, data := range months {
		sort.Ints(data.days)
		departments := make(map[string]bool)
		maxNotes := 0
		for _, day := range data.days {
			amounts := data.amounts[day]
			if dailyMode == "delivery" {
				ids := make([]uint64, 0, len(amounts))
				for key := range amounts {
					id, _ := strconv.ParseUint(key, 10, 64)
					ids = append(ids, id)
				}
				sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
				positions := make(map[string]decimal.Decimal, len(ids))
				for i, id := range ids {
					positions[strconv.Itoa(i+1)] = amounts[strconv.FormatUint(id, 10)]
				}
				data.amounts[day] = positions
				if len(ids) > maxNotes {
					maxNotes = len(ids)
				}
			} else {
				for key := range amounts {
					departments[key] = true
				}
			}
		}
		if dailyMode == "delivery" {
			for i := 1; i <= maxNotes; i++ {
				key := strconv.Itoa(i)
				data.columns = append(data.columns, CustomerStatementColumn{Key: key, Label: "送货单" + key})
			}
		} else {
			keys := make([]string, 0, len(departments))
			for key := range departments {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				label := key
				if label == "" {
					label = "未分部门"
				}
				data.columns = append(data.columns, CustomerStatementColumn{Key: key, Label: label})
			}
		}
		data.columnTotals = make([]decimal.Decimal, len(data.columns))
		for _, day := range data.days {
			for i, column := range data.columns {
				amount := data.amounts[day][column.Key]
				data.columnTotals[i] = data.columnTotals[i].Add(amount)
				data.dayTotals[day] = data.dayTotals[day].Add(amount)
			}
			data.total = data.total.Add(data.dayTotals[day])
		}
	}
	return months
}
