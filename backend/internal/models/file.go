// Package models — 文件选择器资产
package models

// FileAsset 线上文件元数据，所有上传到 FILE_PICKER_ROOT 的文件都登记到这里
type FileAsset struct {
	Base
	Path       string `gorm:"size:512;uniqueIndex:,length:191;not null" json:"path"` // 相对 FILE_PICKER_ROOT
	Name       string `gorm:"size:255;not null" json:"name"`
	Extension  string `gorm:"size:16;index" json:"extension"`
	MimeType   string `gorm:"size:64;index" json:"mime_type"`
	Size       int64  `json:"size"`
	URL        string `gorm:"size:512" json:"url"` // 持久化逻辑 URI（local://、oss://、cdn://）
	UploaderID uint   `gorm:"index" json:"uploader_id,omitempty"`
	Uploader   string `gorm:"size:64" json:"uploader"`
	Tags       string `gorm:"size:255" json:"tags,omitempty"` // 逗号分隔标签
}
