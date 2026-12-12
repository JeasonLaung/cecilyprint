//go:build linux

package handlers

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func acquireBuildLock(ctx context.Context, path string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" {
		return func() {}, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("另一个构建或发布任务正在执行，请稍后重试: %w", err)
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
}

func acquirePublicationLock(path string) (func(), error) {
	return acquireBuildLock(context.Background(), path)
}
