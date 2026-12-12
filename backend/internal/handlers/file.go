// Package handlers — 文件选择器：浏览/上传/删除/目录管理
// 行为：所有文件落到 FILE_PICKER_ROOT 下；DB 登记 FileAsset 元数据
package handlers

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/fileurl"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// FileHandler 处理 /api/files/*
type FileHandler struct {
	DB  *gorm.DB
	Cfg *config.Config
}

func NewFileHandler(db *gorm.DB, cfg *config.Config) *FileHandler {
	return &FileHandler{DB: db, Cfg: cfg}
}

// filePath resolves a user-supplied relative path below FILE_PICKER_ROOT.
// filepath.Rel is used instead of a string prefix check so relative roots such
// as "./uploads" work correctly and sibling paths cannot pass the boundary.
func filePath(root, rel string) (string, string, error) {
	if root == "" {
		return "", "", errors.New("file picker root is empty")
	}
	if rel == "" {
		rel = "."
	}
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", "", errors.New("path must be relative")
	}

	cleanRel := filepath.Clean(rel)
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(rootAbs, cleanRel))
	if err != nil {
		return "", "", err
	}
	relToRoot, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) {
		return "", "", errors.New("path is outside file picker root")
	}
	return targetAbs, cleanRel, nil
}

func validEntryName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name &&
		!filepath.IsAbs(name) && filepath.VolumeName(name) == ""
}

func allowedExtension(ext string, allowed []string) bool {
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	for _, candidate := range allowed {
		if strings.TrimPrefix(strings.ToLower(strings.TrimSpace(candidate)), ".") == ext {
			return true
		}
	}
	return false
}

func validFileContent(fileHeader *multipart.FileHeader, ext string) bool {
	file, err := fileHeader.Open()
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, 512)
	n, err := file.Read(header)
	if err != nil && err != io.EOF {
		return false
	}
	detected := http.DetectContentType(header[:n])
	if ext == ".docx" || ext == ".xlsx" {
		if detected != "application/zip" {
			return false
		}
		archive, err := zip.NewReader(file, fileHeader.Size)
		if err != nil {
			return false
		}
		required := "word/document.xml"
		if ext == ".xlsx" {
			required = "xl/workbook.xml"
		}
		for _, entry := range archive.File {
			if entry.Name == required {
				return true
			}
		}
		return false
	}
	if ext == ".csv" || ext == ".txt" {
		return detected == "text/plain; charset=utf-8" && !bytes.ContainsRune(header[:n], '\x00')
	}
	allowedMIME := map[string][]string{
		".jpg": {"image/jpeg"}, ".jpeg": {"image/jpeg"}, ".png": {"image/png"},
		".gif": {"image/gif"}, ".webp": {"image/webp"}, ".pdf": {"application/pdf"},
	}
	for _, candidate := range allowedMIME[ext] {
		if detected == candidate {
			return true
		}
	}
	return false
}

func isSameOrChild(parent, target string) bool {
	rel, err := filepath.Rel(parent, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ensurePublicFilePermissions makes an uploaded file readable by the static
// file server and every managed parent directory traversable. Explicitly add
// the bits because a restrictive process umask can otherwise make uploads
// return 403 when they are served by a separate web server such as nginx.
func ensurePublicFilePermissions(root, file string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	fileAbs, err := filepath.Abs(file)
	if err != nil || !isSameOrChild(rootAbs, fileAbs) {
		return errors.New("file is outside file picker root")
	}
	info, err := os.Stat(fileAbs)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("uploaded path is not a regular file")
	}
	if err := os.Chmod(fileAbs, 0o644); err != nil {
		return fmt.Errorf("chmod file: %w", err)
	}

	for directory := filepath.Dir(fileAbs); isSameOrChild(rootAbs, directory); directory = filepath.Dir(directory) {
		info, err := os.Stat(directory)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("managed parent path is not a directory")
		}
		if err := os.Chmod(directory, 0o755); err != nil {
			return fmt.Errorf("chmod directory: %w", err)
		}
		if directory == rootAbs {
			break
		}
	}
	return nil
}

func copyFSPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("symbolic links are not supported")
	}
	if info.IsDir() {
		if err := os.Mkdir(destination, info.Mode().Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyFSPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	if !info.Mode().IsRegular() {
		return errors.New("unsupported file type")
	}

	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(destination)
		return err
	}
	return out.Close()
}

// 浏览目录与文件
// GET /api/files/browse?path=
// 返回：dirs[] + files[]
type fsEntry struct {
	Name       string `json:"name"`
	IsDir      bool   `json:"is_dir"`
	Size       int64  `json:"size"`
	ModTime    int64  `json:"mod_time"`
	Extension  string `json:"extension,omitempty"`
	MimeType   string `json:"mime_type,omitempty"`
	URL        string `json:"url,omitempty"`
	StorageURI string `json:"storage_uri,omitempty"`
}

type fileAssetView struct {
	ID         uint   `json:"id"`
	Path       string `json:"path"`
	Name       string `json:"name"`
	Extension  string `json:"extension"`
	MimeType   string `json:"mime_type"`
	Size       int64  `json:"size"`
	URL        string `json:"url"`
	StorageURI string `json:"storage_uri"`
	UploaderID uint   `json:"uploader_id,omitempty"`
	Uploader   string `json:"uploader"`
	Tags       string `json:"tags,omitempty"`
	CreatedAt  any    `json:"created_at"`
	UpdatedAt  any    `json:"updated_at"`
}

func (h *FileHandler) urlResolver(c *gin.Context) *fileurl.Resolver {
	if h.DB != nil {
		if settings, err := fileurl.LoadSettings(c.Request.Context(), h.DB); err == nil {
			return settings.Resolver()
		}
	}
	return fileurl.DefaultSettings().Resolver()
}

func (h *FileHandler) assetView(asset models.FileAsset, resolver *fileurl.Resolver) fileAssetView {
	storageURI := strings.TrimSpace(asset.URL)
	if storageURI == "" || strings.HasPrefix(storageURI, "/static/files/") || strings.HasPrefix(storageURI, resolver.LocalPath+"/") {
		storageURI = fileurl.LocalURI(asset.Path)
	}
	return fileAssetView{
		ID: asset.ID, Path: asset.Path, Name: asset.Name, Extension: asset.Extension,
		MimeType: asset.MimeType, Size: asset.Size, URL: resolver.Resolve(storageURI),
		StorageURI: storageURI, UploaderID: asset.UploaderID, Uploader: asset.Uploader,
		Tags: asset.Tags, CreatedAt: asset.CreatedAt, UpdatedAt: asset.UpdatedAt,
	}
}

func (h *FileHandler) GetSettings(c *gin.Context) {
	settings, err := fileurl.LoadSettings(c.Request.Context(), h.DB)
	if err != nil {
		Internal(c, err)
		return
	}
	// Configuration values must be returned verbatim instead of passing through
	// the public file URL resolver used by normal API payloads.
	c.JSON(http.StatusOK, R{Code: 0, Message: "ok", Data: settings})
}

func (h *FileHandler) UpdateSettings(c *gin.Context) {
	var body fileurl.Settings
	if err := c.ShouldBindJSON(&body); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if err := body.Validate(false); err != nil {
		BadRequest(c, err.Error())
		return
	}
	settings, err := fileurl.SaveSettings(c.Request.Context(), h.DB, body)
	if err != nil {
		Internal(c, err)
		return
	}
	c.JSON(http.StatusOK, R{Code: 0, Message: "ok", Data: settings})
}

