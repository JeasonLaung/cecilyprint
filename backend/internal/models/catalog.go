package models

// Catalogue schema is managed by backend/update.sql, never by server startup.
type CatalogCategory struct {
	Base
	Slug         string                       `gorm:"size:128;uniqueIndex;not null" json:"slug"`
	ParentID     *uint                        `gorm:"index" json:"parent_id"`
	ImageURL     string                       `gorm:"size:500" json:"image_url"`
	Pinned       bool                         `gorm:"not null;default:false" json:"pinned"`
	SortOrder    int                          `gorm:"not null;default:0" json:"sort_order"`
	Status       string                       `gorm:"size:16;not null;default:active" json:"status"`
	Translations []CatalogCategoryTranslation `gorm:"foreignKey:CategoryID" json:"translations"`
}
type CatalogCategoryTranslation struct {
	Base
	CategoryID      uint   `gorm:"uniqueIndex:ux_category_locale;not null" json:"category_id"`
	Locale          string `gorm:"size:8;uniqueIndex:ux_category_locale;not null" json:"locale"`
	Name            string `gorm:"size:180;not null" json:"name"`
	Description     string `gorm:"type:text" json:"description"`
	MetaTitle       string `gorm:"size:255" json:"meta_title"`
	MetaDescription string `gorm:"size:500" json:"meta_description"`
	ImageAlt        string `gorm:"size:255" json:"image_alt"`
}
type CatalogProduct struct {
	Base
	CategoryID      uint                           `gorm:"not null;index" json:"category_id"`
	Slug            string                         `gorm:"size:128;uniqueIndex;not null" json:"slug"`
	SKU             string                         `gorm:"size:96;uniqueIndex;not null" json:"sku"`
	PrimaryImageID  *uint                          `json:"primary_image_id"`
	MOQ             *int                           `json:"moq"`
	Unit            string                         `gorm:"size:32;not null;default:piece" json:"unit"`
	UnitPrice       *float64                       `gorm:"type:decimal(12,2)" json:"unit_price"`
	Pinned          bool                           `gorm:"not null;default:false" json:"pinned"`
	SortOrder       int                            `gorm:"not null;default:0" json:"sort_order"`
	Status          string                         `gorm:"size:16;not null;default:draft" json:"status"`
	Category        CatalogCategory                `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Translations    []CatalogProductTranslation    `gorm:"foreignKey:ProductID" json:"translations"`
	Images          []CatalogProductImage          `gorm:"foreignKey:ProductID" json:"images"`
	AttributeValues []CatalogProductAttributeValue `gorm:"foreignKey:ProductID" json:"attribute_values"`
}
type CatalogProductTranslation struct {
	Base
	ProductID       uint   `gorm:"uniqueIndex:ux_product_locale;not null" json:"product_id"`
	Locale          string `gorm:"size:8;uniqueIndex:ux_product_locale;not null" json:"locale"`
	Name            string `gorm:"size:180;not null" json:"name"`
	Summary         string `gorm:"size:500" json:"summary"`
	Description     string `gorm:"type:longtext" json:"description"`
	MetaTitle       string `gorm:"size:255" json:"meta_title"`
	MetaDescription string `gorm:"size:500" json:"meta_description"`
}
type CatalogProductImage struct {
	Base
	ProductID    uint                             `gorm:"not null;index" json:"product_id"`
	URL          string                           `gorm:"size:500;not null" json:"url"`
	SortOrder    int                              `gorm:"not null;default:0" json:"sort_order"`
	Translations []CatalogProductImageTranslation `gorm:"foreignKey:ImageID" json:"translations"`
}
type CatalogProductImageTranslation struct {
	Base
	ImageID uint   `gorm:"uniqueIndex:ux_product_image_locale;not null" json:"image_id"`
	Locale  string `gorm:"size:8;uniqueIndex:ux_product_image_locale;not null" json:"locale"`
	Alt     string `gorm:"size:255" json:"alt"`
}
type CatalogAttribute struct {
	Base
	CategoryID   *uint                         `gorm:"index;uniqueIndex:ux_attribute_category_code" json:"category_id"`
	Code         string                        `gorm:"size:96;uniqueIndex:ux_attribute_category_code;not null" json:"code"`
	SortOrder    int                           `json:"sort_order"`
	Status       string                        `gorm:"size:16;not null;default:active" json:"status"`
	Translations []CatalogAttributeTranslation `gorm:"foreignKey:AttributeID" json:"translations"`
	Values       []CatalogAttributeValue       `gorm:"foreignKey:AttributeID" json:"values"`
}
type CatalogAttributeTranslation struct {
	Base
	AttributeID uint   `gorm:"uniqueIndex:ux_attribute_locale;not null" json:"attribute_id"`
	Locale      string `gorm:"size:8;uniqueIndex:ux_attribute_locale;not null" json:"locale"`
	Name        string `gorm:"size:180;not null" json:"name"`
}
type CatalogAttributeValue struct {
	Base
	AttributeID  uint                               `gorm:"not null;index;uniqueIndex:ux_attribute_value_code" json:"attribute_id"`
	Code         string                             `gorm:"size:96;not null;uniqueIndex:ux_attribute_value_code" json:"code"`
	SortOrder    int                                `json:"sort_order"`
	Translations []CatalogAttributeValueTranslation `gorm:"foreignKey:ValueID" json:"translations"`
}
type CatalogAttributeValueTranslation struct {
	Base
	ValueID uint   `gorm:"uniqueIndex:ux_attribute_value_locale;not null" json:"value_id"`
	Locale  string `gorm:"size:8;uniqueIndex:ux_attribute_value_locale;not null" json:"locale"`
	Label   string `gorm:"size:180;not null" json:"label"`
}
type CatalogProductAttributeValue struct {
	Base
	ProductID   uint `gorm:"not null;uniqueIndex:ux_product_attribute_value" json:"product_id"`
	AttributeID uint `gorm:"not null;uniqueIndex:ux_product_attribute_value" json:"attribute_id"`
	ValueID     uint `gorm:"not null;uniqueIndex:ux_product_attribute_value" json:"value_id"`
	SortOrder   int  `json:"sort_order"`
}

func (CatalogCategory) TableName() string                { return "catalog_categories" }
func (CatalogCategoryTranslation) TableName() string     { return "catalog_category_translations" }
func (CatalogProduct) TableName() string                 { return "catalog_products" }
func (CatalogProductTranslation) TableName() string      { return "catalog_product_translations" }
func (CatalogProductImage) TableName() string            { return "catalog_product_images" }
func (CatalogProductImageTranslation) TableName() string { return "catalog_product_image_translations" }
func (CatalogAttribute) TableName() string               { return "catalog_attributes" }
func (CatalogAttributeTranslation) TableName() string    { return "catalog_attribute_translations" }
func (CatalogAttributeValue) TableName() string          { return "catalog_attribute_values" }
func (CatalogAttributeValueTranslation) TableName() string {
	return "catalog_attribute_value_translations"
}
func (CatalogProductAttributeValue) TableName() string { return "catalog_product_attribute_values" }
