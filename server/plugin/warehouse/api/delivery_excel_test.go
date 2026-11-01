package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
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
