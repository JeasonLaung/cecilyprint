// Package handlers — 构建发布：在线打包 / 上传 zip / 释放 / SSE 日志回显
//
// 业务流程：
//  1. 构建：在本机执行 npm install + npm run build → 把产物拷贝到 release 目录的 version 子目录 →
//     软链/拷贝到 DEPLOY_FRONTEND_DIR（或 DEPLOY_ADMIN_DIR）。
//  2. 上传：源码 zip 在隔离目录解压并构建，构建产物归档后释放；静态产物 zip 直接释放。
//  3. 日志：每个构建在 release 目录生成 <version>.log，前端通过 SSE 拉取。
//  4. 历史：BuildRecord 表展示版本列表，可回滚（重置 deploy 目录软链）。
package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jeason/starpleats/internal/config"
	"github.com/jeason/starpleats/internal/middleware"
	"github.com/jeason/starpleats/internal/models"
	"gorm.io/gorm"
)

// BuildHandler 处理 /api/build/*
type BuildHandler struct {
	DB              *gorm.DB
	Cfg             *config.Config
	Loc             *time.Location
	PagesHTTPClient *http.Client

	// 内存中的日志缓冲，按 version 索引；用于 SSE
	buffers   map[string]*logBuffer
	cancels   map[string]context.CancelFunc
	buffersMu sync.RWMutex
	startMu   sync.Mutex
}

type logBuffer struct {
	mu     sync.Mutex
	lines  []string
	closed bool
	cond   *sync.Cond
}

func newLogBuffer() *logBuffer {
	b := &logBuffer{}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *logBuffer) append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, line)
	b.cond.Broadcast()
}

func (b *logBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	b.cond.Broadcast()
}

func NewBuildHandler(db *gorm.DB, cfg *config.Config) *BuildHandler {
	loc, err := time.LoadLocation(cfg.BuildScheduleTimezone)
	if err != nil {
		loc = time.Local
	}
	return &BuildHandler{
		DB: db, Cfg: cfg, Loc: loc,
		buffers: map[string]*logBuffer{}, cancels: map[string]context.CancelFunc{},
	}
}

// ===== 类型枚举 =====
const (
	SourceBuild  = "build"
	SourceUpload = "upload"
	SourceTimer  = "scheduled"
	TargetFront  = "frontend"
	TargetAdmin  = "admin"

	StatusTriggered = "triggered"
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusDone      = "completed"
	StatusFailed    = "failed"
	StatusStopped   = "stopped"
	StatusRollback  = "rolled_back"
)

// ListBuilds GET /api/build/records?target=&status=&page=&size=
func (h *BuildHandler) ListBuilds(c *gin.Context) {
	page, size := Page(c)
	var list []models.BuildRecord
	var total int64
	tx := h.DB.Model(&models.BuildRecord{})
	if v := c.Query("status"); v != "" {
		tx = tx.Where("status = ?", v)
	}
	tx.Count(&total)
	if err := tx.Order("id desc").Offset((page - 1) * size).Limit(size).Find(&list).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, PageResult{List: list, Total: total, Page: page, Size: size})
}

// GetBuild GET /api/build/records/:id
func (h *BuildHandler) GetBuild(c *gin.Context) {
	id := c.Param("id")
	var rec models.BuildRecord
	if err := h.DB.First(&rec, id).Error; err != nil {
		NotFound(c, "record not found")
		return
	}
	OK(c, rec)
}

// DeleteBuild DELETE /api/build/records/:id
// 删除历史记录和日志文件，保留归档产物，避免影响已发布版本。
func (h *BuildHandler) DeleteBuild(c *gin.Context) {
	id := c.Param("id")
	var rec models.BuildRecord
	if err := h.DB.First(&rec, id).Error; err != nil {
		NotFound(c, "record not found")
		return
	}
	if rec.Status == StatusPending || rec.Status == StatusRunning {
		BadRequest(c, "running builds cannot be deleted")
		return
	}
	if rec.LogPath != "" {
		if err := os.Remove(rec.LogPath); err != nil && !os.IsNotExist(err) {
			Internal(c, err)
			return
		}
	}
	if err := h.DB.Delete(&rec).Error; err != nil {
		Internal(c, err)
		return
	}
	OK(c, gin.H{"deleted": true})
}

// buildReq 构建请求
type buildReq struct {
	Target string `json:"target"` // frontend / admin
}

// TriggerBuild POST /api/build/trigger
// 异步执行：返回 version 立即响应；日志通过 SSE 拉取
func (h *BuildHandler) TriggerBuild(c *gin.Context) {
	var req buildReq
	if err := c.ShouldBindJSON(&req); err != nil {
		BadRequest(c, err.Error())
		return
	}
	if req.Target != TargetFront && req.Target != TargetAdmin {
		BadRequest(c, "target must be frontend or admin")
		return
	}
	user := middleware.FromContext(c)
	rec, err := h.startBuild(req.Target, SourceBuild, req.Target, user.ID, user.Username)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}

	Created(c, rec)
}

