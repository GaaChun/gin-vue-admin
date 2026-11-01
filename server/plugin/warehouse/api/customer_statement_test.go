package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCustomerStatementHTTPReturnsTemplateXLSXOrJSONError(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	if err := db.AutoMigrate(&model.Brand{}, &model.DeliveryNote{}, &model.DeliveryDetail{}); err != nil {
		t.Fatal(err)
	}
	customer := model.Brand{Name: "接口客户", Code: "API", Mnemonic: "jk"}
	if err := db.Create(&customer).Error; err != nil {
		t.Fatal(err)
	}
	handler := NewReconciliationAPI(service.NewReconciliationService(db), nil)
	router := gin.New()
	router.POST("/warehouse/reconciliation/customerStatement", handler.CustomerStatement)
	for _, body := range []string{
		`{"brandId":1,"monthFrom":"2024-02","monthTo":"2024-02"}`,
		`{"brandId":1,"monthFrom":"2024-02","monthTo":"2024-01"}`,
		`{"brandId":0,"monthFrom":"2024-02","monthTo":"2024-02"}`,
		`{"brandId":1,"monthFrom":"2024-02"}`,
	} {
		request := httptest.NewRequest("POST", "/warehouse/reconciliation/customerStatement", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if body == `{"brandId":1,"monthFrom":"2024-02","monthTo":"2024-02"}` {
			if recorder.Code != 200 || !strings.Contains(recorder.Header().Get("Content-Type"), "spreadsheetml") || !strings.Contains(recorder.Header().Get("Content-Disposition"), "attachment;") {
				t.Fatalf("invalid download: %d %v", recorder.Code, recorder.Header())
			}
			book, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			name, err := book.GetCellValue("2024-02", "A1")
			book.Close()
			if err != nil || name != "接口客户" {
				t.Fatalf("customer=%s err=%v", name, err)
			}
			continue
		}
		var result struct{ Code int }
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || result.Code == 0 || recorder.Header().Get("Content-Disposition") != "" {
			t.Fatalf("invalid input must return JSON error: %s err=%v", recorder.Body.String(), err)
		}
	}
}
