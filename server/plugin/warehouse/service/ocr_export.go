package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/warehouse/model"
	"gorm.io/gorm"
)

func zipEntry(z *zip.Writer, name string, data []byte) error {
	f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

// Export pages through the corpus, keeping only one decoded image in memory.
// Close the ZIP only on success so a failed read cannot look like a complete dataset.
func (s *OCRService) Export(ctx context.Context, dst io.Writer, ids []uint) error {
	q := s.db.WithContext(ctx).Model(&model.OCRPhoto{}).Where("`count` > 0")
	if len(ids) > 0 {
		q = q.Where("id IN ?", ids)
	}
	var last uint
	if err := q.Session(&gorm.Session{}).Select("COALESCE(MAX(id),0)").Scan(&last).Error; err != nil {
		return err
	}
	if last == 0 {
		return NewDomainError(NotFound, "没有可导出的已标注图片")
	}
	tmp, err := os.CreateTemp("", "ocr-rec-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(dst)
	var batch []model.OCRPhoto
	err = q.Where("id <= ?", last).FindInBatches(&batch, 20, func(_ *gorm.DB, _ int) error {
		for _, p := range batch {
			if err := ctx.Err(); err != nil {
				return err
			}
			raw, err := s.store.read(ctx, p.ImageKey)
			if err != nil {
				return storageError(err)
			}
			if err = exportPhoto(z, tmp, p, raw); err != nil {
				return err
			}
		}
		return nil
	}).Error
	if err != nil {
		return err
	}
	if _, err = tmp.Seek(0, 0); err != nil {
		return err
	}
	f, err := z.Create("rec_gt.txt")
	if err != nil {
		return err
	}
	if _, err = io.Copy(f, tmp); err != nil {
		return err
	}
	return z.Close()
}

func exportPhoto(z *zip.Writer, rec io.Writer, p model.OCRPhoto, raw []byte) error {
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	base := fmt.Sprint(p.ID)
	photo := "images/" + base + ".jpg"
	if err = zipEntry(z, photo, raw); err != nil {
		return err
	}
	annotations := make([]map[string]any, 0, len(p.Boxes))
	for i, b := range p.Boxes {
		crop := fmt.Sprintf("crops/%s_%03d.png", base, i+1)
		f, err := z.CreateHeader(&zip.FileHeader{Name: crop, Method: zip.Store})
		if err != nil {
			return err
		}
		region := img.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(rectangle(b))
		if err = png.Encode(f, region); err != nil {
			return err
		}
		if _, err = fmt.Fprintf(rec, "%s\t%s\n", crop, b.Text); err != nil {
			return err
		}
		annotations = append(annotations, map[string]any{
			"@context": "http://www.w3.org/ns/anno.jsonld", "type": "Annotation",
			"body":   []any{map[string]string{"type": "TextualBody", "purpose": "transcribing", "value": b.Text}, map[string]string{"type": "TextualBody", "purpose": "tagging", "value": b.Field}},
			"target": map[string]any{"source": photo, "selector": map[string]string{"type": "FragmentSelector", "conformsTo": "http://www.w3.org/TR/media-frags/", "value": fmt.Sprintf("xywh=pixel:%d,%d,%d,%d", b.X, b.Y, b.Width, b.Height)}},
		})
	}
	for name, v := range map[string]any{"annotations": annotations, "bindings": p} {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if err = zipEntry(z, name+"/"+base+".json", data); err != nil {
			return err
		}
	}
	return nil
}
