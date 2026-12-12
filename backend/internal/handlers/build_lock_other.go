//go:build !linux

package handlers

import (
	"context"
	"fmt"
)

func acquireBuildLock(ctx context.Context, path string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path != "" {
		return nil, fmt.Errorf("shared build locks require Linux; use the Docker site builder")
	}
	return func() {}, nil
}

func acquirePublicationLock(_ string) (func(), error) { return func() {}, nil }
