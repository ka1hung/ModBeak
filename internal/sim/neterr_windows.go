package sim

import (
	"errors"
	"syscall"
)

func inUse(err error) bool  { return errors.Is(err, syscall.Errno(10048)) }
func denied(err error) bool { return errors.Is(err, syscall.Errno(10013)) }
