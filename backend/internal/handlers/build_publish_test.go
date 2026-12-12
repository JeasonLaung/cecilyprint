package handlers

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func writeReleaseFile(t *testing.T, root, name, value string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPublishReleaseRejectsInvalidAndPreservesSite(t *testing.T) {
	root := t.TempDir()
	live, release := filepath.Join(root, "live"), filepath.Join(root, "release")
	writeReleaseFile(t, live, "index.html", "old")
	writeReleaseFile(t, release, "unrelated.txt", "incomplete")
	if err := publishRelease(release, live, TargetAdmin); err == nil {
		t.Fatal("accepted incomplete release")
	}
	data, err := os.ReadFile(filepath.Join(live, "index.html"))
	if err != nil || string(data) != "old" {
		t.Fatalf("old site changed: %q %v", data, err)
	}
	staging, err := filepath.Glob(filepath.Join(root, ".site-publish-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("staging leaked: %v %v", staging, err)
	}
}

func TestPublishReleaseInitial(t *testing.T) {
	root := t.TempDir()
	release, live := filepath.Join(root, "release"), filepath.Join(root, "live")
	writeReleaseFile(t, release, "index.html", "new")
	if err := publishRelease(release, live, TargetAdmin); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" {
		info, err := os.Stat(live)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Fatalf("web server cannot traverse release directory: %v %v", info, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(live, "index.html"))
	if err != nil || string(data) != "new" {
		t.Fatalf("wrong site: %q %v", data, err)
	}
}

func TestPublishReleaseRejectsIncompleteFrontend(t *testing.T) {
	root := t.TempDir()
	live, release := filepath.Join(root, "live"), filepath.Join(root, "release")
	writeReleaseFile(t, live, "index.html", "old")
	writeReleaseFile(t, release, "index.html", "new")
	writeReleaseFile(t, release, "en/index.html", "English home")
	if err := publishRelease(release, live, TargetFront); err == nil {
		t.Fatal("accepted frontend without search artifacts")
	}
	data, err := os.ReadFile(filepath.Join(live, "index.html"))
	if err != nil || string(data) != "old" {
		t.Fatalf("old site changed: %q %v", data, err)
	}
}

func TestPublishReleaseCopyFailurePreservesSite(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "live")
	writeReleaseFile(t, live, "index.html", "old")
	if err := publishRelease(filepath.Join(root, "missing"), live, TargetAdmin); err == nil {
		t.Fatal("accepted missing release")
	}
	data, err := os.ReadFile(filepath.Join(live, "index.html"))
	if err != nil || string(data) != "old" {
		t.Fatalf("old site changed: %q %v", data, err)
	}
}

func TestPublishReleaseReplacesSymlinkWithoutChangingArchive(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic directory exchange requires Linux")
	}
	root := t.TempDir()
	live, old, next := filepath.Join(root, "current"), filepath.Join(root, "old"), filepath.Join(root, "next")
	writeReleaseFile(t, old, "index.html", "old")
	writeReleaseFile(t, next, "index.html", "new")
	if err := os.Symlink(old, live); err != nil {
		t.Fatal(err)
	}
	if err := publishRelease(next, live, TargetAdmin); err != nil {
		t.Fatal(err)
	}
	for path, expected := range map[string]string{live: "new", old: "old", next: "new"} {
		data, err := os.ReadFile(filepath.Join(path, "index.html"))
		if err != nil || string(data) != expected {
			t.Fatalf("%s: %q %v", path, data, err)
		}
	}
}

func TestPublishReleaseAtomicAndRollback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic directory exchange requires Linux")
	}
	root := t.TempDir()
	live, first, second := filepath.Join(root, "live"), filepath.Join(root, "first"), filepath.Join(root, "second")
	writeReleaseFile(t, first, "index.html", "first")
	writeReleaseFile(t, first, "assets/old-hash.js", "old asset")
	writeReleaseFile(t, second, "index.html", "second")
	writeReleaseFile(t, second, "assets/new-hash.js", "new asset")
	if err := publishRelease(first, live, TargetAdmin); err != nil {
		t.Fatal(err)
	}
	var readers sync.WaitGroup
	stop := make(chan struct{})
	failures := make(chan error, 1)
	readers.Add(1)
	go func() {
		defer readers.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			data, err := os.ReadFile(filepath.Join(live, "index.html"))
			if err != nil {
				select {
				case failures <- err:
				default:
				}
				return
			}
			if string(data) != "first" && string(data) != "second" {
				t.Errorf("partial HTML: %q", data)
				return
			}
		}
	}()
	for i := 0; i < 30; i++ {
		version := first
		if i%2 == 0 {
			version = second
		}
		if err := publishRelease(version, live, TargetAdmin); err != nil {
			close(stop)
			readers.Wait()
			t.Fatal(err)
		}
	}
	close(stop)
	readers.Wait()
	select {
	case err := <-failures:
		t.Fatalf("site unavailable during publication: %v", err)
	default:
	}
	for _, name := range []string{"old-hash.js", "new-hash.js"} {
		if _, err := os.Stat(filepath.Join(live, "assets", name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublishReleaseUnsupportedPlatformPreservesSite(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("non-Linux safeguard")
	}
	root := t.TempDir()
	live, release := filepath.Join(root, "live"), filepath.Join(root, "release")
	writeReleaseFile(t, live, "index.html", "old")
	writeReleaseFile(t, release, "index.html", "new")
	if err := publishRelease(release, live, TargetAdmin); err == nil {
		t.Fatal("expected safe refusal")
	}
	data, err := os.ReadFile(filepath.Join(live, "index.html"))
	if err != nil || string(data) != "old" {
		t.Fatalf("old site changed: %q %v", data, err)
	}
}
