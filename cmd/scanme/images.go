package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"

	"github.com/Yueming-Shi/ScanMe/internal/qr"
)

const maxImageFiles = 70000

var partPattern = regexp.MustCompile(`(?i)^part-\d{3,}-of-\d{3,}\.png$`)

func isPartFile(entry os.DirEntry) bool {
	return entry.Type().IsRegular() && partPattern.MatchString(entry.Name())
}

func resolveDirectory(path string) (string, error) {
	var err error
	switch {
	case runtime.GOOS == "windows":
		path, err = filepath.Abs(path)
	case !filepath.IsAbs(path):
		var cwd string
		cwd, err = os.Getwd()
		// On Unix, Abs and Join would clean out .. before evaluating symlinks.
		path = cwd + string(filepath.Separator) + path
	}
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func imagePaths(args []string) ([]string, error) {
	var paths []string
	for _, arg := range args {
		path := arg
		// Require a directory when the argument ends in a separator.
		rootLen := len(filepath.VolumeName(path)) + 1
		for len(path) > rootLen && os.IsPathSeparator(path[len(path)-1]) {
			path = path[:len(path)-1]
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("unreadable image or directory %q: %w", arg, err)
		}
		if path != arg && !info.IsDir() {
			return nil, fmt.Errorf("%q is not a directory", arg)
		}
		if info.IsDir() {
			paths, err = appendDirectoryImages(paths, path)
			if err != nil {
				return nil, err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("image %q is not a regular file", path)
		}
		if len(paths) == maxImageFiles {
			return nil, fmt.Errorf("decode accepts at most %d image files", maxImageFiles)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func appendDirectoryImages(paths []string, path string) ([]string, error) {
	dir, err := resolveDirectory(path)
	if err != nil {
		return nil, fmt.Errorf("resolve directory %q: %w", path, err)
	}
	file, err := os.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("open directory %q: %w", dir, err)
	}
	defer file.Close()
	start := len(paths)
	for {
		entries, err := file.ReadDir(1024)
		for _, entry := range entries {
			if !isPartFile(entry) {
				continue
			}
			if len(paths) == maxImageFiles {
				return nil, fmt.Errorf("decode accepts at most %d image files", maxImageFiles)
			}
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read directory %q: %w", dir, err)
		}
	}
	sort.Strings(paths[start:])
	return paths, nil
}

func readImage(path string) (string, os.FileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", nil, fmt.Errorf("unreadable image %q: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", nil, fmt.Errorf("inspect image %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", nil, fmt.Errorf("image %q is not a regular file", path)
	}
	content, err := qr.Read(file)
	if err != nil {
		return "", nil, fmt.Errorf("unreadable image %q: %w", path, err)
	}
	return content, info, nil
}
