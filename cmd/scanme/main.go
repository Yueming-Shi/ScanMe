package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yueming-Shi/ScanMe/internal/codec"
	"github.com/Yueming-Shi/ScanMe/internal/protocol"
	"github.com/Yueming-Shi/ScanMe/internal/qr"
)

var (
	version   = "dev"
	commit    = "none"
	buildTime = "unknown"
)

const usage = `Usage:
  scanme encode [--text TEXT | --in FILE] [--out DIR] [--chunk BYTES] [--size PIXELS]
  scanme decode [--out FILE] IMG_OR_DIR...
  scanme version | scanme --version`

func main() {
	err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "scanme:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("command required\n%s", usage)
	}
	switch args[0] {
	case "-h", "--help", "help":
		_, err := fmt.Fprintln(stdout, usage)
		return err
	case "--version", "version":
		if len(args) != 1 {
			return fmt.Errorf("version takes no arguments")
		}
		_, err := fmt.Fprintf(stdout, "scanme %s (commit %s, built %s)\n", version, commit, buildTime)
		return err
	case "encode":
		return encode(args[1:], stdin, stderr)
	case "decode":
		return decode(args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q\n%s", args[0], usage)
	}
}

func encode(args []string, stdin io.Reader, stderr io.Writer) error {
	flags := flag.NewFlagSet("scanme encode", flag.ContinueOnError)
	flags.SetOutput(stderr)
	text := flags.String("text", "", "UTF-8 text to encode")
	in := flags.String("in", "", "read UTF-8 text from a file")
	out := flags.String("out", "scanme-out", "directory for QR code PNGs")
	chunk := flags.Int("chunk", 600, "maximum content bytes per QR code")
	size := flags.Int("size", 1024, "PNG width and height in pixels")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("encode takes no positional arguments")
	}
	if *chunk <= 0 || *size <= 0 {
		return fmt.Errorf("--chunk and --size must be positive")
	}
	var hasText, hasFile bool
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "text":
			hasText = true
		case "in":
			hasFile = true
		}
	})
	if hasText && hasFile {
		return fmt.Errorf("choose either --text or --in")
	}

	var input []byte
	var err error
	switch {
	case hasText:
		input = []byte(*text)
	case hasFile:
		input, err = os.ReadFile(*in)
	default:
		input, err = io.ReadAll(stdin)
	}
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}

	c := codec.TextCodec{}
	payload, err := c.Encode(input)
	if err != nil {
		return err
	}
	frames, err := protocol.Split(c.Type(), payload, *chunk)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	for _, frame := range frames {
		content, err := protocol.Marshal(frame)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("part-%03d-of-%03d.png", int(frame.Index)+1, frame.Total)
		path := filepath.Join(*out, name)
		if err := qr.Write(path, content, *size); err != nil {
			return fmt.Errorf("write %q: %w", path, err)
		}
	}
	return nil
}

func decode(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("scanme decode", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "write decoded text to a file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return fmt.Errorf("decode requires at least one PNG file or directory")
	}
	paths, err := imagePaths(flags.Args())
	if err != nil {
		return err
	}
	frames := make([]protocol.Frame, 0, len(paths))
	for _, path := range paths {
		content, err := qr.Read(path)
		if err != nil {
			return err
		}
		frame, err := protocol.Unmarshal(content)
		if err != nil {
			return fmt.Errorf("%q: %w", path, err)
		}
		frames = append(frames, frame)
	}
	contentType, payload, err := protocol.Reassemble(frames)
	if err != nil {
		return err
	}
	c, err := codec.Lookup(contentType)
	if err != nil {
		return err
	}
	data, err := c.Decode(payload)
	if err != nil {
		return err
	}
	if *out != "" {
		return os.WriteFile(*out, data, 0644)
	}
	_, err = stdout.Write(data)
	return err
}

func imagePaths(args []string) ([]string, error) {
	var paths []string
	for _, path := range args {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("unreadable image or directory %q: %w", path, err)
		}
		if !info.IsDir() {
			paths = append(paths, path)
			continue
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, fmt.Errorf("read directory %q: %w", path, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".png") {
				paths = append(paths, filepath.Join(path, entry.Name()))
			}
		}
	}
	return paths, nil
}
