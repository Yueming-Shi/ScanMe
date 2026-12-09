package qr

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/Yueming-Shi/ScanMe/internal/protocol"
)

func TestFullFrameRoundTrip(t *testing.T) {
	const chunk = 1699
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ!-_?,. "
	input := strings.Repeat(alphabet, chunk/len(alphabet)+1)[:chunk]
	frames, err := protocol.Split(protocol.TypeText, []byte(input), chunk)
	if err != nil {
		t.Fatal(err)
	}
	content, err := protocol.Marshal(frames[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(content) != 2331 {
		t.Fatalf("frame length = %d, want 2331", len(content))
	}
	var encoded bytes.Buffer
	if err := Write(&encoded, content, 1024); err != nil {
		t.Fatalf("write full QR frame: %v", err)
	}
	got, err := Read(&encoded)
	if err != nil {
		t.Fatalf("read full QR frame: %v", err)
	}
	if got != content {
		t.Fatal("decoded QR frame differs from input")
	}
}

func TestReadRejectsOversizedPNGFile(t *testing.T) {
	input := bytes.NewReader(make([]byte, (20<<20)+2))
	if _, err := Read(input); err == nil || !strings.Contains(err.Error(), "PNG exceeds 20 MiB") {
		t.Fatalf("Read oversized PNG: %v", err)
	}
	if input.Len() != 1 {
		t.Fatalf("PNG bytes remaining = %d; want 1", input.Len())
	}
}

func TestReadRejectsOversizedDimensions(t *testing.T) {
	var tiny bytes.Buffer
	if err := png.Encode(&tiny, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	for _, dimensions := range [][2]uint32{{4097, 1}, {1, 4097}, {4001, 4000}} {
		data := bytes.Clone(tiny.Bytes())
		binary.BigEndian.PutUint32(data[16:20], dimensions[0])
		binary.BigEndian.PutUint32(data[20:24], dimensions[1])
		binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
		if _, err := Read(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "dimensions") {
			t.Errorf("Read PNG with dimensions %v: %v", dimensions, err)
		}
	}
}
