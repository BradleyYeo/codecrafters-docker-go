package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func setupRootFS(image string, src string) (string, error) {
	dir, err := os.MkdirTemp("", "chroot")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}

	if err := pullImage(image, dir); err != nil {
		return dir, fmt.Errorf("failed to pull image layers: %w", err)
	}

	dest := filepath.Join(dir, src)
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return dir, fmt.Errorf("failed to create app directories: %w", err)
		}
		srcBytes, err := os.ReadFile(src)
		if err == nil {
			if err := os.WriteFile(dest, srcBytes, 0755); err != nil {
				return dir, fmt.Errorf("failed to copy executable to rootfs: %w", err)
			}
		}
	}

	devDir := filepath.Join(dir, "dev")
	if err := os.MkdirAll(devDir, 0755); err != nil {
		return dir, fmt.Errorf("failed to create /dev directory: %w", err)
	}

	devNull := filepath.Join(devDir, "null")
	if _, err := os.Stat(devNull); os.IsNotExist(err) {
		if err := os.WriteFile(devNull, []byte{}, 0644); err != nil {
			return dir, fmt.Errorf("failed to create /dev/null: %w", err)
		}
	}

	return dir, nil
}
