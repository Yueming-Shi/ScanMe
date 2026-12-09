package qr

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"
)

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
	for _, dimensions := range [][2]uint32{{8193, 1}, {1, 8193}, {8000, 4001}} {
		data := bytes.Clone(tiny.Bytes())
		binary.BigEndian.PutUint32(data[16:20], dimensions[0])
		binary.BigEndian.PutUint32(data[20:24], dimensions[1])
		binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
		if _, err := Read(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "dimensions") {
			t.Errorf("Read PNG with dimensions %v: %v", dimensions, err)
		}
	}
}
