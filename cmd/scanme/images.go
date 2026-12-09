package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yueming-Shi/ScanMe/internal/qr"
)

const maxImageFiles = 70000

type imagePath struct {
	path     string
	info     os.FileInfo
	noFollow bool
}

func imagePaths(args []string) ([]imagePath, error) {
	var paths []imagePath
	for _, arg := range args {
		path := arg
		// A trailing separator would make Lstat follow a directory symlink.
		rootLen := len(filepath.VolumeName(path)) + 1
		for len(path) > rootLen && os.IsPathSeparator(path[len(path)-1]) {
			path = path[:len(path)-1]
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("unreadable image or directory %q: %w", arg, err)
		}
		if path != arg && !info.IsDir() {
			return nil, fmt.Errorf("%q is not a directory", arg)
		}
		if info.IsDir() {
			paths, err = appendDirectoryImages(paths, path, info)
			if err != nil {
				return nil, err
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			info, err = os.Stat(path)
			if err != nil {
				return nil, fmt.Errorf("unreadable image %q: %w", path, err)
			}
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("image %q is not a regular file", path)
		}
		if len(paths) == maxImageFiles {
			return nil, fmt.Errorf("decode accepts at most %d image files", maxImageFiles)
		}
		paths = append(paths, imagePath{path: path, info: info})
	}
	return paths, nil
}

func appendDirectoryImages(paths []imagePath, path string, original os.FileInfo) ([]imagePath, error) {
	dir, err := openImage(path, true)
	if err != nil {
		return nil, fmt.Errorf("read directory %q: %w", path, err)
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect directory %q: %w", path, err)
	}
	if !info.IsDir() || !os.SameFile(original, info) {
		return nil, fmt.Errorf("directory %q changed during decode", path)
	}
	start := len(paths)
	for {
		entries, err := dir.ReadDir(128)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("read directory %q: %w", path, err)
		}
		for _, entry := range entries {
			if !strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
				continue
			}
			name := filepath.Join(path, entry.Name())
			info, err := os.Lstat(name)
			if err != nil {
				return nil, fmt.Errorf("inspect image %q: %w", name, err)
			}
			if !info.Mode().IsRegular() {
				continue
			}
			if len(paths) == maxImageFiles {
				return nil, fmt.Errorf("decode accepts at most %d image files", maxImageFiles)
			}
			paths = append(paths, imagePath{path: name, info: info, noFollow: true})
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	images := paths[start:]
	sort.Slice(images, func(i, j int) bool { return images[i].path < images[j].path })
	return paths, nil
}

func (image imagePath) read() (string, os.FileInfo, error) {
	file, err := openImage(image.path, image.noFollow)
	if err != nil {
		return "", nil, fmt.Errorf("unreadable image %q: %w", image.path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", nil, fmt.Errorf("inspect image %q: %w", image.path, err)
	}
	if !info.Mode().IsRegular() || !os.SameFile(image.info, info) {
		return "", nil, fmt.Errorf("image %q changed during decode or is not a regular file", image.path)
	}
	content, err := qr.Read(file)
	if err != nil {
		return "", nil, fmt.Errorf("unreadable image %q: %w", image.path, err)
	}
	return content, info, nil
}
