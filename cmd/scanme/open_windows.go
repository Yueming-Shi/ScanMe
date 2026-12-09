package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func openImage(path string, noFollow bool) (*os.File, error) {
	if !noFollow {
		return os.Open(path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if len(abs) >= 248 && !strings.HasPrefix(abs, `\\?\`) && !strings.HasPrefix(abs, `\\.\`) {
		if unc, ok := strings.CutPrefix(abs, `\\`); ok {
			abs = `\\?\UNC\` + unc
		} else {
			abs = `\\?\` + abs
		}
	}
	name, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}
