package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jeason/starpleats/internal/models"
)

// The worker accepts only a version identifier. Source code, API origin and
// output paths belong to its deployed image, never to a browser request.
func workerBuild(ctx context.Context, socket, version, target string, writeLog func(string)) error {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", socket)
	}, ResponseHeaderTimeout: 30 * time.Second}
	defer transport.CloseIdleConnections()
	return workerBuildRequest(ctx, &http.Client{Transport: transport}, version, target, writeLog)
}

func workerBuildRequest(ctx context.Context, client *http.Client, version, target string, writeLog func(string)) error {
	body, _ := json.Marshal(map[string]string{"version": version, "target": target})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://site-builder/build", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("构建服务不可用: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("builder HTTP %d: %s", response.StatusCode, message)
	}
	decoder := json.NewDecoder(response.Body)
	for {
		var event struct {
			Log   string `json:"log"`
			Done  bool   `json:"done"`
			Error string `json:"error"`
		}
		if err := decoder.Decode(&event); err != nil {
			return fmt.Errorf("builder stream ended before completion: %w", err)
		}
		if event.Log != "" {
			writeLog(event.Log)
		}
		if event.Done {
			if event.Error != "" {
				return fmt.Errorf("builder: %s", event.Error)
			}
			return nil
		}
	}
}

func (h *BuildHandler) runWorkerBuild(ctx context.Context, rec models.BuildRecord, target, versionDir, deployDir string, writeLog func(string), markStatus func(string)) {
	output := filepath.Join(h.Cfg.BuildReleaseDir, ".output-"+rec.Version)
	defer os.RemoveAll(output)
	writeLog("building " + target + " with deployed image")
	if err := workerBuild(ctx, h.Cfg.BuildWorkerSocket, rec.Version, target, writeLog); err != nil {
		writeLog(target + " worker failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	if ctx.Err() != nil {
		return
	}
	search, err := h.preparePublicSearchArtifacts(target, output, writeLog)
	if err == nil {
		err = validateRelease(output, target)
	}
	if err == nil {
		err = copyDir(output, versionDir, nil)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(versionDir, ".release-target"), []byte(target), 0o644)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = publishRelease(versionDir, deployDir, target)
	}
	if err != nil {
		writeLog(target + " publication failed: " + err.Error())
		markStatus(StatusFailed)
		return
	}
	h.submitPublishedURLs(search, deployDir, writeLog)
	writeLog("build completed: " + rec.Version)
	markStatus(StatusDone)
}
