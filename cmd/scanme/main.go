package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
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

const (
	minChunkBytes = 1
	maxChunkBytes = 1699

	usage = `Usage:
  scanme encode [--text TEXT | --in FILE] [--out DIR] [--chunk BYTES] [--size PIXELS] [--force]
  scanme decode [--out FILE] [--force] IMG_OR_DIR...
  scanme version | scanme --version`
)

func main() {
	os.Exit(exitCode(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func exitCode(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	err := run(args, stdin, stdout, stderr)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if _, alreadyPrinted := err.(flagParseError); !alreadyPrinted {
		fmt.Fprintln(stderr, "scanme:", err)
	}
	return 1
}

type flagParseError struct{ error }

func parseFlags(flags *flag.FlagSet, args []string) error {
	err := flags.Parse(args)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		return flagParseError{err}
	}
	return err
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
	force := flags.Bool("force", false, "replace existing part PNGs in the output directory")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if *out == "" {
		return fmt.Errorf("--out must not be empty")
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("encode takes no positional arguments")
	}
	if *chunk < minChunkBytes || *chunk > maxChunkBytes {
		return fmt.Errorf("--chunk must be between %d and %d bytes", minChunkBytes, maxChunkBytes)
	}
	if *size < qr.MinRenderSize || *size > qr.MaxRenderSize {
		return fmt.Errorf("--size must be between %d and %d pixels", qr.MinRenderSize, qr.MaxRenderSize)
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

	switch {
	case hasText:
		stdin = strings.NewReader(*text)
	case hasFile:
		file, err := os.Open(*in)
		if err != nil {
			return fmt.Errorf("read input: %w", err)
		}
		defer file.Close()
		stdin = file
	}
	maxInput := min(*chunk*protocol.MaxParts, protocol.MaxPayloadBytes)
	input, err := io.ReadAll(io.LimitReader(stdin, int64(maxInput)+1))
	if err != nil {
		return fmt.Errorf("read input: %w", err)
	}
	if len(input) > maxInput {
		if maxInput == protocol.MaxPayloadBytes {
			return fmt.Errorf("input exceeds %d MiB limit", protocol.MaxPayloadBytes>>20)
		}
		return fmt.Errorf("input needs more than %d parts at --chunk %d", protocol.MaxParts, *chunk)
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
	return writePNGs(*out, frames, *size, *force)
}

func decode(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("scanme decode", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "", "write decoded text to a file")
	force := flags.Bool("force", false, "replace an existing output file")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	var hasOut bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "out" {
			hasOut = true
		}
	})
	if hasOut && *out == "" {
		return fmt.Errorf("--out must not be empty")
	}
	if flags.NArg() == 0 {
		return fmt.Errorf("decode requires at least one PNG file or directory")
	}
	paths, err := imagePaths(flags.Args())
	if err != nil {
		return err
	}
	var assembly protocol.Assembly
	inputs := make([]os.FileInfo, 0, len(paths))
	for _, path := range paths {
		content, info, err := readImage(path)
		if err != nil {
			return err
		}
		frame, err := protocol.Unmarshal(content)
		if err != nil {
			return fmt.Errorf("%q: %w", path, err)
		}
		if err := assembly.Add(frame); err != nil {
			return fmt.Errorf("%q: %w", path, err)
		}
		inputs = append(inputs, info)
	}
	contentType, payload, err := assembly.Finish()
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
	if hasOut {
		return writeDecoded(*out, data, inputs, *force)
	}
	_, err = stdout.Write(data)
	return err
}
