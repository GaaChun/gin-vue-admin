package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestDeliveryExcelTemplateIsDownloadableWorkbook(t *testing.T) {
	router := gin.New()
	router.GET("/template", DeliveryAPI{}.Template)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest("GET", "/template", nil))
	if recorder.Code != 200 || !strings.Contains(recorder.Header().Get("Content-Disposition"), "attachment;") || !strings.Contains(recorder.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("invalid download: status=%d headers=%v", recorder.Code, recorder.Header())
	}
	book, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, sheet := range []string{"送货单", "送货明细"} {
		rows, err := book.GetRows(sheet)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 || rows[0][0] != "单据标识*" {
			t.Fatalf("missing group key on %s: %v", sheet, rows)
		}
	}
}

func TestDeliveryExcelImportRejectsInvalidUploadsAsJSON(t *testing.T) {
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 4, Username: "导入用户"}})
		c.Next()
	})
	router.POST("/import", DeliveryAPI{}.ImportExcel)
	for _, filename := range []string{"", "delivery.csv", "delivery.xlsx"} {
		t.Run(filename, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			if filename != "" {
				part, err := writer.CreateFormFile("file", filename)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte("not an xlsx workbook")); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("POST", "/import", &body)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			var result struct {
				Code int    `json:"code"`
				Msg  string `json:"msg"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Code == 0 || result.Msg == "" {
				t.Fatalf("invalid upload accepted: %s", recorder.Body.String())
			}
			if recorder.Header().Get("Content-Disposition") != "" {
				t.Fatal("error returned as download")
			}
		})
	}
}

func TestSelectedDeliveryExportRejectsEmptySelectionAsJSON(t *testing.T) {
	router := gin.New()
	router.POST("/exportSelected", DeliveryAPI{}.ExportSelected)
	request := httptest.NewRequest("POST", "/exportSelected", strings.NewReader(`{"ids":[]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || result.Code == 0 || result.Msg == "" || recorder.Header().Get("Content-Disposition") != "" {
		t.Fatalf("invalid selection was not returned as JSON error: status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestSelectedDeliveryExportHTTPReturnsWorkbook(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&sqliteDeliveryNote{}, &model.Brand{}, &model.DeliveryDetail{}, &model.Material{}, &model.Unit{}); err != nil {
		t.Fatal(err)
	}
	brand := model.Brand{Code: "B1", Name: "客户", Mnemonic: "kh"}
	service.ApplyCreateAudit(&brand.BusinessModel, 4, time.Now())
	if err := db.Create(&brand).Error; err != nil {
		t.Fatal(err)
	}
	note := model.DeliveryNote{
		Number: "SK261025000001", BrandID: brand.ID, BrandCodeSnapshot: brand.Code, BrandNameSnapshot: brand.Name,
		Status: "draft", DeliveredAt: time.Now(), TotalAmount: decimal.Zero,
	}
	service.ApplyCreateAudit(&note.BusinessModel, 4, time.Now())
	if err := db.Create(&note).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/exportSelected", NewDeliveryAPI(service.NewDeliveryService(db)).ExportSelected)
	request := httptest.NewRequest("POST", "/exportSelected", strings.NewReader(`{"ids":[`+strconv.FormatUint(uint64(note.ID), 10)+`]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != 200 || !strings.Contains(recorder.Header().Get("Content-Type"), "spreadsheetml") || !strings.Contains(recorder.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("export response status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
	book, err := excelize.OpenReader(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if sheets := book.GetSheetList(); len(sheets) != 1 || sheets[0] != note.Number {
		t.Fatalf("HTTP export sheets = %#v", sheets)
	}
}
