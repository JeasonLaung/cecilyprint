package models

import "time"

// ContentEntry stores build-time editorial content (blog, knowledge and fixed
// legal pages). Each locale is a row so translations remain independent.
type ContentEntry struct {
	Base
	Type           string     `gorm:"size:24;uniqueIndex:idx_content_identity;index;not null" json:"type"`
	Locale         string     `gorm:"size:16;uniqueIndex:idx_content_identity;index;not null" json:"locale"`
	Slug           string     `gorm:"size:160;uniqueIndex:idx_content_identity;not null" json:"slug"`
	Title          string     `gorm:"size:255;not null" json:"title"`
	Excerpt        string     `gorm:"type:text" json:"excerpt"`
	Body           string     `gorm:"type:longtext" json:"body"`
	CoverImage     string     `gorm:"size:500" json:"cover_image"`
	Icon           string     `gorm:"size:32" json:"icon"`
	Author         string     `gorm:"size:96" json:"author"`
	SEOTitle       string     `gorm:"size:255" json:"seo_title"`
	SEODescription string     `gorm:"size:500" json:"seo_description"`
	Status         string     `gorm:"size:16;default:draft;index" json:"status"`
	PublishedAt    *time.Time `gorm:"index" json:"published_at"`
	SortOrder      int        `gorm:"default:0;index" json:"sort_order"`
}
