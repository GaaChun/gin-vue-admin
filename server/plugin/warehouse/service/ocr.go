package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strings"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	req "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/request"
	resp "github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model/response"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OCRService struct {
	db    *gorm.DB
	store photoStore
}

func DefaultOCRService() *OCRService { return &OCRService{global.GVA_DB, frameworkStore{}} }
func storageError(err error) error {
	zap.L().Error("OCR对象存储失败", zap.Error(err))
	return NewDomainError(StateConflict, "无法读写训练图片，请检查系统存储配置（local 或 minio）")
}
func CanExportOCR(role uint) bool { return schemeAllowed(role, "/warehouse/ocr/export", "GET") }

func (s *OCRService) List(ctx context.Context, q req.OCRSearch) (resp.Page[model.OCRPhoto], error) {
	p := q.WithDefaults()
	result := resp.Page[model.OCRPhoto]{Page: p.Page, PageSize: p.PageSize}
	db := s.db.WithContext(ctx).Model(&model.OCRPhoto{})
	if q.Keyword != "" {
		db = db.Where("wh_ocr_photos.name LIKE ?", "%"+q.Keyword+"%")
	}
	if err := db.Count(&result.Total).Error; err != nil {
		return result, err
	}
	err := db.Select(`wh_ocr_photos.id, wh_ocr_photos.name, width, height, size, wh_ocr_photos.count,
 wh_ocr_photos.created_by, wh_ocr_photos.updated_by, wh_ocr_photos.created_at, wh_ocr_photos.updated_at, wh_ocr_photos.version,
 creator.nick_name AS created_by_name, editor.nick_name AS updated_by_name`).
		Joins("LEFT JOIN sys_users AS creator ON creator.id = wh_ocr_photos.created_by").
		Joins("LEFT JOIN sys_users AS editor ON editor.id = wh_ocr_photos.updated_by").
		Order("wh_ocr_photos.id desc").Offset((p.Page - 1) * p.PageSize).Limit(p.PageSize).Find(&result.List).Error
	return result, err
}
func (s *OCRService) Detail(ctx context.Context, id uint) (model.OCRPhoto, error) {
	var photo model.OCRPhoto
	err := s.db.WithContext(ctx).First(&photo, id).Error
	if err == gorm.ErrRecordNotFound {
		err = NewDomainError(NotFound, "图片不存在")
	}
	return photo, err
}
func (s *OCRService) Image(ctx context.Context, id uint, preview bool) ([]byte, error) {
	photo, err := s.Detail(ctx, id)
	if err != nil {
		return nil, err
	}
	key := photo.ImageKey
	if preview {
		key = photo.PreviewKey
	}
	if key == "" {
		return nil, NewDomainError(NotFound, "尚未生成预览")
	}
	b, err := s.store.read(ctx, key)
	if err != nil {
		return nil, storageError(err)
	}
	return b, nil
}

const MaxPhotoSize = 2 << 20

func (s *OCRService) Upload(ctx context.Context, user uint, name string, b []byte) (model.OCRPhoto, error) {
	var photo model.OCRPhoto
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 2560 || cfg.Height > 2560 || len(b) > MaxPhotoSize || utf8.RuneCountInString(name) > 200 || strings.TrimSpace(name) == "" {
		return photo, NewDomainError(ValidationFailed, "请上传长边不超过 2560 像素、大小不超过 2 MiB 的 JPEG 图片，文件名最多 200 字")
	}
	if _, err = jpeg.Decode(bytes.NewReader(b)); err != nil {
		return photo, NewDomainError(ValidationFailed, "图片损坏")
	}
	photo = model.OCRPhoto{BusinessModel: model.BusinessModel{CreatedBy: user, UpdatedBy: user, Version: 1}, Name: name, Width: cfg.Width, Height: cfg.Height, Size: len(b)}
	if photo.ImageKey, err = s.store.put(ctx, b, ".jpg"); err != nil {
		return photo, storageError(err)
	}
	if err = s.db.WithContext(ctx).Create(&photo).Error; err != nil {
		s.store.remove(photo.ImageKey)
	}
	return photo, err
}

func validateBoxes(boxes []model.OCRBox, w, h int) error {
	if len(boxes) > 300 {
		return NewDomainError(ValidationFailed, "每张最多 300 个框")
	}
	area := 0
	for i, b := range boxes {
		if b.Field != "name" && b.Field != "quantity" && b.Field != "unitPrice" && b.Field != "custom" {
			return NewDomainError(ValidationFailed, "未知标注字段")
		}
		if b.X < 0 || b.Y < 0 || b.Width <= 0 || b.Height <= 0 || b.X > w-b.Width || b.Y > h-b.Height {
			return NewDomainError(ValidationFailed, "标注框超出图片范围")
		}
		area += b.Width * b.Height
		if area > 4*w*h {
			return NewDomainError(ValidationFailed, "标注重叠面积过大")
		}
		if strings.TrimSpace(b.Text) == "" || strings.ContainsAny(b.Text, "\r\n\t") || utf8.RuneCountInString(b.Text) > 200 {
			return NewDomainError(ValidationFailed, "标注内容应为 1 到 200 字的单行文本")
		}
		boxes[i].Text = strings.TrimSpace(b.Text)
		if (b.NoteID == 0) != (b.DetailID == 0) || b.Field == "custom" && b.NoteID != 0 {
			return NewDomainError(ValidationFailed, "送货单绑定无效")
		}
	}
	return nil
}

