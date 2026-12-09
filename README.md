# ScanMe

ScanMe turns UTF-8 text into numbered QR code PNGs and restores the exact text from those images. Keep all the parts of a message together. You can decode them in any order.

## Requirements and build

You need Go 1.22 or later. The QR libraries are written in Go and require no native dependencies. From the project directory, fetch the dependencies, run the tests, and build the CLI.

```sh
go mod tidy
go test ./...
go build -ldflags "-X main.version=1.0.0 -X main.commit=abc123 -X main.buildTime=2026-12-09T00:00:00Z" -o scanme ./cmd/scanme
```

Replace the example version, commit, and build time with your build values. On Windows, use `-o scanme.exe` and invoke `./scanme.exe` in the examples.

## Usage

```sh
./scanme encode --text "Hello, 你好，世界"
./scanme encode --in note.txt --out note-qr --chunk 600 --size 1024
./scanme encode --out stdin-qr < note.txt
./scanme decode scanme-out
./scanme decode --out restored.txt note-qr
./scanme decode scanme-out/part-001-of-001.png
./scanme --version
```

The `< note.txt` example uses shell input redirection. On Windows, run that example from Command Prompt with `scanme.exe`.

With no `--text` or `--in`, `encode` reads stdin until EOF. The default output directory is `scanme-out`. Use a fresh directory for each message so old PNGs cannot be picked up during decode. The default chunk limit is 600 content bytes, and the default image size is 1024 × 1024 pixels. If a chunk exceeds QR capacity, lower `--chunk`. If the image is too small for its QR code, increase `--size`.

`decode` reads the PNGs directly inside each directory and any individual images you pass. It verifies the checksum before writing the text and preserves all characters and line endings. Without `--out`, it writes to stdout without adding a newline.

See the [frame format](docs/PROTOCOL.md) for the wire protocol and reserved content types.