func (h *FileHandler) Browse(c *gin.Context) {
	resolver := h.urlResolver(c)
	root := h.Cfg.FilePickerRoot
	if root == "" {
		BadRequest(c, "FILE_PICKER_ROOT 未配置")
		return
	}
	abs, cleanRel, err := filePath(root, c.Query("path"))
	if err != nil {
		BadRequest(c, "invalid path")
		return
	}
	// API paths are URLs, so always return forward slashes even on Windows.
	cleanRel = filepath.ToSlash(cleanRel)
	info, err := os.Stat(abs)
	if err != nil {
		NotFound(c, "path not found")
		return
	}
	if !info.IsDir() {
		// 单文件元数据
		OK(c, gin.H{
			"path": cleanRel,
			"entries": []fsEntry{{
				Name:    info.Name(),
				IsDir:   false,
				Size:    info.Size(),
				ModTime: info.ModTime().Unix(),
			}},
		})
		return
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		Internal(c, err)
		return
	}
	out := make([]fsEntry, 0, len(entries))
	for _, e := range entries {
		fi, _ := e.Info()
		entry := fsEntry{
			Name:    e.Name(),
			IsDir:   e.IsDir(),
			Size:    fi.Size(),
			ModTime: fi.ModTime().Unix(),
		}
		if !e.IsDir() {
			ext := strings.ToLower(filepath.Ext(e.Name()))
			entry.Extension = ext
			entry.MimeType = mime.TypeByExtension(ext)
			entry.StorageURI = fileurl.LocalURI(filepath.ToSlash(filepath.Join(cleanRel, e.Name())))
			entry.URL = resolver.Resolve(entry.StorageURI)
		}
		out = append(out, entry)
	}
	// 目录在前
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	OK(c, gin.H{"path": cleanRel, "entries": out})
}

// 上传文件（multipart）
// POST /api/files/upload?dir=
// 表单字段：file
func (h *FileHandler) Upload(c *gin.Context) {
	root := h.Cfg.FilePickerRoot
	if root == "" {
		BadRequest(c, "FILE_PICKER_ROOT 未配置")
		return
	}
	absDir, cleanRel, err := filePath(root, c.Query("dir"))
	if err != nil {
		BadRequest(c, "invalid dir")
		return
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		Internal(c, fmt.Errorf("mkdir: %w", err))
		return
	}

	maxBytes := int64(h.Cfg.FilePickerMaxMB)*1024*1024 + 1<<20
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	file, err := c.FormFile("file")
	if err != nil {
		BadRequest(c, "file required")
		return
	}
	// 大小校验
	if h.Cfg.FilePickerMaxMB > 0 && file.Size > int64(h.Cfg.FilePickerMaxMB)*1024*1024 {
		BadRequest(c, fmt.Sprintf("file too large (max %dMB)", h.Cfg.FilePickerMaxMB))
		return
	}
	// 扩展名校验
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedExtension(ext, h.Cfg.FilePickerAllowedExt) {
		BadRequest(c, "extension not allowed: "+ext)
		return
	}
	if !validEntryName(file.Filename) || !validFileContent(file, ext) {
		BadRequest(c, "file content does not match an allowed file type")
		return
	}
	dstName := file.Filename
	dstPath := filepath.Join(absDir, dstName)
	if err := c.SaveUploadedFile(file, dstPath); err != nil {
		Internal(c, err)
		return
	}
	if err := ensurePublicFilePermissions(root, dstPath); err != nil {
		_ = os.Remove(dstPath)
		Internal(c, err)
		return
	}
	// 入库
	relPath := filepath.ToSlash(filepath.Join(cleanRel, dstName))
	user := middleware.FromContext(c)
	asset := models.FileAsset{
		Path:       relPath,
		Name:       dstName,
		Extension:  ext,
		MimeType:   mime.TypeByExtension(ext),
		Size:       file.Size,
		URL:        fileurl.LocalURI(relPath),
		UploaderID: user.ID,
		Uploader:   user.Username,
	}
	// upsert：路径唯一
	var exist models.FileAsset
	if err := h.DB.Where("path = ?", relPath).First(&exist).Error; err == nil {
		// 更新
		h.DB.Model(&exist).Updates(map[string]interface{}{
			"name":        asset.Name,
			"extension":   asset.Extension,
			"mime_type":   asset.MimeType,
			"size":        asset.Size,
			"url":         asset.URL,
			"uploader_id": asset.UploaderID,
			"uploader":    asset.Uploader,
		})
		asset = exist
	} else {
		h.DB.Create(&asset)
	}
	Created(c, h.assetView(asset, h.urlResolver(c)))
}

