package service

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

type memoryStore map[string][]byte

func (s memoryStore) put(_ context.Context, b []byte, ext string) (string, error) {
	k := uuid.NewString() + ext
	s[k] = b
	return k, nil
}
func (s memoryStore) read(_ context.Context, k string) ([]byte, error) { return s[k], nil }
func (s memoryStore) remove(k string)                                  { delete(s, k) }

func testOCR(t *testing.T, store photoStore) *OCRService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/ocr.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.OCRPhoto{}); err != nil {
		t.Fatal(err)
	}
	return &OCRService{db, store}
}
func sample(t *testing.T, s *OCRService) model.OCRPhoto {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, err := s.Upload(ctx, 1, "同名.jpg", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.store.remove(p.ImageKey) })
	input := req.OCRSave{ID: p.ID, Version: 1, Boxes: []model.OCRBox{{Field: "custom", Text: "青椒", Width: 20, Height: 20}}}
	saved, err := s.Save(ctx, 2, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.store.remove(saved.PreviewKey); s.store.remove(saved.LabelsKey) })
	if _, err = s.Save(ctx, 2, 0, input); err == nil {
		t.Fatal("accepted stale version")
	}
	p, err = s.Detail(ctx, p.ID)
	if err != nil || p.Version != 2 || p.Count != 1 || len(p.Boxes) != 1 || p.Boxes[0].Text != "青椒" {
		t.Fatalf("roundtrip: %+v %v", p, err)
	}
	for _, k := range []string{p.ImageKey, p.PreviewKey, p.LabelsKey} {
		if b, err := s.store.read(ctx, k); err != nil || len(b) == 0 {
			t.Fatal(k, err)
		}
	}
	return p
}
func TestOCRDataset(t *testing.T) {
	s := testOCR(t, memoryStore{})
	ctx := context.Background()
	for i := 0; i < 23; i++ {
		sample(t, s)
	}
	for _, ids := range [][]uint{nil, {2, 5}} {
		var b bytes.Buffer
		if err := s.Export(ctx, &b, ids); err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if err != nil {
			t.Fatal(err)
		}
		n := 23
		if ids != nil {
			n = len(ids)
		}
		if len(z.File) != n*4+1 {
			t.Fatal(len(z.File))
		}
		f, err := z.Open("rec_gt.txt")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(f)
		f.Close()
		if err != nil || strings.Count(string(raw), "\t青椒\n") != n {
			t.Fatal(string(raw), err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			f, err := z.Open(strings.Split(line, "\t")[0])
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
func TestOCRBounds(t *testing.T) {
	for _, box := range []model.OCRBox{
		{Field: "name", Text: "x", X: 31, Width: 3, Height: 1},
		{Field: "custom", Text: "a\nb", Width: 3, Height: 1},
		{Field: "quantity", Text: "3", Width: 1, Height: 1, NoteID: 1},
	} {
		if validateBoxes([]model.OCRBox{box}, 32, 32) == nil {
			t.Fatal(box)
		}
	}
}
func TestOCRRustFS(t *testing.T) {
	if os.Getenv("OCR_RUSTFS_TEST") != "1" {
		t.Skip("requires local RustFS")
	}
	t.Chdir("../../..")
	previous := global.GVA_CONFIG
	t.Cleanup(func() { global.GVA_CONFIG = previous })
	raw, err := os.ReadFile("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err = yaml.Unmarshal(raw, &global.GVA_CONFIG); err != nil {
		t.Fatal(err)
	}
	if global.GVA_CONFIG.System.OssType != "minio" || global.GVA_CONFIG.Minio.Endpoint != "127.0.0.1:9000" {
		t.Fatal("requires local minio")
	}
	testFrameworkDataset(t)
}
func TestOCRLocal(t *testing.T) {
	previous := global.GVA_CONFIG
	t.Cleanup(func() { global.GVA_CONFIG = previous })
	global.GVA_CONFIG.System.OssType = "local"
	global.GVA_CONFIG.Local.StorePath = t.TempDir()
	testFrameworkDataset(t)
}
func testFrameworkDataset(t *testing.T) {
	s := testOCR(t, frameworkStore{})
	a := sample(t, s)
	b := sample(t, s)
	if a.ImageKey == b.ImageKey {
		t.Fatal("same-name uploads collided")
	}
	if err := s.Export(context.Background(), io.Discard, nil); err != nil {
		t.Fatal(err)
	}
}

func TestOCRThousandLabels(t *testing.T) {
	s := testOCR(t, memoryStore{})
	ctx := context.Background()
	var input []model.OCRBox
	for i := 0; i < 50; i++ {
		input = append(input, model.OCRBox{Field: "quantity", Text: "3.5", X: i % 10 * 3, Y: i / 10 * 4, Width: 3, Height: 4})
	}
	for i := 0; i < 22; i++ {
		p := sample(t, s)
		if _, err := s.Save(ctx, 3, 0, req.OCRSave{ID: p.ID, Version: p.Version, Boxes: input}); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := s.Export(ctx, &b, nil); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("rec_gt.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil || strings.Count(string(raw), "\t3.5\n") != 1100 {
		t.Fatal("missing labels", err)
	}
}

func TestOCRListAndDelete(t *testing.T) {
	ctx := context.Background()
	s := testOCR(t, memoryStore{})
	if err := s.db.Exec("CREATE TABLE sys_users(id INTEGER PRIMARY KEY, nick_name TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.db.Exec("INSERT INTO sys_users VALUES (1,'创建者'),(2,'修改者')").Error; err != nil {
		t.Fatal(err)
	}
	a, b := sample(t, s), sample(t, s)
	page, err := s.List(ctx, req.OCRSearch{Keyword: "同名"})
	if err != nil || page.Total != 2 || page.List[0].CreatedByName != "创建者" || page.List[0].UpdatedByName != "修改者" || page.List[0].CreatedAt.IsZero() || page.List[0].UpdatedAt.IsZero() {
		t.Fatal(page, err)
	}
	in := req.OCRDelete{Items: []req.OCRDeleteItem{{ID: a.ID, Version: a.Version}, {ID: b.ID, Version: b.Version - 1}}}
	if err = s.Delete(ctx, 3, in); err == nil {
		t.Fatal("accepted stale batch")
	}
	if _, err = s.Detail(ctx, a.ID); err != nil {
		t.Fatal("partial delete", err)
	}
	in.Items[1].Version = b.Version
	if err = s.Delete(ctx, 3, in); err != nil {
		t.Fatal(err)
	}
	page, err = s.List(ctx, req.OCRSearch{})
	if err != nil || page.Total != 0 {
		t.Fatal(page, err)
	}
	var deleted model.OCRPhoto
	if err = s.db.Unscoped().First(&deleted, a.ID).Error; err != nil || !deleted.DeletedAt.Valid || !bool(deleted.IsDeleted) || deleted.DeletedBy == nil || *deleted.DeletedBy != 3 || deleted.Version != a.Version+1 {
		t.Fatalf("audit %+v %v", deleted, err)
	}
	if err = s.Export(ctx, io.Discard, nil); err == nil {
		t.Fatal("exported deleted images")
	}
	c := sample(t, s)
	if err = s.Delete(ctx, 3, req.OCRDelete{Items: []req.OCRDeleteItem{{ID: c.ID, Version: c.Version}}}); err != nil {
		t.Fatal(err)
	}
}
