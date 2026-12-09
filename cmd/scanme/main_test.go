package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yueming-Shi/ScanMe/internal/protocol"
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

func TestFlagErrorReportedOnce(t *testing.T) {
	for _, command := range []string{"encode", "decode"} {
		t.Run(command, func(t *testing.T) {
			var stderr bytes.Buffer
			status := exitCode([]string{command, "--unknown"}, strings.NewReader(""), io.Discard, &stderr)
			if status != 1 || strings.Count(stderr.String(), "flag provided but not defined: -unknown") != 1 {
				t.Fatalf("exit status = %d, stderr = %q", status, &stderr)
			}
		})
	}
}

func TestMalformedPNGLeavesOutputUntouched(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(image, []byte("broken PNG"), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "restored.txt")
	for _, existing := range []bool{false, true} {
		args := []string{"decode", "--out", output}
		if existing {
			if err := os.WriteFile(output, []byte("previous text"), 0644); err != nil {
				t.Fatal(err)
			}
			args = append(args, "--force")
		}
		if err := run(append(args, image), strings.NewReader(""), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "unreadable image") {
			t.Fatalf("decode malformed PNG: %v", err)
		}
		got, err := os.ReadFile(output)
		if existing && (err != nil || string(got) != "previous text") {
			t.Fatalf("existing output = %q, %v", got, err)
		}
		if !existing && !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("output should be absent, got %q, %v", got, err)
		}
	}
}

func TestEncodeRequiresForceToReplaceBatch(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "part-001-of-002.png")
	keep := filepath.Join(dir, "other.txt")
	for _, path := range []string{old, keep} {
		if err := os.WriteFile(path, []byte("previous"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"encode", "--out", dir, "--size", "128", "--text", "new"}
	if err := run(args, strings.NewReader(""), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("encode into existing batch: %v", err)
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "previous" {
		t.Fatalf("existing part = %q, %v", got, err)
	}
	if err := run(append(args, "--force"), strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatalf("force encode: %v", err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old part should be absent: %v", err)
	}
	if got, err := os.ReadFile(keep); err != nil || string(got) != "previous" {
		t.Fatalf("unrelated file = %q, %v", got, err)
	}
}

func TestEncodeRestoresOldBatchWhenPublishFails(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "part-001-of-001.png")
	if err := os.WriteFile(old, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	frames, err := protocol.Split(protocol.TypeText, []byte("new"), 10)
	if err != nil {
		t.Fatal(err)
	}
	// Two staged files target the same final name, so the second publish must fail.
	if err := writePNGs(dir, append(frames, frames[0]), 128, true); err == nil {
		t.Fatal("published colliding part names")
	}
	if got, err := os.ReadFile(old); err != nil || string(got) != "previous" {
		t.Fatalf("old part after failure = %q, %v", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("output directory after failure contains %v, %v", entries, err)
	}
}

func TestDecodeOutputOverwrite(t *testing.T) {
	dir := t.TempDir()
	if err := run([]string{"encode", "--out", dir, "--size", "256", "--text", "new"}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "part-001-of-001.png")
	output := filepath.Join(dir, "restored.txt")
	if err := os.WriteFile(output, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"decode", "--out", output, image}, strings.NewReader(""), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("decode over existing file: %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "previous" {
		t.Fatalf("existing output = %q, %v", got, err)
	}
	if err := run([]string{"decode", "--force", "--out", image, image}, strings.NewReader(""), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "same file") {
		t.Fatalf("decode over input image: %v", err)
	}
	if err := run([]string{"decode", "--force", "--out", output, image}, strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatalf("force decode: %v", err)
	}
	if got, err := os.ReadFile(output); err != nil || string(got) != "new" {
		t.Fatalf("replaced output = %q, %v", got, err)
	}
}

func TestEncodeRejectsInputAbovePartLimit(t *testing.T) {
	data := bytes.Repeat([]byte{'x'}, 65536)
	dir := t.TempDir()
	input := filepath.Join(dir, "message.txt")
	if err := os.WriteFile(input, data, 0644); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"--in", input}} {
		args := append([]string{"encode", "--out", dir, "--chunk", "1"}, flags...)
		stdin := bytes.NewReader(append(data, 'x'))
		err := run(args, stdin, io.Discard, io.Discard)
		if err == nil || err.Error() != "input too large: need more than 65535 parts at --chunk 1" {
			t.Fatalf("encode with flags %v: %v", flags, err)
		}
		if len(flags) == 0 && stdin.Len() != 1 {
			t.Fatalf("stdin bytes remaining = %d; want 1", stdin.Len())
		}
	}
}

func TestImagePathsSymlinkPolicy(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "image.PNG")
	if err := os.WriteFile(image, nil, 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(image, link); err != nil {
		t.Skipf("cannot create file symlink: %v", err)
	}
	if paths, err := imagePaths([]string{dir}); err != nil || len(paths) != 1 || paths[0].path != image {
		t.Fatalf("directory image paths = %v, %v; want only %q", paths, err, image)
	}
	if paths, err := imagePaths([]string{link}); err != nil || len(paths) != 1 || paths[0].path != link {
		t.Fatalf("explicit image paths = %v, %v; want %q", paths, err, link)
	}
	dirLink := filepath.Join(t.TempDir(), "dirlink")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	if paths, err := imagePaths([]string{dirLink + string(os.PathSeparator)}); err == nil {
		t.Fatalf("accepted directory symlink, got %v", paths)
	}
}
