package models

// PagePathOverride changes the public URL of one generated page for one locale.
// An absent row means the default URL is used.
type PagePathOverride struct {
	Base
	Kind     string `gorm:"size:16;not null;uniqueIndex:uq_page_path_target" json:"kind"`
	EntityID uint   `gorm:"not null;uniqueIndex:uq_page_path_target" json:"entity_id"`
	Locale   string `gorm:"size:2;not null;uniqueIndex:uq_page_path_target" json:"locale"`
	Path     string `gorm:"size:255;not null;uniqueIndex" json:"path"`
}

func (PagePathOverride) TableName() string { return "page_path_overrides" }
