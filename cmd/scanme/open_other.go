//go:build !unix && !windows

package main

import "os"

func openImage(path string, _ bool) (*os.File, error) {
	return os.Open(path)
}
