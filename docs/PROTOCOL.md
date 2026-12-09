# ScanMe frame format

Each QR contains the ASCII prefix `SM1:` followed by the binary frame encoded with unpadded base64url. The ASCII representation is suitable for QR byte mode.

| Byte offset | Length | Field |
| ---: | ---: | --- |
| 0 | 1 | Magic version byte, `1` |
| 1 | 1 | Content type. `1` is text, with `2` (picture), `3` (audio), and `4` (video) reserved. |
| 2 | 8 | Random message ID shared by all parts of one message |
| 10 | 2 | Zero-based part index, unsigned big-endian |
| 12 | 2 | Total parts, unsigned big-endian, from 1 through 65,535 |
| 14 | 32 | Raw SHA-256 digest of the full codec payload before splitting |
| 46 | Remaining bytes | Chunk of the codec payload |

All parts must agree on message ID, content type, total, and digest. Part indices must be smaller than the total. The receiver checks this metadata as each frame arrives. It accepts parts in any order, ignores identical copies, and rejects conflicting copies. Once every index is present, it concatenates the chunks in index order and compares the result's SHA-256 digest with the header before passing the payload to the codec.

The text codec stores UTF-8 bytes as supplied. Chunk boundaries can fall inside a UTF-8 character because the codec validates the complete payload. An empty payload uses one frame with an empty chunk and the SHA-256 digest of the empty byte sequence. The receiver rejects an empty payload assembled from multiple frames.

PNG filenames use one-based numbering with at least three digits per field, as in `part-001-of-003.png`. The frame headers determine ordering and identity during decode. Use a fresh `encode --out` directory per message or pass `--force` to replace the prior part PNGs. `decode --out` also requires `--force` to replace an existing output file.

The CLI limits PNG size and dimensions, the number of input files, and the decoded payload to 64 MiB across unique parts. The frame layout and encoding are compatible with `v0.1.0-rc.1`. See [CLI limits](../README.md#limits) for the full limits.