// 列表（带分页 / 过滤）
// GET /api/files?q=&ext=&page=&size=
func (h *FileHandler) List(c *gin.Context) {
	page, size := Page(c)
	var list []models.FileAsset
	var total int64
	tx := h.DB.Model(&models.FileAsset{})
	if v := c.Query("q"); v != "" {
		tx = tx.Where("name LIKE ?", "%"+v+"%")
	}
	if v := c.Query("ext"); v != "" {
		tx = tx.Where("extension = ?", "."+strings.TrimPrefix(v, "."))
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	views := make([]fileAssetView, 0, len(list))
	resolver := h.urlResolver(c)
	for _, asset := range list {
		views = append(views, h.assetView(asset, resolver))
	}
	OK(c, PageResult{List: views, Total: total, Page: page, Size: size})
}

// 删除文件（DB + 磁盘）
// DELETE /api/files/:id
func (h *FileHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	var asset models.FileAsset
	if err := h.DB.First(&asset, id).Error; err != nil {
		NotFound(c, "file not found")
		return
	}
	abs, _, err := filePath(h.Cfg.FilePickerRoot, asset.Path)
	if err != nil {
		BadRequest(c, "invalid path")
		return
	}
	if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
		Internal(c, err)
		return
	}
	if err := h.DB.Delete(&asset).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// 创建目录
// POST /api/files/mkdir?path=&name=
func (h *FileHandler) Mkdir(c *gin.Context) {
	root := h.Cfg.FilePickerRoot
	rel := c.Query("path")
	name := strings.TrimSpace(c.Query("name"))
	if !validEntryName(name) {
		BadRequest(c, "invalid name")
		return
	}
	abs, cleanRel, err := filePath(root, filepath.Join(rel, name))
	if err != nil {
		BadRequest(c, "invalid path")
		return
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"path": filepath.ToSlash(cleanRel), "created": true})
}

type fileOperationRequest struct {
	Source      string `json:"source" binding:"required"`
	Destination string `json:"destination" binding:"required"`
}

func (h *FileHandler) operationPaths(c *gin.Context, request fileOperationRequest) (string, string, string, string, bool) {
	sourceAbs, sourceRel, err := filePath(h.Cfg.FilePickerRoot, request.Source)
	if err != nil || sourceRel == "." {
		BadRequest(c, "invalid source path")
		return "", "", "", "", false
	}
	destinationAbs, destinationRel, err := filePath(h.Cfg.FilePickerRoot, request.Destination)
	if err != nil || destinationRel == "." {
		BadRequest(c, "invalid destination path")
		return "", "", "", "", false
	}
	if sourceAbs == destinationAbs {
		BadRequest(c, "source and destination are the same")
		return "", "", "", "", false
	}
	if _, err := os.Stat(destinationAbs); err == nil {
		BadRequest(c, "destination already exists")
		return "", "", "", "", false
	} else if !os.IsNotExist(err) {
		Internal(c, err)
		return "", "", "", "", false
	}
	parentInfo, err := os.Stat(filepath.Dir(destinationAbs))
	if err != nil || !parentInfo.IsDir() {
		BadRequest(c, "destination directory not found")
		return "", "", "", "", false
	}
	return sourceAbs, filepath.ToSlash(sourceRel), destinationAbs, filepath.ToSlash(destinationRel), true
}

func (h *FileHandler) registerFiles(rel string, uploaderID uint, uploader string) error {
	rootAbs, _, err := filePath(h.Cfg.FilePickerRoot, ".")
	if err != nil {
		return err
	}
	startAbs, _, err := filePath(h.Cfg.FilePickerRoot, rel)
	if err != nil {
		return err
	}
	return h.DB.Transaction(func(tx *gorm.DB) error {
		return filepath.WalkDir(startAbs, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			entryRel, err := filepath.Rel(rootAbs, path)
			if err != nil {
				return err
			}
			entryRel = filepath.ToSlash(entryRel)
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			asset := models.FileAsset{}
			return tx.Where("path = ?", entryRel).Assign(models.FileAsset{
				Path: entryRel, Name: entry.Name(), Extension: ext, MimeType: mime.TypeByExtension(ext),
				Size: info.Size(), URL: fileurl.LocalURI(entryRel), UploaderID: uploaderID, Uploader: uploader,
			}).FirstOrCreate(&asset).Error
		})
	})
}