// StopBuild POST /api/build/stop/:id
// 取消仍在执行的命令，并将任务标记为已停止。服务重启后遗留的活动记录也可终止。
func (h *BuildHandler) StopBuild(c *gin.Context) {
	var rec models.BuildRecord
	if err := h.DB.First(&rec, c.Param("id")).Error; err != nil {
		NotFound(c, "record not found")
		return
	}
	if rec.SourceType == SourcePagesHook {
		BadRequest(c, "云构建请在 Cloudflare Pages 中取消")
		return
	}
	if rec.Status != StatusPending && rec.Status != StatusRunning {
		BadRequest(c, "only pending or running builds can be stopped")
		return
	}

	now := time.Now().Unix()
	result := h.DB.Model(&rec).
		Where("status IN ?", []string{StatusPending, StatusRunning}).
		Updates(map[string]interface{}{
			"status": StatusStopped, "finished_at": now, "error": "stopped by operator",
		})
	if result.Error != nil {
		Internal(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		BadRequest(c, "build has already finished")
		return
	}
	h.cancelBuild(rec.Version)
	rec.Status = StatusStopped
	rec.FinishedAt = &now
	rec.Error = "stopped by operator"
	OK(c, rec)
}

func (h *BuildHandler) startBuild(target, sourceType, sourceRef string, operatorID uint, operator string) (models.BuildRecord, error) {
	h.startMu.Lock()
	defer h.startMu.Unlock()
	if h.hasActiveBuild() {
		return models.BuildRecord{}, fmt.Errorf("已有构建任务正在执行，请等待完成")
	}
	if target != TargetFront && target != TargetAdmin {
		return models.BuildRecord{}, fmt.Errorf("target must be frontend or admin")
	}
	publication, err := h.loadPublicationConfig()
	if err != nil {
		return models.BuildRecord{}, err
	}
	if target == TargetFront && publication.Mode == "cloudflare" {
		return h.triggerPagesHook(publication, operatorID, operator)
	}
	srcDir, distDir, deployDir, err := h.resolvePaths(target)
	if err != nil {
		return models.BuildRecord{}, err
	}
	if h.Cfg.BuildReleaseDir == "" {
		return models.BuildRecord{}, fmt.Errorf("BUILD_RELEASE_DIR 未配置")
	}
	version := time.Now().Format("20060102150405")
	versionDir := filepath.Join(h.Cfg.BuildReleaseDir, version)
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		return models.BuildRecord{}, err
	}
	logPath := filepath.Join(versionDir, "build.log")
	rec := models.BuildRecord{
		Version: version, SourceType: sourceType, SourceRef: sourceRef, Status: StatusPending,
		LogPath: logPath, ReleaseDir: versionDir, OperatorID: operatorID, Operator: operator,
		StartedAt: ptrInt64(time.Now().Unix()),
	}
	if err := h.DB.Create(&rec).Error; err != nil {
		return models.BuildRecord{}, err
	}
	buf := newLogBuffer()
	ctx, cancel := context.WithCancel(context.Background())
	h.setBuildRuntime(version, buf, cancel)
	go h.runBuild(ctx, rec, target, srcDir, distDir, deployDir, versionDir, logPath)
	return rec, nil
}

// UploadRelease POST /api/build/upload
// 接收 zip 上传 → 解压 → 源码包执行构建 / 产物包直接归档 → 释放到 deploy 目录
// 不需要 SSE 时可同步处理；这里仍走异步：返回 version，前端用 SSE 取日志
func (h *BuildHandler) UploadRelease(c *gin.Context) {
	publication, configErr := h.loadPublicationConfig()
	if configErr != nil {
		Internal(c, configErr)
		return
	}
	if c.DefaultPostForm("target", TargetFront) == TargetFront && publication.Mode == "cloudflare" {
		BadRequest(c, "Cloudflare 云构建请使用手动构建入口")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<20)
	target := c.DefaultPostForm("target", TargetFront)
	if target != TargetFront && target != TargetAdmin {
		BadRequest(c, "target must be frontend or admin")
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		BadRequest(c, "file required")
		return
	}
	if !strings.HasSuffix(strings.ToLower(file.Filename), ".zip") {
		BadRequest(c, "only zip files are supported")
		return
	}
	h.startMu.Lock()
	defer h.startMu.Unlock()
	if h.hasActiveBuild() {
		BadRequest(c, "已有构建任务正在执行，请等待完成")
		return
	}
	user := middleware.FromContext(c)
	version := time.Now().Format("20060102150405")
	releaseDir := h.Cfg.BuildReleaseDir
	if releaseDir == "" {
		BadRequest(c, "BUILD_RELEASE_DIR 未配置")
		return
	}
	versionDir := filepath.Join(releaseDir, version)
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		Internal(c, err)
		return
	}
	logPath := filepath.Join(versionDir, "build.log")
	rec := models.BuildRecord{
		Version:    version,
		SourceType: SourceUpload,
		SourceRef:  file.Filename,
		Status:     StatusPending,
		LogPath:    logPath,
		ReleaseDir: versionDir,
		OperatorID: user.ID,
		Operator:   user.Username,
		StartedAt:  ptrInt64(time.Now().Unix()),
	}
	if err := h.DB.Create(&rec).Error; err != nil {
		Internal(c, err)
		return
	}
	// 先把上传 zip 缓存到 version 目录
	zipPath := filepath.Join(versionDir, "upload.zip")
	if err := c.SaveUploadedFile(file, zipPath); err != nil {
		Internal(c, err)
		return
	}
	srcDir, distDir, deployDir, err := h.resolvePaths(target)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	buf := newLogBuffer()
	ctx, cancel := context.WithCancel(context.Background())
	h.setBuildRuntime(version, buf, cancel)
	go h.runUpload(ctx, rec, zipPath, target, srcDir, distDir, versionDir, deployDir, logPath)
	Created(c, rec)
}

