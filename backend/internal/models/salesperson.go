package models

// Salesperson stores the contact profile managed by administrators.
type Salesperson struct {
	Base
	Name      string   `gorm:"size:100;not null;index" json:"name"`
	Position  string   `gorm:"size:100" json:"position"`
	Phone     string   `gorm:"size:50;index" json:"phone"`
	WhatsApp  string   `gorm:"column:whats_app;size:50;index" json:"whatsapp"`
	Email     string   `gorm:"size:160;index" json:"email"`
	Address   string   `gorm:"size:500" json:"address"`
	Avatar    string   `gorm:"size:500" json:"avatar"`
	Languages []string `gorm:"type:text;serializer:json" json:"languages"`
	Enabled   bool     `gorm:"not null;index" json:"enabled"`
	IsDefault bool     `gorm:"not null;default:false;index" json:"is_default"`
	SortOrder int      `gorm:"not null;default:0;index" json:"sort_order"`
	Remark    string   `gorm:"size:500" json:"remark"`
}
