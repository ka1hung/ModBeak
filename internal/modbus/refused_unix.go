//go:build !windows

package modbus

import "syscall"

const errRefused = syscall.ECONNREFUSED