// Rollback POST /api/build/rollback/:id
// 把对应版本重新释放到 deploy 目录
func (h *BuildHandler) Rollback(c *gin.Context) {
	id := c.Param("id")
	var rec models.BuildRecord
	if err := h.DB.First(&rec, id).Error; err != nil {
		NotFound(c, "record not found")
		return
	}
	if rec.Status != StatusDone {
		BadRequest(c, "only completed builds can rollback")
		return
	}
	// 找 deploy 目录：BuildReleaseDir 同级的 static 释放目标在 BuildRecord.ReleaseDir 字段
	if rec.ReleaseDir == "" {
		BadRequest(c, "release dir missing")
		return
	}
	// target 推断：从前一次构建日志或 SourceRef；这里简单按目录内容判定
	deployDir, err := h.lookupDeployDir(rec.ReleaseDir)
	if err != nil {
		BadRequest(c, err.Error())
		return
	}
	target := TargetFront
	publication, configErr := h.loadPublicationConfig()
	if configErr != nil {
		Internal(c, configErr)
		return
	}
	if deployDir == publication.AdminDir {
		target = TargetAdmin
	}
	if err := publishRelease(rec.ReleaseDir, deployDir, target); err != nil {
		Internal(c, err)
		return
	}
	now := time.Now().Unix()
	h.DB.Model(&rec).Updates(map[string]interface{}{
		"status":      StatusRollback,
		"finished_at": now,
	})
	OK(c, rec)
}

// SSE 日志：GET /api/build/logs/:version
// 服务端推送日志行直到缓冲关闭
func (h *BuildHandler) StreamLogs(c *gin.Context) {
	version := c.Param("version")
	buf := h.getBuffer(version)
	if buf == nil {
		// 已结束的构建：回放磁盘日志
		var rec models.BuildRecord
		if err := h.DB.Where("version = ?", version).First(&rec).Error; err != nil {
			NotFound(c, "version not found")
			return
		}
		if rec.SourceType == SourcePagesHook {
			h.streamPagesNotificationLogs(c, rec)
			return
		}
		c.Writer.Header().Set("Content-Type", "text/event-stream")
		c.Writer.Header().Set("Cache-Control", "no-cache")
		c.Writer.Header().Set("Connection", "keep-alive")
		flusher, _ := c.Writer.(http.Flusher)
		if rec.LogPath != "" {
			if data, err := os.ReadFile(rec.LogPath); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					_, _ = c.Writer.Write(sseData(line))
					if flusher != nil {
						flusher.Flush()
					}
				}
			}
		}
		_, _ = c.Writer.Write(sseEvent("end"))
		if flusher != nil {
			flusher.Flush()
		}
		return
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		Internal(c, fmt.Errorf("streaming unsupported"))
		return
	}
	ctx := c.Request.Context()
	go func() {
		<-ctx.Done()
	}()
	// 回放已有行，然后等待新行
	buf.mu.Lock()
	idx := 0
	for {
		// 把当前缓冲已有的行先发出去
		for idx < len(buf.lines) {
			line := buf.lines[idx]
			idx++
			buf.mu.Unlock()
			_, _ = c.Writer.Write(sseData(line))
			if flusher != nil {
				flusher.Flush()
			}
			buf.mu.Lock()
		}
		if buf.closed {
			buf.mu.Unlock()
			break
		}
		// 等待新行或关闭
		buf.cond.Wait()
	}
	_, _ = c.Writer.Write(sseEvent("end"))
	if flusher != nil {
		flusher.Flush()
	}
}

// ===== 内部：异步构建 / 上传执行 =====

