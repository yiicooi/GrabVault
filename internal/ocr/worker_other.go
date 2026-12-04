//go:build !windows

package ocr

import (
	"context"
	"os/exec"
)

func workerCommand(ctx context.Context, path string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, path, args...)
}
