package model

// OCRPhoto stores immutable object keys. A successful edit atomically switches the preview and labels.
type OCRPhoto struct {
	BusinessModel
	CreatedByName string   `json:"createdByName,omitempty" gorm:"->;-:migration"`
	UpdatedByName string   `json:"updatedByName,omitempty" gorm:"->;-:migration"`
	Name          string   `json:"name" gorm:"size:200;not null"`
	Width         int      `json:"width" gorm:"not null"`
	Height        int      `json:"height" gorm:"not null"`
	Size          int      `json:"size" gorm:"not null"`
	Count         int      `json:"count" gorm:"not null;default:0"`
	ImageKey      string   `json:"-" gorm:"size:255;not null;uniqueIndex"`
	PreviewKey    string   `json:"-" gorm:"size:255"`
	LabelsKey     string   `json:"-" gorm:"size:255"`
	Boxes         []OCRBox `json:"boxes,omitempty" gorm:"serializer:json;type:json"`
}

func (OCRPhoto) TableName() string { return "wh_ocr_photos" }

type OCRBox struct {
	Field    string `json:"field"`
	Text     string `json:"text"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	NoteID   uint   `json:"noteId,omitempty"`
	DetailID uint   `json:"detailId,omitempty"`
}
