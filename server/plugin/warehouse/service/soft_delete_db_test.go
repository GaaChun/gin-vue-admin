package service

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func softDeleteMasterFixture(t *testing.T) (*gorm.DB, *MasterService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = connection.Close() })
	if err := db.AutoMigrate(&model.Unit{}, &model.Brand{}, &model.Category{}, &model.Material{}, &model.MaterialUnit{}, &model.Department{}, &model.DeliveryDetail{}); err != nil {
		t.Fatal(err)
	}
	for index := uint(1); index <= 4; index++ {
		audit := model.BusinessModel{GVA_MODEL: global.GVA_MODEL{ID: index}}
		if index == 2 || index == 4 {
			audit.IsDeleted = true
		}
		if index == 3 || index == 4 {
			audit.DeletedAt = gorm.DeletedAt{Time: time.Now(), Valid: true}
		}
		code := fmt.Sprintf("needle-%d", index)
		for _, record := range []interface{}{
			&model.Unit{BusinessModel: audit, Name: code},
			&model.Brand{BusinessModel: audit, Name: code, Code: code, Mnemonic: code},
			&model.Category{BusinessModel: audit, Name: code, Code: code, Mnemonic: code},
			&model.Material{BusinessModel: audit, Name: code, Code: code, Mnemonic: code, BrandID: 1, CategoryID: 1},
			&model.MaterialUnit{BusinessModel: audit, MaterialID: 1, UnitID: index, IsBase: index == 1, Enabled: true},
			&model.Department{BusinessModel: audit, Name: code, Mnemonic: code},
		} {
			if err := db.Create(record).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	return db, NewMasterService(db)
}

func TestMasterQueriesExcludeEitherDeletionMarker(t *testing.T) {
	db, service := softDeleteMasterFixture(t)
	ctx := context.Background()
	units, err := service.ListUnits(ctx, req.UnitListQuery{Name: "needle"})
	if err != nil || units.Total != 1 || len(units.List) != 1 || units.List[0].ID != 1 {
		t.Fatalf("units=%#v err=%v", units, err)
	}
	brands, err := service.ListBrands(ctx, req.BrandListQuery{Keyword: "needle"})
	if err != nil || brands.Total != 1 || len(brands.List) != 1 || brands.List[0].ID != 1 {
		t.Fatalf("brands=%#v err=%v", brands, err)
	}
	categories, err := service.ListCategories(ctx, req.CategoryListQuery{Keyword: "needle"})
	if err != nil || categories.Total != 1 || len(categories.List) != 1 || categories.List[0].ID != 1 {
		t.Fatalf("categories=%#v err=%v", categories, err)
	}
	materials, err := service.ListMaterials(ctx, req.MaterialListQuery{Keyword: "needle"})
	if err != nil || materials.Total != 1 || len(materials.List) != 1 || materials.List[0].ID != 1 {
		t.Fatalf("materials=%#v err=%v", materials, err)
	}
	departments, err := NewDepartmentService(db).List(ctx, req.DepartmentListQuery{Keyword: "needle"})
	if err != nil || departments.Total != 1 || len(departments.List) != 1 || departments.List[0].ID != 1 {
		t.Fatalf("departments=%#v err=%v", departments, err)
	}
	tree, err := service.CategoryTree(ctx)
	if err != nil || len(tree) != 1 || tree[0].ID != 1 {
		t.Fatalf("tree=%#v err=%v", tree, err)
	}
	descendants, err := service.CategoryDescendants(ctx, 2)
	if err != nil || len(descendants) != 0 {
		t.Fatalf("deleted category returned descendant candidates: %#v err=%v", descendants, err)
	}
	detail, err := service.MaterialDetail(ctx, 1)
	if err != nil || len(detail.Units) != 1 || detail.Units[0].ID != 1 {
		t.Fatalf("binding candidates=%#v err=%v", detail, err)
	}

	for _, id := range []uint{2, 3, 4} {
		for kind, detail := range map[string]func(uint) error{
			"unit":       func(id uint) error { _, err := service.UnitDetail(ctx, id); return err },
			"brand":      func(id uint) error { _, err := service.BrandDetail(ctx, id); return err },
			"category":   func(id uint) error { _, err := service.CategoryDetail(ctx, id); return err },
			"material":   func(id uint) error { _, err := service.MaterialDetail(ctx, id); return err },
			"department": func(id uint) error { _, err := NewDepartmentService(db).Detail(ctx, id); return err },
		} {
			if domain, ok := AsDomainError(detail(id)); !ok || domain.Code != NotFound {
				t.Fatalf("%s deleted id=%d remains readable: %#v", kind, id, domain)
			}
		}
	}
	var all []model.Material
	if err := db.Unscoped().Find(&all).Error; err != nil || len(all) != 4 {
		t.Fatalf("audit read lost history: %#v err=%v", all, err)
	}
	for _, id := range []uint{2, 3, 4} {
		var matches []model.Material
		if err := db.Where("id = ?", id).Or("id = ?", 1).Find(&matches).Error; err != nil || len(matches) != 1 || matches[0].ID != 1 {
			t.Fatalf("OR bypassed deletion id=%d matches=%#v err=%v", id, matches, err)
		}
	}
}

func TestMasterFlagOnlyDeletesCannotBeUpdatedOrReusedAsReferences(t *testing.T) {
	_, service := softDeleteMasterFixture(t)
	ctx := context.Background()
	if _, err := service.UpdateUnit(ctx, 9, req.UpdateUnitInput{VersionedID: req.VersionedID{ID: 2}, MasterInput: req.MasterInput{Name: "renamed"}}); err == nil {
		t.Fatal("flag-deleted unit was updated")
	}
	if _, err := service.CreateUnit(ctx, 9, req.CreateUnitInput{MasterInput: req.MasterInput{Name: "needle-2"}}); err != nil {
		t.Fatalf("deleted name was not reusable: %v", err)
	}
	if _, err := service.CreateMaterial(ctx, 9, req.CreateMaterialInput{MaterialInput: req.MaterialInput{Name: "new", Code: "new", Mnemonic: "new", BrandID: 2, Units: []req.MaterialUnitInput{{UnitID: 1, Factor: "1", IsBase: true, Enabled: true}}}}); err == nil {
		t.Fatal("flag-deleted brand accepted as new material reference")
	}
}

func TestDeletedMasterDataDoesNotRemoveDeliverySnapshots(t *testing.T) {
	db, delivery := persistedDeliveryFixture(t)
	created := createPersistedDelivery(t, delivery, true, "2", "6")
	before, err := delivery.Detail(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []interface{}{&model.Brand{}, &model.Material{}, &model.Unit{}, &model.MaterialUnit{}, &model.Category{}} {
		if err := db.Unscoped().Model(record).Where("id = ?", 1).Update("is_deleted", true).Error; err != nil {
			t.Fatal(err)
		}
	}
	after, err := delivery.Detail(context.Background(), before.Note.ID)
	if err != nil || !reflect.DeepEqual(before.Details, after.Details) {
		t.Fatalf("history snapshots changed: before=%#v after=%#v err=%v", before.Details, after, err)
	}
	listed, err := delivery.List(context.Background(), req.DeliveryListQuery{})
	if err != nil || len(listed.List) != 1 || listed.List[0].BrandName != before.Note.BrandNameSnapshot {
		t.Fatalf("deleted current name did not fall back to snapshot: %#v err=%v", listed, err)
	}
	err = NewReconciliationService(db).readSnapshot(context.Background(), []string{string(DeliveryReviewed)}, func(lines []ReconciliationLine) error {
		if len(lines) != 1 || lines[0].BrandName != before.Note.BrandNameSnapshot || lines[0].MaterialName != before.Details[0].MaterialNameSnapshot || !lines[0].Amount.Equal(before.Details[0].Amount) {
			t.Fatalf("report lost deleted-master history: %#v", lines)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	workbook, err := delivery.ExportDeliveryExcel(context.Background(), req.DeliveryListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(bytes.NewReader(workbook))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for _, cell := range []struct{ sheet, address, want string }{
		{deliverySheetName, "C2", before.Note.BrandCodeSnapshot},
		{deliveryDetailSheetName, "B2", before.Details[0].MaterialCodeSnapshot},
		{deliveryDetailSheetName, "C2", before.Details[0].UnitNameSnapshot},
	} {
		got, err := book.GetCellValue(cell.sheet, cell.address)
		if err != nil || got != cell.want {
			t.Fatalf("export snapshot %s/%s=%q want=%q err=%v", cell.sheet, cell.address, got, cell.want, err)
		}
	}
	// Raw report joins must also reject flag-only deleted documents/details.
	if err := db.Unscoped().Model(&model.DeliveryDetail{}).Where("id = ?", before.Details[0].ID).Update("is_deleted", true).Error; err != nil {
		t.Fatal(err)
	}
	err = NewReconciliationService(db).readSnapshot(context.Background(), []string{string(DeliveryReviewed)}, func(lines []ReconciliationLine) error {
		if len(lines) != 0 {
			t.Fatalf("deleted report detail survived: %#v", lines)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