func (h *BuildHandler) runBuild(ctx context.Context, rec models.BuildRecord, target, srcDir, distDir, deployDir, versionDir, logPath string) {
	buf := h.getBuffer(rec.Version)
	defer func() {
		buf.close()
		h.delBuildRuntime(rec.Version)
		now := time.Now().Unix()
		h.DB.Model(&rec).Where("status <> ?", StatusStopped).Updates(map[string]interface{}{"finished_at": now})
	}()
	writeLog := func(s string) {
		line := "[" + time.Now().Format("15:04:05") + "] " + s
		buf.append(line)
		_ = os.WriteFile(logPath, []byte(strings.Join(bufSnapshot(buf), "\n")), 0o644)
	}
	markStatus := func(s string) {
		h.DB.Model(&rec).Where("status <> ?", StatusStopped).Update("status", s)
	}
	checkStopped := func() bool {
		if ctx.Err() == nil {
			return false
		}
		writeLog("build stopped by operator")
		return true
	}

	markStatus(StatusRunning)
	writeLog(fmt.Sprintf("starting build target=%s src=%s", target, srcDir))
	unlock, err := acquireBuildLock(ctx, h.Cfg.BuildLockPath)
	if err != nil {
		writeLog("acquire build lock failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	defer unlock()
	if h.Cfg.BuildWorkerSocket != "" {
		h.runWorkerBuild(ctx, rec, target, versionDir, deployDir, writeLog, markStatus)
		return
	}

	// 检查 src 目录
	if fi, err := os.Stat(srcDir); err != nil || !fi.IsDir() {
		writeLog("source dir missing: " + srcDir)
		markStatus(StatusFailed)
		return
	}

	// 在独立临时目录构建，避免 npm ci 删除正在被 dev server 使用的 node_modules。
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		writeLog("resolve source dir failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	distAbs, err := filepath.Abs(distDir)
	if err != nil {
		writeLog("resolve dist dir failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	distRel, err := filepath.Rel(srcAbs, distAbs)
	if err != nil || distRel == "." || distRel == ".." || strings.HasPrefix(distRel, ".."+string(os.PathSeparator)) {
		writeLog("dist dir must be inside source dir")
		markStatus(StatusFailed)
		return
	}
	workDir, err := os.MkdirTemp(filepath.Dir(versionDir), ".build-"+rec.Version+"-")
	if err != nil {
		writeLog("create build workspace failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	defer os.RemoveAll(workDir)
	if err := copyDir(srcAbs, workDir, []string{"node_modules", ".git", filepath.Base(distAbs)}); err != nil {
		writeLog("copy source to build workspace failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	workDistDir := filepath.Join(workDir, distRel)
	writeLog("isolated build workspace ready")

	// 1) npm install
	npmPath := h.Cfg.NPMPath
	if npmPath == "" {
		npmPath = "npm"
	}
	npmEnv := npmRunEnv(nil, npmPath, h.Cfg.NodePath)
	if err := runCmdEnvContext(ctx, writeLog, workDir, npmEnv, npmPath, "ci"); err != nil {
		if checkStopped() {
			return
		}
		writeLog("npm ci failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	// 2) npm run build。公开站点构建参数从后台配置读取，并固定进本次静态产物。
	buildEnv, err := h.buildEnv(target)
	if err != nil {
		writeLog("load build settings failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if target == TargetFront {
		writeLog("public SEO/GEO build settings loaded")
	}
	if err := runCmdEnvContext(ctx, writeLog, workDir, npmRunEnv(buildEnv, npmPath, h.Cfg.NodePath), npmPath, "run", "build"); err != nil {
		if checkStopped() {
			return
		}
		writeLog("npm run build failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if checkStopped() {
		return
	}
	searchPublication, err := h.preparePublicSearchArtifacts(target, workDistDir, writeLog)
	if err != nil {
		writeLog("prepare search verification files failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	// 3) 拷贝产物到 versionDir
	// 注意：版本目录里不放 log 文件
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		writeLog("mkdir version dir failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if err := copyDir(workDistDir, versionDir, []string{"build.log"}); err != nil {
		writeLog("copy dist failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if checkStopped() {
		return
	}
	// Validate a complete release before switching the live directory.
	if err := os.WriteFile(filepath.Join(versionDir, ".release-target"), []byte(target), 0o644); err != nil {
		writeLog("record release target failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if err := publishRelease(versionDir, deployDir, target); err != nil {
		writeLog("copy to deploy failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	h.submitPublishedURLs(searchPublication, deployDir, writeLog)
	writeLog("build completed: " + rec.Version)
	markStatus(StatusDone)
}

func (h *BuildHandler) runUpload(ctx context.Context, rec models.BuildRecord, zipPath, target, srcDir, distDir, versionDir, deployDir, logPath string) {
	buf := h.getBuffer(rec.Version)
	defer func() {
		buf.close()
		h.delBuildRuntime(rec.Version)
		now := time.Now().Unix()
		h.DB.Model(&rec).Where("status <> ?", StatusStopped).Updates(map[string]interface{}{"finished_at": now})
	}()
	writeLog := func(s string) {
		line := "[" + time.Now().Format("15:04:05") + "] " + s
		buf.append(line)
		_ = os.WriteFile(logPath, []byte(strings.Join(bufSnapshot(buf), "\n")), 0o644)
	}
	markStatus := func(s string) {
		h.DB.Model(&rec).Where("status <> ?", StatusStopped).Update("status", s)
	}
	checkStopped := func() bool {
		if ctx.Err() == nil {
			return false
		}
		writeLog("build stopped by operator")
		return true
	}
	markStatus(StatusRunning)
	writeLog("unpacking upload: " + zipPath)
	workDir, err := os.MkdirTemp(filepath.Dir(versionDir), ".upload-"+rec.Version+"-")
	if err != nil {
		writeLog("create upload workspace failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	defer os.RemoveAll(workDir)
	if err := unzipToDir(zipPath, workDir); err != nil {
		writeLog("unzip failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}

	artifactDir := workDir
	if _, err := os.Stat(filepath.Join(workDir, "package.json")); err == nil {
		distRel, err := relativeDistPath(srcDir, distDir)
		if err != nil {
			writeLog("resolve build output failed: " + err.Error())
			markStatus(StatusFailed)
			return
		}
		npmPath := h.Cfg.NPMPath
		if npmPath == "" {
			npmPath = "npm"
		}
		writeLog("source package detected, building target=" + target)
		npmEnv := npmRunEnv(nil, npmPath, h.Cfg.NodePath)
		if err := runCmdEnvContext(ctx, writeLog, workDir, npmEnv, npmPath, "ci"); err != nil {
			if checkStopped() {
				return
			}
			writeLog("npm ci failed: " + err.Error())
			markStatus(StatusFailed)
			return
		}
		buildEnv, err := h.buildEnv(target)
		if err != nil {
			writeLog("load build settings failed: " + err.Error())
			markStatus(StatusFailed)
			return
		}
		if target == TargetFront {
			writeLog("public SEO/GEO build settings loaded")
		}
		if err := runCmdEnvContext(ctx, writeLog, workDir, npmRunEnv(buildEnv, npmPath, h.Cfg.NodePath), npmPath, "run", "build"); err != nil {
			if checkStopped() {
				return
			}
			writeLog("npm run build failed: " + err.Error())
			markStatus(StatusFailed)
			return
		}
		artifactDir = filepath.Join(workDir, distRel)
		if fi, err := os.Stat(artifactDir); err != nil || !fi.IsDir() {
			writeLog("build output missing: " + artifactDir)
			markStatus(StatusFailed)
			return
		}
		writeLog("build completed, archiving artifacts")
	} else if !os.IsNotExist(err) {
		writeLog("inspect upload failed: " + err.Error())
		markStatus(StatusFailed)
		return
	} else {
		writeLog("prebuilt package detected")
	}
	if checkStopped() {
		return
	}
	searchPublication, err := h.preparePublicSearchArtifacts(target, artifactDir, writeLog)
	if err != nil {
		writeLog("prepare search verification files failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}

	if err := copyDir(artifactDir, versionDir, []string{"build.log", "upload.zip"}); err != nil {
		writeLog("archive artifacts failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if checkStopped() {
		return
	}
	writeLog("artifacts ready, releasing to " + deployDir)
	if err := os.WriteFile(filepath.Join(versionDir, ".release-target"), []byte(target), 0o644); err != nil {
		writeLog("record release target failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if err := publishRelease(versionDir, deployDir, target); err != nil {
		writeLog("copy to deploy failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	h.submitPublishedURLs(searchPublication, deployDir, writeLog)
	writeLog("upload build and release completed: " + rec.Version)
	markStatus(StatusDone)
}

// ===== 工具 =====

func (h *BuildHandler) setBuildRuntime(version string, b *logBuffer, cancel context.CancelFunc) {
	h.buffersMu.Lock()
	defer h.buffersMu.Unlock()
	h.buffers[version] = b
	h.cancels[version] = cancel
}
func (h *BuildHandler) getBuffer(version string) *logBuffer {
	h.buffersMu.RLock()
	defer h.buffersMu.RUnlock()
	return h.buffers[version]
}
func (h *BuildHandler) delBuildRuntime(version string) {
	h.buffersMu.Lock()
	defer h.buffersMu.Unlock()
	delete(h.buffers, version)
	delete(h.cancels, version)
}

func (h *BuildHandler) cancelBuild(version string) {
	h.buffersMu.RLock()
	cancel := h.cancels[version]
	h.buffersMu.RUnlock()
	if cancel != nil {
		cancel()
	}
}

func (h *BuildHandler) hasActiveBuild() bool {
	h.buffersMu.RLock()
	defer h.buffersMu.RUnlock()
	return len(h.buffers) > 0
}

// bufSnapshot 返回当前缓冲行的副本（不加锁，由调用者持锁）
func bufSnapshot(b *logBuffer) []string {
	cp := make([]string, len(b.lines))
	copy(cp, b.lines)
	return cp
}

// resolvePaths 根据 target 返回 (srcDir, distDir, deployDir)
func (h *BuildHandler) resolvePaths(target string) (string, string, string, error) {
	switch target {
	case TargetFront:
		src := h.Cfg.BuildFrontendDir
		dist := h.Cfg.BuildAstroDist
		publication, err := h.loadPublicationConfig()
		if err != nil {
			return "", "", "", err
		}
		deploy := publication.FrontendDir
		if src == "" || dist == "" || deploy == "" {
			return "", "", "", fmt.Errorf("frontend 路径未完整配置")
		}
		return src, dist, deploy, nil
	case TargetAdmin:
		src := h.Cfg.BuildAdminDir
		dist := h.Cfg.BuildAdminDist
		publication, err := h.loadPublicationConfig()
		if err != nil {
			return "", "", "", err
		}
		deploy := publication.AdminDir
		if src == "" || dist == "" || deploy == "" {
			return "", "", "", fmt.Errorf("admin 路径未完整配置")
		}
		return src, dist, deploy, nil
	}
	return "", "", "", fmt.Errorf("unknown target: %s", target)
}

// relativeDistPath returns the configured build output relative to its source root.
func relativeDistPath(srcDir, distDir string) (string, error) {
	srcAbs, err := filepath.Abs(srcDir)
	if err != nil {
		return "", err
	}
	distAbs, err := filepath.Abs(distDir)
	if err != nil {
		return "", err
	}
	distRel, err := filepath.Rel(srcAbs, distAbs)
	if err != nil || distRel == "." || distRel == ".." || strings.HasPrefix(distRel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("dist dir must be inside source dir")
	}
	return distRel, nil
}

// lookupDeployDir 根据版本目录内容推断目标 deploy 目录
// 通过查找 BuildRecord 的 source_type 与目录里是否有 admin 子目录判定
func (h *BuildHandler) lookupDeployDir(versionDir string) (string, error) {
	publication, err := h.loadPublicationConfig()
	if err != nil {
		return "", err
	}
	if data, err := os.ReadFile(filepath.Join(versionDir, ".release-target")); err == nil {
		switch string(data) {
		case TargetFront:
			return publication.FrontendDir, nil
		case TargetAdmin:
			return publication.AdminDir, nil
		default:
			return "", fmt.Errorf("invalid release target")
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if info, err := os.Stat(filepath.Join(versionDir, "assets")); err == nil && info.IsDir() {
		if _, err := os.Stat(filepath.Join(versionDir, "en", "index.html")); os.IsNotExist(err) {
			return publication.AdminDir, nil
		}
	}
	// 简化：版本目录里有 index.html 即 frontend；有 admin/ 即 admin
	entries, err := os.ReadDir(versionDir)
	if err != nil {
		return "", err
	}
	hasAdmin := false
	for _, e := range entries {
		if e.IsDir() && e.Name() == "admin" {
			hasAdmin = true
		}
		if e.Name() == "index.html" && !e.IsDir() {
			return publication.FrontendDir, nil
		}
	}
	if hasAdmin {
		return publication.AdminDir, nil
	}
	return "", fmt.Errorf("cannot infer deploy dir from %s", versionDir)
}

func ptrInt64(v int64) *int64 { return &v }

var indexNowKeyPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,128}$`)

const indexNowEndpoint = "https://api.indexnow.org/indexnow"

type publicSearchPublication struct {
	SiteURL                 string
	IndexNowKey             string
	IndexNowEnabled         bool
	IndexNowAutoPush        bool
	IndexNowLastSubmittedAt time.Time
}

// buildEnv exposes only public values needed while generating the static site.
// Reporting property IDs and OAuth credentials always stay on the backend.
func (h *BuildHandler) buildEnv(target string) ([]string, error) {
	if target != TargetFront {
		return nil, nil
	}
	keys := []string{"seo.site_url"}
	var rows []models.SEOSetting
	if err := h.DB.Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = strings.TrimSpace(row.Value)
	}
	return publicBuildEnv(values, h.Cfg.BuildAPIBase), nil
}

func publicBuildEnv(values map[string]string, buildAPIBase string) []string {
	env := []string{
		"BUILD_API_BASE=" + strings.TrimRight(buildAPIBase, "/"),
	}
	if siteURL := publicSiteURL(values["seo.site_url"]); siteURL != "" {
		env = append(env, "PUBLIC_SITE_URL="+siteURL)
	}
	return env
}

func publicSiteURL(value string) string {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "example.com" || strings.HasSuffix(host, ".example.com") {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func (h *BuildHandler) preparePublicSearchArtifacts(target, artifactDir string, writeLog func(string)) (*publicSearchPublication, error) {
	if target != TargetFront {
		return nil, nil
	}
	if err := removeManagedVerificationFiles(artifactDir); err != nil {
		return nil, err
	}
	keys := []string{
		"seo.site_url", "seo.indexnow_enabled", "seo.indexnow_auto_submit", "seo.indexnow_key", "seo.indexnow_last_submitted_at",
		"bing.verification_enabled", "bing.site_auth_xml",
	}
	var rows []models.SEOSetting
	if err := h.DB.Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = strings.TrimSpace(row.Value)
	}

	publication := &publicSearchPublication{
		SiteURL:                 publicSiteURL(values["seo.site_url"]),
		IndexNowKey:             values["seo.indexnow_key"],
		IndexNowEnabled:         strings.EqualFold(values["seo.indexnow_enabled"], "true"),
		IndexNowAutoPush:        strings.EqualFold(values["seo.indexnow_auto_submit"], "true"),
		IndexNowLastSubmittedAt: parseIndexNowSubmissionTime(values["seo.indexnow_last_submitted_at"]),
	}
	if publication.IndexNowEnabled {
		if publication.SiteURL == "" {
			return nil, fmt.Errorf("IndexNow requires a valid public site URL")
		}
		if !indexNowKeyPattern.MatchString(publication.IndexNowKey) {
			return nil, fmt.Errorf("IndexNow key must contain 8-128 letters, numbers, or dashes")
		}
		keyPath := filepath.Join(artifactDir, publication.IndexNowKey+".txt")
		if err := os.WriteFile(keyPath, []byte(publication.IndexNowKey), 0o644); err != nil {
			return nil, err
		}
		writeLog("IndexNow verification file generated: /" + publication.IndexNowKey + ".txt")
	}

	if strings.EqualFold(values["bing.verification_enabled"], "true") {
		bingXML := strings.TrimSpace(strings.TrimPrefix(values["bing.site_auth_xml"], "\ufeff"))
		if err := validateBingSiteAuthXML(bingXML); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(artifactDir, "BingSiteAuth.xml"), []byte(bingXML+"\n"), 0o644); err != nil {
			return nil, err
		}
		writeLog("Bing verification file generated: /BingSiteAuth.xml")
	}
	return publication, nil
}

func removeManagedVerificationFiles(artifactDir string) error {
	if err := os.Remove(filepath.Join(artifactDir, "BingSiteAuth.xml")); err != nil && !os.IsNotExist(err) {
		return err
	}
	entries, err := os.ReadDir(artifactDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".txt") {
			continue
		}
		key := strings.TrimSuffix(name, filepath.Ext(name))
		if !indexNowKeyPattern.MatchString(key) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > 1024 {
			continue
		}
		path := filepath.Join(artifactDir, name)
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(content)) == key {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateBingSiteAuthXML(value string) error {
	if value == "" || len(value) > 64<<10 {
		return fmt.Errorf("BingSiteAuth.xml is empty or too large")
	}
	var document struct {
		XMLName xml.Name
		Users   []string `xml:"user"`
	}
	decoder := xml.NewDecoder(strings.NewReader(value))
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("invalid BingSiteAuth.xml: %w", err)
	}
	if document.XMLName.Local != "users" || len(document.Users) == 0 {
		return fmt.Errorf("BingSiteAuth.xml must contain users/user verification data")
	}
	for _, user := range document.Users {
		if strings.TrimSpace(user) == "" {
			return fmt.Errorf("BingSiteAuth.xml contains an empty verification code")
		}
	}
	return nil
}

func (h *BuildHandler) submitPublishedURLs(publication *publicSearchPublication, deployDir string, writeLog func(string)) {
	if publication == nil || !publication.IndexNowEnabled || !publication.IndexNowAutoPush {
		return
	}
	urls, err := collectIndexNowURLsSince(deployDir, publication.SiteURL, publication.IndexNowLastSubmittedAt)
	if err != nil {
		writeLog("IndexNow URL collection failed: " + err.Error())
		return
	}
	if len(urls) == 0 {
		writeLog("IndexNow submission skipped: no sitemap URLs changed since the last successful submission")
		return
	}
	client := &http.Client{Timeout: 15 * time.Second}
	status, err := postIndexNow(client, indexNowEndpoint, publication, urls)
	if err != nil {
		writeLog("IndexNow submission failed: " + err.Error())
		return
	}
	if _, err := recordIndexNowSubmission(h.DB, time.Now().UTC()); err != nil {
		writeLog("IndexNow submission succeeded, but recording the submission time failed: " + err.Error())
		return
	}
	writeLog(fmt.Sprintf("IndexNow submitted %d URLs (HTTP %d)", len(urls), status))
}

func collectIndexNowURLs(root, siteURL string) ([]string, error) {
	return collectIndexNowURLsSince(root, siteURL, time.Time{})
}

func collectIndexNowURLsSince(root, siteURL string, since time.Time) ([]string, error) {
	base, err := url.Parse(siteURL)
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("invalid public site URL")
	}
	seen := map[string]struct{}{}
	urls := make([]string, 0, 256)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		name := strings.ToLower(entry.Name())
		if entry.IsDir() || !strings.HasPrefix(name, "sitemap") || !strings.HasSuffix(name, ".xml") {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		decoder := xml.NewDecoder(io.LimitReader(file, 16<<20))
		for len(urls) < 10000 {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("parse %s: %w", entry.Name(), err)
			}
			start, ok := token.(xml.StartElement)
			if !ok || start.Name.Local != "url" {
				continue
			}
			var sitemapURL struct {
				Loc     string `xml:"loc"`
				Lastmod string `xml:"lastmod"`
			}
			if err := decoder.DecodeElement(&sitemapURL, &start); err != nil {
				return err
			}
			location := strings.TrimSpace(sitemapURL.Loc)
			parsed, err := url.Parse(location)
			if err != nil || !strings.EqualFold(parsed.Host, base.Host) || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				continue
			}
			if lastmod, ok := parseSitemapLastmod(sitemapURL.Lastmod); !since.IsZero() && ok && !lastmod.After(since) {
				continue
			}
			if _, exists := seen[location]; exists {
				continue
			}
			seen[location] = struct{}{}
			urls = append(urls, location)
		}
		return nil
	})
	return urls, err
}

func parseSitemapLastmod(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func parseIndexNowSubmissionTime(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339, strings.TrimSpace(value))
	return parsed
}

func recordIndexNowSubmission(db *gorm.DB, submittedAt time.Time) (string, error) {
	value := submittedAt.UTC().Format(time.RFC3339)
	setting := models.SEOSetting{Key: "seo.indexnow_last_submitted_at"}
	err := db.Where("`key` = ?", setting.Key).Assign(map[string]interface{}{
		"value": value, "group_name": "indexnow", "is_secret": false,
	}).FirstOrCreate(&setting).Error
	return value, err
}

type indexNowHTTPResponse struct {
	Status  int
	Headers http.Header
	Body    string
}

func postIndexNow(client *http.Client, endpoint string, publication *publicSearchPublication, urls []string) (int, error) {
	result, err := postIndexNowDetailed(client, endpoint, publication, urls)
	return result.Status, err
}

func postIndexNowDetailed(client *http.Client, endpoint string, publication *publicSearchPublication, urls []string) (indexNowHTTPResponse, error) {
	base, err := url.Parse(publication.SiteURL)
	if err != nil || base.Host == "" {
		return indexNowHTTPResponse{}, fmt.Errorf("invalid public site URL")
	}
	payload := struct {
		Host        string   `json:"host"`
		Key         string   `json:"key"`
		KeyLocation string   `json:"keyLocation"`
		URLList     []string `json:"urlList"`
	}{
		Host: base.Host, Key: publication.IndexNowKey,
		KeyLocation: strings.TrimRight(publication.SiteURL, "/") + "/" + publication.IndexNowKey + ".txt",
		URLList:     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return indexNowHTTPResponse{}, err
	}
	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return indexNowHTTPResponse{}, err
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	response, err := client.Do(request)
	if err != nil {
		return indexNowHTTPResponse{}, err
	}
	defer response.Body.Close()
	responseBody, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	result := indexNowHTTPResponse{Status: response.StatusCode, Headers: response.Header.Clone(), Body: string(responseBody)}
	if readErr != nil {
		return result, fmt.Errorf("read IndexNow response: %w", readErr)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAccepted {
		detail := strings.TrimSpace(result.Body)
		if detail == "" {
			detail = indexNowStatusDetail(response.StatusCode)
		}
		return result, fmt.Errorf("HTTP %d：%s", response.StatusCode, detail)
	}
	return result, nil
}

func indexNowStatusDetail(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "请求格式或 URL 列表无效"
	case http.StatusForbidden:
		return "IndexNow 无法验证 Key，请确认网站根目录的 Key 文件可公开访问且内容正确"
	case http.StatusUnprocessableEntity:
		return "提交的 URL 与站点 Host 不匹配，或 Key 校验失败"
	case http.StatusTooManyRequests:
		return "提交过于频繁，请稍后重试"
	default:
		return "IndexNow 服务拒绝了本次提交"
	}
}

// runCmd 在 workDir 下执行命令，逐行把输出写入 writeLog
func runCmd(writeLog func(string), workDir, name string, args ...string) error {
	return runCmdEnv(writeLog, workDir, nil, name, args...)
}

// npmRunEnv makes configured Node/npm locations available to npm's
// `#!/usr/bin/env node` launcher, including under restricted service PATHs.
func npmRunEnv(extraEnv []string, npmPath, nodePath string) []string {
	dirs := make([]string, 0, 2)
	for _, toolPath := range []string{nodePath, npmPath} {
		if resolved, err := exec.LookPath(toolPath); err == nil {
			toolPath = resolved
		}
		if !filepath.IsAbs(toolPath) && !strings.ContainsRune(toolPath, os.PathSeparator) {
			continue
		}
		dir := filepath.Dir(toolPath)
		if dir != "." && !containsString(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return extraEnv
	}
	pathValue := strings.Join(dirs, string(os.PathListSeparator))
	if currentPath := os.Getenv("PATH"); currentPath != "" {
		pathValue += string(os.PathListSeparator) + currentPath
	}
	return append(append([]string{}, extraEnv...), "PATH="+pathValue)
}

func runCmdEnv(writeLog func(string), workDir string, extraEnv []string, name string, args ...string) error {
	return runCmdEnvContext(context.Background(), writeLog, workDir, extraEnv, name, args...)
}

func runCmdEnvContext(ctx context.Context, writeLog func(string), workDir string, extraEnv []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	configureCommandCancellation(cmd)
	cmd.Dir = workDir
	if len(extraEnv) > 0 {
		cmd.Env = mergeEnv(os.Environ(), extraEnv)
	}
	// 合并 stdout + stderr
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		return err
	}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		leftover := []byte{}
		for {
			n, err := pr.Read(buf)
			if n > 0 {
				leftover = append(leftover, buf[:n]...)
				for {
					idx := bytes.IndexByte(leftover, '\n')
					if idx < 0 {
						break
					}
					writeLog(strings.TrimRight(string(leftover[:idx]), "\r"))
					leftover = leftover[idx+1:]
				}
			}
			if err != nil {
				if len(leftover) > 0 {
					writeLog(strings.TrimRight(string(leftover), "\r"))
				}
				break
			}
		}
	}()
	err := cmd.Wait()
	_ = pw.Close()
	<-readDone
	return err
}

func mergeEnv(base, overrides []string) []string {
	result := append([]string{}, base...)
	indexes := make(map[string]int, len(result))
	for i, item := range result {
		if key, _, ok := strings.Cut(item, "="); ok {
			indexes[key] = i
		}
	}
	for _, item := range overrides {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if i, exists := indexes[key]; exists {
			result[i] = item
			continue
		}
		indexes[key] = len(result)
		result = append(result, item)
	}
	return result
}

func containsString(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

// copyDir 把 src 内容拷贝到 dst（dst 必须存在），skip 文件名匹配 skip 的文件
func copyDir(src, dst string, skip []string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "." {
			return nil
		}
		// 跳过 log/zip 等文件
		for _, s := range skip {
			if filepath.Base(path) == s {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// unzipToDir 把 zip 解压到 dir
func unzipToDir(zipPath, dir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		path := filepath.Join(dir, f.Name)
		// 防止 zip slip
		if !strings.HasPrefix(filepath.Clean(path), filepath.Clean(dir)+string(os.PathSeparator)) && filepath.Clean(path) != filepath.Clean(dir) {
			return fmt.Errorf("zip slip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			out.Close()
			return err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return err
		}
		out.Close()
		rc.Close()
	}
	return nil
}

func sseData(s string) []byte {
	var b strings.Builder
	b.WriteString("data: ")
	// 转义换行
	for _, r := range s {
		if r == '\n' {
			b.WriteString("\ndata: ")
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteString("\n\n")
	return []byte(b.String())
}

func sseEvent(name string) []byte {
	return []byte("event: " + name + "\n\n")
}

// 占位：避免 import 报错
var (
	_ = context.Background
	_ = json.Marshal
	_ = strconv.Atoi
	_ = strings.TrimSpace
)
