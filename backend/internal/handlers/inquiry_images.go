package handlers

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
)

func validateInquiryImages(files []*multipart.FileHeader) error {
	if len(files) > 3 {
		return fmt.Errorf("Please attach no more than 3 images.")
	}
	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Filename))
		if file.Size <= 0 || file.Size > 2*1024*1024 {
			return fmt.Errorf("Each image must be no larger than 2MB.")
		}
		if !validEntryName(file.Filename) || !allowedExtension(ext, []string{"jpg", "jpeg", "png", "gif", "webp"}) || !validFileContent(file, ext) {
			return fmt.Errorf("Only valid JPG, PNG, GIF or WebP images are allowed.")
		}
	}
	return nil
}

// Attachments use the existing file manager root and FileAsset registry.
// Their generated directory associates them with the inquiry without a schema migration.
func (h *InquiryHandler) saveInquiryWithImages(c *gin.Context, row *models.Inquiry, files []*multipart.FileHeader) error {
	if len(files) == 0 {
		return h.DB.Create(row).Error
	}
	if h.Files == nil || h.Files.Cfg.FilePickerRoot == "" {
		return fmt.Errorf("image storage unavailable")
	}
	var saved []string
	err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		for _, file := range files {
			ext := strings.ToLower(filepath.Ext(file.Filename))
			rel := fmt.Sprintf("inquiries/%d/%s%s", row.ID, uuid.NewString(), ext)
			dst, _, err := filePath(h.Files.Cfg.FilePickerRoot, rel)
			if err != nil {
				return err
			}
			if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				return err
			}
			saved = append(saved, dst)
			if err = c.SaveUploadedFile(file, dst); err != nil {
				return err
			}
			if err = ensurePublicFilePermissions(h.Files.Cfg.FilePickerRoot, dst); err != nil {
				return err
			}
			asset := models.FileAsset{Path: rel, Name: file.Filename, Extension: ext, MimeType: mime.TypeByExtension(ext), Size: file.Size, URL: fileurl.LocalURI(rel), Uploader: "Public inquiry", Tags: "inquiry"}
			if err = tx.Create(&asset).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		for _, path := range saved {
			_ = os.Remove(path)
		}
	}
	return err
}
