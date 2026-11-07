package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	"github.com/shopspring/decimal"
)

type DashboardDailyEntry struct {
	Date     string `json:"date"`
	UserID   uint   `json:"userId"`
	UserName string `json:"userName"`
	Count    int64  `json:"count"`
}

type DashboardCustomerAmount struct {
	CustomerID   uint            `json:"customerId"`
	CustomerName string          `json:"customerName"`
	Amount       decimal.Decimal `json:"amount"`
}

type DeliveryDashboard struct {
	Month           string                    `json:"month"`
	DailyEntries    []DashboardDailyEntry     `json:"dailyEntries"`
	CustomerAmounts []DashboardCustomerAmount `json:"customerAmounts"`
}

// Dashboard aggregates active notes in the current Shanghai calendar month.
func (s *DeliveryService) Dashboard(ctx context.Context) (DeliveryDashboard, error) {
	today := businessDate(s.now())
	start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
	end := start.AddDate(0, 1, 0)
	result := DeliveryDashboard{Month: start.Format("2006-01"), DailyEntries: []DashboardDailyEntry{}, CustomerAmounts: []DashboardCustomerAmount{}}

	// Compare timestamps to Shanghai day boundaries instead of relying on the
	// database server's timezone or dialect-specific date conversion functions.
	var dayCase strings.Builder
	dayCase.WriteString("CASE")
	args := make([]interface{}, 0, 93)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		dayCase.WriteString(" WHEN wh_delivery_notes.created_at >= ? AND wh_delivery_notes.created_at < ? THEN ?")
		args = append(args, day, day.AddDate(0, 0, 1), day.Format("2006-01-02"))
	}
	dayCase.WriteString(" END")
	selection := fmt.Sprintf("%s AS date, created_by AS user_id, COALESCE(NULLIF((SELECT nick_name FROM sys_users WHERE sys_users.id = wh_delivery_notes.created_by), ''), MAX(created_by_name_snapshot)) AS user_name, COUNT(*) AS count", dayCase.String())
	err := s.db.WithContext(ctx).Model(&model.DeliveryNote{}).
		Select(selection, args...).Where("created_at >= ? AND created_at < ?", start, end).
		Group("created_by, date").Order("date, created_by").Scan(&result.DailyEntries).Error
	if err != nil {
		return result, err
	}
	err = s.db.WithContext(ctx).Model(&model.DeliveryNote{}).
		Select("brand_id AS customer_id, COALESCE(NULLIF((SELECT name FROM wh_brands WHERE wh_brands.id = wh_delivery_notes.brand_id AND wh_brands.deleted_at IS NULL AND wh_brands.is_deleted = FALSE), ''), MAX(brand_name_snapshot)) AS customer_name, SUM(total_amount) AS amount").
		Where("delivered_at >= ? AND delivered_at < ?", start, end).
		Group("brand_id").Order("amount DESC, brand_id").Scan(&result.CustomerAmounts).Error
	return result, err
}