func (s *OCRService) checkRefs(ctx context.Context, role uint, boxes []model.OCRBox) error {
	ids := map[uint]uint{}
	for _, b := range boxes {
		if b.DetailID != 0 {
			if id := ids[b.DetailID]; id != 0 && id != b.NoteID {
				return NewDomainError(ValidationFailed, "明细绑定冲突")
			}
			ids[b.DetailID] = b.NoteID
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if !schemeAllowed(role, "/warehouse/delivery/detail", "GET") {
		return NewDomainError(Forbidden, "无送货单详情权限")
	}
	keys := make([]uint, 0, len(ids))
	for k := range ids {
		keys = append(keys, k)
	}
	var details []model.DeliveryDetail
	db := s.db.WithContext(ctx)
	if err := db.Where("id IN ? AND note_id IN (?)", keys, db.Model(&model.DeliveryNote{}).Select("id")).Find(&details).Error; err != nil {
		return err
	}
	for _, d := range details {
		if ids[d.ID] == d.NoteID {
			delete(ids, d.ID)
		}
	}
	if len(ids) > 0 {
		return NewDomainError(ValidationFailed, "送货单或明细已失效，请重新绑定或改为手填")
	}
	return nil
}

func rectangle(b model.OCRBox) image.Rectangle {
	return image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
}
func preview(src image.Image, boxes []model.OCRBox) ([]byte, error) {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	ink := image.NewUniform(color.RGBA{0, 155, 105, 255})
	for _, b := range boxes {
		r := rectangle(b)
		x, y, u, v := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
		for _, edge := range []image.Rectangle{image.Rect(x, y, u, y+3), image.Rect(x, v-3, u, v), image.Rect(x, y, x+3, v), image.Rect(u-3, y, u, v)} {
			draw.Draw(dst, edge.Intersect(r), ink, image.Point{}, draw.Src)
		}
	}
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 80})
	return buf.Bytes(), err
}

func (s *OCRService) Save(ctx context.Context, user, role uint, in req.OCRSave) (model.OCRPhoto, error) {
	p, err := s.Detail(ctx, in.ID)
	if err != nil {
		return p, err
	}
	stale := NewDomainError(VersionConflict, "标注已被修改，请重新打开图片")
	if p.Version != in.Version {
		return p, stale
	}
	if err = validateBoxes(in.Boxes, p.Width, p.Height); err != nil {
		return p, err
	}
	if err = s.checkRefs(ctx, role, in.Boxes); err != nil {
		return p, err
	}
	raw, err := s.store.read(ctx, p.ImageKey)
	if err != nil {
		return p, storageError(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return p, err
	}
	marked, err := preview(img, in.Boxes)
	if err != nil {
		return p, err
	}
	oldImage, oldJSON := p.PreviewKey, p.LabelsKey
	p.Boxes, p.Count, p.UpdatedBy, p.Version = in.Boxes, len(in.Boxes), user, p.Version+1
	labels, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	if p.PreviewKey, err = s.store.put(ctx, marked, ".jpg"); err != nil {
		return p, storageError(err)
	}
	if p.LabelsKey, err = s.store.put(ctx, labels, ".json"); err != nil {
		s.store.remove(p.PreviewKey)
		return p, storageError(err)
	}
	result := s.db.WithContext(ctx).Model(&p).Where("version = ?", in.Version).Select("PreviewKey", "LabelsKey", "Boxes", "Count", "UpdatedBy", "Version", "UpdatedAt").Updates(&p)
	if result.Error != nil || result.RowsAffected != 1 {
		s.store.remove(p.PreviewKey)
		s.store.remove(p.LabelsKey)
		if result.Error != nil {
			return p, result.Error
		}
		return p, stale
	}
	s.store.remove(oldImage)
	s.store.remove(oldJSON)
	return p, nil
}

// Delete hides the complete batch atomically. Retain storage objects for audit and recovery.
func (s *OCRService) Delete(ctx context.Context, actor uint, in req.OCRDelete) error {
	if len(in.Items) == 0 || len(in.Items) > 100 {
		return NewDomainError(ValidationFailed, "请选择 1 至 100 张图片")
	}
	versions := make(map[uint]uint64, len(in.Items))
	ids := make([]uint, 0, len(in.Items))
	for _, v := range in.Items {
		if v.ID == 0 || v.Version == 0 || versions[v.ID] != 0 {
			return NewDomainError(ValidationFailed, "图片编号或版本无效")
		}
		ids = append(ids, v.ID)
		versions[v.ID] = v.Version
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []model.OCRPhoto
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "version").Where("id IN ?", ids).Order("id").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return NewDomainError(NotFound, "部分图片已删除，请刷新后重试")
		}
		for i := range rows {
			row := &rows[i]
			version := versions[row.ID]
			if err := CheckVersion(row.Version, &version); err != nil {
				return err
			}
			ApplyDeleteAudit(&row.BusinessModel, actor)
			if err := tx.Model(row).Select("updated_by", "version", "deleted_by", "is_deleted").Updates(row).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&rows).Error
	})
}

func CanDeleteOCR(role uint) bool { return schemeAllowed(role, "/warehouse/ocr/delete", "DELETE") }
func CanUploadOCR(role uint) bool { return schemeAllowed(role, "/warehouse/ocr/upload", "POST") }