func (h *FileHandler) Copy(c *gin.Context) {
	var request fileOperationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		BadRequest(c, "source and destination required")
		return
	}
	sourceAbs, _, destinationAbs, destinationRel, ok := h.operationPaths(c, request)
	if !ok {
		return
	}
	info, err := os.Stat(sourceAbs)
	if err != nil {
		NotFound(c, "source not found")
		return
	}
	if info.IsDir() && isSameOrChild(sourceAbs, destinationAbs) {
		BadRequest(c, "cannot copy a directory into itself")
		return
	}
	if !info.IsDir() && !allowedExtension(filepath.Ext(destinationRel), h.Cfg.FilePickerAllowedExt) {
		BadRequest(c, "extension not allowed: "+filepath.Ext(destinationRel))
		return
	}
	if err := copyFSPath(sourceAbs, destinationAbs); err != nil {
		_ = os.RemoveAll(destinationAbs)
		Internal(c, err)
		return
	}
	user := middleware.FromContext(c)
	if err := h.registerFiles(destinationRel, user.ID, user.Username); err != nil {
		_ = os.RemoveAll(destinationAbs)
		Internal(c, err)
		return
	}
	Created(c, gin.H{"path": destinationRel})
}

func (h *FileHandler) Move(c *gin.Context) {
	var request fileOperationRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		BadRequest(c, "source and destination required")
		return
	}
	sourceAbs, sourceRel, destinationAbs, destinationRel, ok := h.operationPaths(c, request)
	if !ok {
		return
	}
	info, err := os.Stat(sourceAbs)
	if err != nil {
		NotFound(c, "source not found")
		return
	}
	if info.IsDir() && isSameOrChild(sourceAbs, destinationAbs) {
		BadRequest(c, "cannot move a directory into itself")
		return
	}
	if !info.IsDir() && !allowedExtension(filepath.Ext(destinationRel), h.Cfg.FilePickerAllowedExt) {
		BadRequest(c, "extension not allowed: "+filepath.Ext(destinationRel))
		return
	}
	if err := os.Rename(sourceAbs, destinationAbs); err != nil {
		Internal(c, err)
		return
	}

	var assets []models.FileAsset
	if err := h.DB.Where("path = ? OR path LIKE ?", sourceRel, sourceRel+"/%").Find(&assets).Error; err != nil {
		_ = os.Rename(destinationAbs, sourceAbs)
		Internal(c, err)
		return
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("path = ? OR path LIKE ?", destinationRel, destinationRel+"/%").Delete(&models.FileAsset{}).Error; err != nil {
			return err
		}
		for _, asset := range assets {
			newPath := destinationRel + strings.TrimPrefix(asset.Path, sourceRel)
			ext := strings.ToLower(filepath.Ext(newPath))
			if err := tx.Model(&asset).Updates(map[string]interface{}{
				"path": newPath, "name": filepath.Base(newPath), "extension": ext,
				"mime_type": mime.TypeByExtension(ext), "url": fileurl.LocalURI(newPath),
			}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		_ = os.Rename(destinationAbs, sourceAbs)
		Internal(c, err)
		return
	}
	OK(c, gin.H{"path": destinationRel})
}

func (h *FileHandler) DeleteEntry(c *gin.Context) {
	abs, rel, err := filePath(h.Cfg.FilePickerRoot, c.Query("path"))
	if err != nil || rel == "." {
		BadRequest(c, "invalid path")
		return
	}
	if _, err := os.Lstat(abs); err != nil {
		if os.IsNotExist(err) {
			NotFound(c, "path not found")
		} else {
			Internal(c, err)
		}
		return
	}
	if err := os.RemoveAll(abs); err != nil {
		Internal(c, err)
		return
	}
	rel = filepath.ToSlash(rel)
	if err := h.DB.Where("path = ? OR path LIKE ?", rel, rel+"/%").Delete(&models.FileAsset{}).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}
