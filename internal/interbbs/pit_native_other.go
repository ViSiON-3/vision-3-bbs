//go:build !darwin && !linux

package interbbs

import (
	"context"
	"errors"
)

func (s *pitSession) launchNative(context.Context, int, int) error {
	return errors.New("native PIT hosting requires Linux or macOS")
}
