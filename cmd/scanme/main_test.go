package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncodeDecodePNG(t *testing.T) {
	text := strings.Repeat("Hello, 你好，世界\r\n", 210) + "end"
	dir := filepath.Join(t.TempDir(), "images")
	var stdout, stderr bytes.Buffer
	if err := run([]string{"encode", "--out", dir}, strings.NewReader(text), &stdout, &stderr); err != nil {
		t.Fatalf("encode: %v (%s)", err, &stderr)
	}
	paths, err := filepath.Glob(filepath.Join(dir, "part-*-of-*.png"))
	if err != nil || len(paths) != 9 {
		t.Fatalf("got %d PNG parts, %v; want 9", len(paths), err)
	}
	if filepath.Base(paths[0]) != "part-001-of-009.png" {
		t.Fatalf("wrong filename: %s", paths[0])
	}
	args := []string{"decode"}
	for i := len(paths) - 1; i >= 0; i-- {
		args = append(args, paths[i])
	}
	stdout.Reset()
	if err := run(args, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatalf("decode: %v (%s)", err, &stderr)
	}
	if stdout.String() != text {
		t.Fatalf("decoded %q; want %q", stdout.String(), text)
	}

	output := filepath.Join(t.TempDir(), "decoded.txt")
	stdout.Reset()
	if err := run([]string{"decode", "--out", output, dir}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatalf("decode directory: %v (%s)", err, &stderr)
	}
	got, err := os.ReadFile(output)
	if err != nil || string(got) != text || stdout.Len() != 0 {
		t.Fatalf("decoded file = %q, %v; stdout = %q", got, err, &stdout)
	}
}
