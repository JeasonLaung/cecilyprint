//go:build linux

package handlers

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func activateRelease(staging, destination string) error {
	// Keep current a symlink so the CLI builder can replace it with rename(2)
	// after an admin publication, and the admin can publish after a CLI release.
	next := staging + ".next"
	if err := os.Symlink(filepath.Base(staging), next); err != nil {
		return err
	}
	defer os.RemoveAll(next)
	if _, err := os.Lstat(destination); os.IsNotExist(err) {
		return os.Rename(next, destination)
	} else if err != nil {
		return err
	}
	// Exchange also migrates older installations whose current is a directory.
	return unix.Renameat2(unix.AT_FDCWD, next, unix.AT_FDCWD, destination, unix.RENAME_EXCHANGE)
}
