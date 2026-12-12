//go:build !linux

package handlers

import (
	"fmt"
	"os"
)

func activateRelease(staging, destination string) error {
	if _, err := os.Lstat(destination); os.IsNotExist(err) {
		return os.Rename(staging, destination)
	} else if err != nil {
		return err
	}
	// Never fall back to deleting or moving away the active directory. Production
	// runs on Linux; other hosts can build, but must use Linux for atomic updates.
	return fmt.Errorf("atomic replacement of an existing site requires Linux; use the Docker site builder on this host")
}
