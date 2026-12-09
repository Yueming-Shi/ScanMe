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

const partPattern = "part-*-of-*.png"

type stagedPNG struct {
	temp string
	path string
}

func writePNGs(dir string, frames []protocol.Frame, size int, force bool) (resultErr error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	// Serialize encodes so two batches cannot publish different part names together.
	lock := filepath.Join(dir, ".scanme-encode.lock")
	if err := os.Mkdir(lock, 0755); err != nil {
		return fmt.Errorf("lock output directory %q: %w", dir, err)
	}
	defer os.Remove(lock)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read output directory: %w", err)
	}
	var oldParts []string
	for _, entry := range entries {
		match, _ := filepath.Match(partPattern, entry.Name())
		if !match {
			continue
		}
		if !force {
			return fmt.Errorf("output directory %q already contains part PNGs; use a fresh directory or --force", dir)
		}
		if !entry.Type().IsRegular() && entry.Type()&os.ModeSymlink == 0 {
			return fmt.Errorf("cannot replace part %q: expected a file", filepath.Join(dir, entry.Name()))
		}
		oldParts = append(oldParts, filepath.Join(dir, entry.Name()))
	}

	staged := make([]stagedPNG, 0, len(frames))
	backups := make([]stagedPNG, 0, len(oldParts))
	published := 0
	defer func() {
		for _, part := range staged[published:] {
			os.Remove(part.temp)
		}
		if resultErr == nil {
			for _, part := range backups {
				if err := os.Remove(part.temp); err != nil {
					resultErr = errors.Join(resultErr, fmt.Errorf("remove old part backup %q: %w", part.temp, err))
				}
			}
			return
		}
		for _, part := range staged[:published] {
			if err := os.Remove(part.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				resultErr = errors.Join(resultErr, fmt.Errorf("roll back new part %q: %w", part.path, err))
			}
		}
		for _, part := range backups {
			if err := publishPart(part); err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("restore old part from %q: %w", part.temp, err))
			}
		}
	}()
	for _, frame := range frames {
		name := fmt.Sprintf("part-%03d-of-%03d.png", int(frame.Index)+1, frame.Total)
		path := filepath.Join(dir, name)
		if err := checkPartPath(path, force); err != nil {
			return err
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
	for _, path := range oldParts {
		backup := filepath.Join(lock, filepath.Base(path))
		if err := os.Rename(path, backup); err != nil {
			return fmt.Errorf("move old part %q aside: %w", path, err)
		}
		backups = append(backups, stagedPNG{temp: backup, path: path})
	}
	for _, part := range staged {
		if err := publishPart(part); err != nil {
			return err
		}
		published++
	}
	return nil
}

func publishPart(part stagedPNG) error {
	if err := checkPartPath(part.path, false); err != nil {
		return err
	}
	if err := os.Rename(part.temp, part.path); err != nil {
		return fmt.Errorf("publish %q: %w", part.path, err)
	}
	return nil
}

func checkPartPath(path string, force bool) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect output part %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("output part %q is a symlink", path)
	}
	if !force || !info.Mode().IsRegular() {
		return fmt.Errorf("output part %q already exists", path)
	}
	return nil
}

func writeDecoded(path string, data []byte, inputs []os.FileInfo, force bool) error {
	mode, err := checkDecodeOutput(path, inputs, force)
	if err != nil {
		return err
	}
	file, err := createTempOutput(filepath.Dir(path), mode)
	if err != nil {
		return fmt.Errorf("stage %q: %w", path, err)
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	if force {
		if _, err := checkDecodeOutput(path, inputs, true); err != nil {
			return err
		}
		err = os.Rename(file.Name(), path)
	} else {
		// A hard link atomically publishes the complete file only if the name is free.
		err = os.Link(file.Name(), path)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("output file %q already exists; use --force to replace it", path)
		}
	}
	if err != nil {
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
