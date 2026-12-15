//go:build !linux && !darwin

package pty

import (
	"os"
	"syscall"
)

func openPTY() (*os.File, *os.File, error) {
	return nil, nil, errUnsupported
}

func resizefd(*os.File, int, int) error {
	return errUnsupported
}

func sysProcAttr() *syscall.SysProcAttr {
	return nil
}
