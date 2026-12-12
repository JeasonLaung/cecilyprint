package handlers

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Serialize publication and rollback, including the copy of previous assets.
var publicationMu sync.Mutex

func publishRelease(versionDir, deployDir, target string) error {
	publicationMu.Lock()
	defer publicationMu.Unlock()
	if deployDir == "" {
		return fmt.Errorf("deployment directory is required")
	}
	destination, err := filepath.Abs(deployDir)
	if err != nil {
		return err
	}
	if destination == filepath.Dir(destination) {
		return fmt.Errorf("cannot publish to a filesystem root")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	unlock, err := acquirePublicationLock(filepath.Join(filepath.Dir(destination), ".publish.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	staging, err := os.MkdirTemp(filepath.Dir(destination), ".site-publish-")
	if err != nil {
		return err
	}
	activated := false
	defer func() {
		if !activated {
			_ = os.RemoveAll(staging)
		}
	}()
	if err := os.Chmod(staging, 0o755); err != nil {
		return err
	}
	if err := copyDir(versionDir, staging, []string{"build.log", "upload.zip"}); err != nil {
		return fmt.Errorf("prepare publication: %w", err)
	}
	if err := validateRelease(staging, target); err != nil {
		return err
	}
	// Astro/Vite use content hashes here. Preserve missing old assets so cached
	// HTML remains usable; new files always win on matching paths.
	for _, directory := range []string{"_astro", "assets"} {
		if err := retainPublishedAssets(filepath.Join(destination, directory), filepath.Join(staging, directory)); err != nil {
			return err
		}
	}
	if err := activateRelease(staging, destination); err != nil {
		return fmt.Errorf("activate release (previous site preserved): %w", err)
	}
	activated = true
	return nil
}

func validateRelease(root, target string) error {
	// Both Astro and the admin application have a root entry point. A nonempty
	// entry prevents publishing an empty ZIP or a failed/partial build directory.
	info, err := os.Stat(filepath.Join(root, "index.html"))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("release must contain a nonempty index.html")
	}
	// An Astro release must also have its English entry and search artifacts.
	if target == TargetFront {
		for _, name := range []string{"en/index.html", "sitemap.xml", "robots.txt", "llms.txt"} {
			info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("release is missing required page or search artifact: %s", name)
			}
		}
	}
	return nil
}

func retainPublishedAssets(source, destination string) error {
	if _, err := os.Stat(source); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("static asset symlinks are not supported: %s", path)
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		return copyFile(path, target)
	})
}
