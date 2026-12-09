package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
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
	explicit := filepath.Join(dir, "first.image")
	if err := os.Rename(paths[0], explicit); err != nil {
		t.Fatal(err)
	}
	paths[0] = explicit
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

	if err := os.Rename(explicit, filepath.Join(dir, "PART-0001-OF-0009.PNG")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cover.png", "part-cover-of-book.png", "part-01-of-009.png", "part-001-of-09.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("invalid PNG"), 0644); err != nil {
			t.Fatal(err)
		}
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

func TestEncodeDecodeMaxChunk(t *testing.T) {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ!-_?,. "
	text := strings.Repeat(alphabet, 1699/len(alphabet)+1)[:1699]
	dir := t.TempDir()
	if err := run([]string{"encode", "--out", dir, "--chunk", "1699"}, strings.NewReader(text), io.Discard, io.Discard); err != nil {
		t.Fatalf("encode full chunk: %v", err)
	}
	part := filepath.Join(dir, "part-001-of-001.png")
	var stdout bytes.Buffer
	if err := run([]string{"decode", part}, strings.NewReader(""), &stdout, io.Discard); err != nil {
		t.Fatalf("decode full chunk: %v", err)
	}
	if stdout.String() != text {
		t.Fatal("decoded full chunk differs from input")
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

func TestEmptyOutputRejectedBeforeIO(t *testing.T) {
	const text = "new"
	stdin := strings.NewReader(text)
	missing := filepath.Join(t.TempDir(), "missing.png")
	for _, args := range [][]string{
		{"encode", "--out", ""},
		{"decode", "--out=", missing},
	} {
		err := run(args, stdin, io.Discard, io.Discard)
		if err == nil || err.Error() != "--out must not be empty" {
			t.Errorf("%v: got error %v, want --out must not be empty", args, err)
		}
	}
	if stdin.Len() != len(text) {
		t.Fatal("encode read stdin before rejecting empty --out")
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
	old := filepath.Join(dir, "PART-0010-OF-0020.PNG")
	keep := filepath.Join(dir, "part-cover-of-book.png")
	keepDir := filepath.Join(dir, "part-001-of-003.png")
	if err := os.Mkdir(keepDir, 0755); err != nil {
		t.Fatal(err)
	}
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
	if info, err := os.Stat(keepDir); err != nil || !info.IsDir() {
		t.Fatalf("numbered directory should be preserved: %v, %v", info, err)
	}
}

func TestEncodeCleansTempsWhenStagingFails(t *testing.T) {
	const chunk = 1200
	dir := t.TempDir()
	oldParts := []string{"part-001-of-002.png", "part-002-of-002.png"}
	for _, name := range oldParts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	frames, err := protocol.Split(protocol.TypeText, []byte(strings.Repeat("x", chunk+1)), chunk)
	if err != nil {
		t.Fatal(err)
	}
	// Stage the short chunk first, then fail to render the full chunk at 128 pixels.
	frames[0], frames[1] = frames[1], frames[0]
	if err := writePNGs(dir, frames, 128, true); err == nil || !strings.Contains(err.Error(), "too small") {
		t.Fatalf("stage full chunk at 128 pixels: %v", err)
	}
	for _, name := range oldParts {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != name {
			t.Errorf("old part %q = %q, %v", name, got, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(oldParts) {
		t.Fatalf("output directory after failure contains %v, %v", entries, err)
	}
}

func TestEncodeForceRestoresBatchOnRenameFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		failAt int
	}{
		{"backup", 2},  // Move the first old part, then fail on the second.
		{"publish", 4}, // Move both old parts and publish one new part, then fail.
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"encode", "--out", dir, "--chunk", "4", "--size", "256"}
			if err := run(args, strings.NewReader("old data"), io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}
			oldParts := []string{"part-001-of-002.png", "part-002-of-002.png"}
			oldData := make([][]byte, len(oldParts))
			for i, name := range oldParts {
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				oldData[i] = data
			}

			injected := errors.New("injected rename failure")
			rename := renamePNG
			t.Cleanup(func() { renamePNG = rename })
			calls := 0
			renamePNG = func(from, to string) error {
				calls++
				if calls == tc.failAt {
					return injected
				}
				return rename(from, to)
			}
			if err := run(append(args, "--force"), strings.NewReader("new batch"), io.Discard, io.Discard); !errors.Is(err, injected) {
				t.Fatalf("force encode: %v, want %v", err, injected)
			}
			for i, name := range oldParts {
				if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, oldData[i]) {
					t.Errorf("old part %q was not restored byte-identically: %v", name, err)
				}
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != len(oldParts) {
				t.Fatalf("output directory after rollback contains %v, %v", entries, err)
			}
		})
	}
}

func TestEncodeDecodeSymlinkParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix symlink and parent traversal semantics")
	}
	root := t.TempDir()
	realParent := filepath.Join(root, "real")
	target := filepath.Join(realParent, "target")
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	// Keep the .. component for the filesystem to resolve after following link.
	alias := link + "/../qr"
	real := filepath.Join(realParent, "qr")
	lexical := filepath.Join(root, "qr")
	for _, batch := range []struct{ dir, text string }{{real, "original"}, {lexical, "separate"}} {
		args := []string{"encode", "--out", batch.dir, "--chunk", "4", "--size", "256"}
		if err := run(args, strings.NewReader(batch.text), io.Discard, io.Discard); err != nil {
			t.Fatalf("encode %q: %v", batch.dir, err)
		}
	}
	checkBatch := func(dir, want string) {
		t.Helper()
		var stdout bytes.Buffer
		if err := run([]string{"decode", dir}, strings.NewReader(""), &stdout, io.Discard); err != nil {
			t.Fatalf("decode %q: %v", dir, err)
		}
		if stdout.String() != want {
			t.Fatalf("decode %q = %q, want %q", dir, &stdout, want)
		}
	}
	checkBatch(alias, "original")
	args := []string{"encode", "--out", alias, "--force", "--size", "256"}
	if err := run(args, strings.NewReader("replacement"), io.Discard, io.Discard); err != nil {
		t.Fatalf("force encode through symlink parent: %v", err)
	}
	checkBatch(real, "replacement")
	checkBatch(lexical, "separate")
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
		if err == nil || err.Error() != "input needs more than 65535 parts at --chunk 1" {
			t.Fatalf("encode with flags %v: %v", flags, err)
		}
		if len(flags) == 0 && stdin.Len() != 1 {
			t.Fatalf("stdin bytes remaining = %d; want 1", stdin.Len())
		}
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestEncodeRejectsInputAbovePayloadLimit(t *testing.T) {
	stdin := &io.LimitedReader{R: zeroReader{}, N: (64 << 20) + 2}
	args := []string{"encode", "--out", t.TempDir(), "--chunk", "1699", "--size", "128"}
	err := run(args, stdin, io.Discard, io.Discard)
	if err == nil || err.Error() != "input exceeds 64 MiB limit" {
		t.Fatalf("encode oversized payload: %v", err)
	}
	if stdin.N != 1 {
		t.Fatalf("stdin bytes remaining = %d; want 1", stdin.N)
	}
}

func TestImagePathsSymlinkPolicy(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "part-001-of-001.PNG")
	if err := os.WriteFile(image, nil, 0644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "part-002-of-002.png")
	if err := os.Symlink(image, link); err != nil {
		t.Skipf("cannot create file symlink: %v", err)
	}
	resolvedDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if paths, err := imagePaths([]string{dir}); err != nil || len(paths) != 1 || paths[0] != filepath.Join(resolvedDir, filepath.Base(image)) {
		t.Fatalf("directory image paths = %v, %v; want only %q", paths, err, image)
	}
	if paths, err := imagePaths([]string{link}); err != nil || len(paths) != 1 || paths[0] != link {
		t.Fatalf("explicit image paths = %v, %v; want %q", paths, err, link)
	}
}
