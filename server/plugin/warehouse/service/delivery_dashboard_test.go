package service

import (
	"context"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
)

func TestDeliveryDashboardUsesShanghaiMonthAndActiveNotes(t *testing.T) {
	db, s := persistedDeliveryFixture(t)
	first := createPersistedDelivery(t, s, false, "1", "10")
	second := createPersistedDelivery(t, s, true, "1", "20")
	deleted := createPersistedDelivery(t, s, false, "1", "50")
	outside := createPersistedDelivery(t, s, false, "1", "30")
	loc := time.FixedZone("Asia/Shanghai", 8*60*60)
	update := func(id uint, created, delivered time.Time, actor uint) {
		t.Helper()
		if err := db.Model(&model.DeliveryNote{}).Where("id = ?", id).Updates(map[string]interface{}{"created_at": created, "delivered_at": delivered, "created_by": actor}).Error; err != nil {
			t.Fatal(err)
		}
	}
	update(first.Note.ID, time.Date(2026, 10, 1, 0, 0, 0, 0, loc), time.Date(2026, 10, 1, 0, 0, 0, 0, loc), 4)
	update(second.Note.ID, time.Date(2026, 10, 2, 12, 0, 0, 0, loc), time.Date(2026, 10, 2, 0, 0, 0, 0, loc), 8)
	update(deleted.Note.ID, time.Date(2026, 10, 2, 12, 0, 0, 0, loc), time.Date(2026, 10, 2, 0, 0, 0, 0, loc), 4)
	update(outside.Note.ID, time.Date(2026, 11, 1, 0, 0, 0, 0, loc), time.Date(2026, 11, 1, 0, 0, 0, 0, loc), 4)
	if err := db.Model(&model.DeliveryNote{}).Where("id = ?", deleted.Note.ID).Update("is_deleted", true).Error; err != nil {
		t.Fatal(err)
	}
	stats, err := s.Dashboard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.Month != "2026-10" || len(stats.DailyEntries) != 2 || stats.DailyEntries[0].Date != "2026-10-01" || stats.DailyEntries[0].UserID != 4 || stats.DailyEntries[0].UserName != "修改人" || stats.DailyEntries[1].Date != "2026-10-02" || stats.DailyEntries[1].UserID != 8 || stats.DailyEntries[1].Count != 1 {
		t.Fatalf("daily entries = %#v", stats)
	}
	if len(stats.CustomerAmounts) != 1 || stats.CustomerAmounts[0].CustomerID != 1 || stats.CustomerAmounts[0].Amount.StringFixed(2) != "30.00" {
		t.Fatalf("customer amounts = %#v", stats.CustomerAmounts)
	}
}
