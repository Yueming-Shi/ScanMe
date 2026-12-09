# ScanMe

ScanMe turns UTF-8 text into numbered QR code PNGs and restores the exact text from those images. Keep all the parts of a message together. You can decode them in any order.

## Requirements and build

You need Go 1.22 or later. CI and release builds use Go 1.27.x, and CI also tests compatibility with Go 1.22.x. The QR libraries are written in Go and require no native dependencies. From the project directory, fetch the dependencies, run the tests, and build the CLI.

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

With no `--text` or `--in`, `encode` reads stdin. The default output directory is `scanme-out`. Use a fresh `--out` directory for each message or pass `--force` to replace existing part files. Part files are regular files named like `part-001-of-002.png`, with at least three digits in each field and case-insensitive matching. ScanMe stages all new PNGs before moving old parts to backups in the output directory. It restores the previous batch if a move or publish step fails and deletes the backups after publishing the full replacement. The default chunk limit is 600 content bytes, and the default image size is 1024 × 1024 pixels. If the image is too small for its QR code, increase `--size`.

`decode` reads only part files directly inside each directory and skips symlinks it finds there. Explicit arguments can be symlinks to regular files or directories. Individual file arguments can have any name. ScanMe validates frame metadata as it reads the images, ignores identical duplicate parts, and verifies the checksum before writing the text. `decode --out` stages the text beside the destination and requires `--force` to replace an existing file. ScanMe refuses a destination that resolves to an input image. Without `--out`, `decode` writes to stdout without adding a newline and preserves all characters and line endings.

## Limits

| Operation | Limit |
| --- | --- |
| Encode `--chunk` | 1–1,699 content bytes per part |
| Encode `--size` | 128–4,096 pixels per side |
| Encode input | The smaller of 65,535 × `--chunk` bytes and 64 MiB. Reads stop at the limit plus one byte to detect overflow. |
| Decode PNG file | 20 MiB per file |
| Decode PNG dimensions | 4,096 pixels per side and 16 megapixels (16,000,000 pixels) per image, checked before decoding pixels |
| Decode file count | 70,000 input images, including duplicates |
| Decode payload | 64 MiB across unique parts |

For a ScanMe round trip, use `--size` at most 4,000 so the square PNGs fit the decode pixel limit.

## Known limitations

- Decoding untrusted PNGs can be slow and CPU-heavy even within the image limits.
- ScanMe is a single-user CLI. Keep local files stable while it runs and use each output directory from one process at a time. An interrupted encode can leave an incomplete batch, temporary files, or backups.

See the [frame format](docs/PROTOCOL.md) for the wire protocol and reserved content types.
