//go:build !linux && !darwin && !windows

package testutil

import (
	"errors"
	"time"
)

func began(int) (time.Time, error) { return time.Time{}, errors.ErrUnsupported }
