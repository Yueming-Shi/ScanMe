package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Yueming-Shi/ScanMe/internal/protocol"
	"github.com/Yueming-Shi/ScanMe/internal/qr"
)

type stagedPNG struct {
	temp string
	path string
}

var renamePNG = os.Rename

func writePNGs(dir string, frames []protocol.Frame, size int, force bool) (err error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	resolved, err := resolveDirectory(dir)
	if err != nil {
		return fmt.Errorf("resolve output directory %q: %w", dir, err)
	}
	dir = resolved

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read output directory: %w", err)
	}
	var oldParts []string
	for _, entry := range entries {
		if !isPartFile(entry) {
			continue
		}
		if !force {
			return fmt.Errorf("output directory %q already contains part PNGs; use a fresh directory or --force", dir)
		}
		oldParts = append(oldParts, filepath.Join(dir, entry.Name()))
	}

	staged := make([]stagedPNG, 0, len(frames))
	backups := make([]string, 0, len(oldParts))
	published := 0
	defer func() {
		if err != nil {
			for _, part := range staged[:published] {
				if removeErr := os.Remove(part.path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					err = errors.Join(err, fmt.Errorf("remove published part %q: %w", part.path, removeErr))
				}
			}
			for i, backup := range backups {
				if restoreErr := renamePNG(backup, oldParts[i]); restoreErr != nil {
					err = errors.Join(err, fmt.Errorf("restore old part %q from %q: %w", oldParts[i], backup, restoreErr))
				}
			}
		} else {
			for _, backup := range backups {
				if removeErr := os.Remove(backup); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					err = errors.Join(err, fmt.Errorf("remove backup %q: %w", backup, removeErr))
				}
			}
		}
		for _, part := range staged[published:] {
			if removeErr := os.Remove(part.temp); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("remove staged part %q: %w", part.temp, removeErr))
			}
		}
	}()
	for _, frame := range frames {
		name := fmt.Sprintf("part-%03d-of-%03d.png", int(frame.Index)+1, frame.Total)
		path := filepath.Join(dir, name)
		// Only existing regular parts can be replaced.
		if info, err := os.Lstat(path); err == nil {
			if !force || !info.Mode().IsRegular() {
				return fmt.Errorf("output part %q already exists", path)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect output part %q: %w", path, err)
		}
		content, err := protocol.Marshal(frame)
		if err != nil {
			return err
		}
		file, err := createTempOutput(dir, 0666)
		if err != nil {
			return fmt.Errorf("stage %q: %w", path, err)
		}
		staged = append(staged, stagedPNG{temp: file.Name(), path: path})
		writeErr := qr.Write(file, content, size)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return fmt.Errorf("write %q: %w", path, err)
		}
	}
	for nextBackup := 0; len(backups) < len(oldParts); nextBackup++ {
		backup := filepath.Join(dir, fmt.Sprintf(".scanme-bak-%d", nextBackup))
		if _, err := os.Lstat(backup); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect backup path %q: %w", backup, err)
		}
		path := oldParts[len(backups)]
		if err := renamePNG(path, backup); err != nil {
			return fmt.Errorf("back up old part %q: %w", path, err)
		}
		backups = append(backups, backup)
	}
	for _, part := range staged {
		if err := renamePNG(part.temp, part.path); err != nil {
			return fmt.Errorf("publish %q: %w", part.path, err)
		}
		published++
	}
	return nil
}

func writeDecoded(path string, data []byte, inputs []os.FileInfo, force bool) error {
	dir, name := filepath.Split(path)
	if name == "" {
		return fmt.Errorf("output %q must name a file", path)
	}
	if dir == "" {
		dir = "."
	}
	dir, err := resolveDirectory(dir)
	if err != nil {
		return fmt.Errorf("resolve output directory for %q: %w", path, err)
	}
	path = filepath.Join(dir, name)
	mode, err := checkDecodeOutput(path, inputs, force)
	if err != nil {
		return err
	}
	file, err := createTempOutput(dir, mode)
	if err != nil {
		return fmt.Errorf("stage %q: %w", path, err)
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("publish %q: %w", path, err)
	}
	return nil
}

func checkDecodeOutput(path string, inputs []os.FileInfo, force bool) (os.FileMode, error) {
	const defaultMode os.FileMode = 0644
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultMode, nil
	}
	if err != nil {
		return 0, fmt.Errorf("inspect output %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return 0, fmt.Errorf("inspect output %q: %w", path, err)
		}
	}
	mode := defaultMode
	if info != nil {
		if !info.Mode().IsRegular() {
			return 0, fmt.Errorf("output %q is not a regular file", path)
		}
		for _, input := range inputs {
			if os.SameFile(info, input) {
				return 0, fmt.Errorf("output %q is the same file as an input image", path)
			}
		}
		mode = info.Mode().Perm()
	}
	if !force {
		return 0, fmt.Errorf("output file %q already exists; use --force to replace it", path)
	}
	return mode, nil
}

func createTempOutput(dir string, mode os.FileMode) (*os.File, error) {
	// Use the normal creation mode and umask for the published file.
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	name := filepath.Join(dir, fmt.Sprintf(".scanme-%x.tmp", random))
	return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}
