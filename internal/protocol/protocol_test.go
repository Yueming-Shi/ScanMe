package protocol

import (
	"bytes"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestMarshalRoundTrip(t *testing.T) {
	want := Frame{
		ContentType: 2,
		MessageID:   [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
		Index:       256,
		Total:       257,
		Checksum:    [32]byte{0, 1, 255},
		Chunk:       []byte{0, 255},
	}
	encoded, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "SM1:") {
		t.Fatalf("bad prefix in %q", encoded)
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded[4:])
	if err != nil {
		t.Fatal(err)
	}
	header := []byte{1, 2, 1, 2, 3, 4, 5, 6, 7, 8, 1, 0, 1, 1}
	if len(raw) != 48 || !bytes.Equal(raw[:14], header) ||
		!bytes.Equal(raw[14:46], want.Checksum[:]) || !bytes.Equal(raw[46:], want.Chunk) {
		t.Fatalf("wrong wire format: %x", raw)
	}
	got, err := Unmarshal(encoded)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Unmarshal = %#v, %v; want %#v", got, err, want)
	}
}

func TestReassemble(t *testing.T) {
	data := []byte("hello 你好")
	frames, err := Split(TypeText, data, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 {
		t.Fatalf("got %d frames; want 3", len(frames))
	}
	gotType, got, err := Reassemble([]Frame{frames[2], frames[0], frames[1], frames[0]})
	if err != nil || gotType != TypeText || !bytes.Equal(got, data) {
		t.Fatalf("Reassemble = %d, %q, %v", gotType, got, err)
	}

	conflict := frames[0]
	conflict.Chunk = []byte("oops")
	mixed := frames[1]
	mixed.MessageID[0] ^= 1
	badIndex := frames[2]
	badIndex.Index = badIndex.Total
	for _, tt := range []struct {
		name   string
		frames []Frame
		want   string
	}{
		{"missing", frames[:2], "missing part"},
		{"conflict", []Frame{frames[0], conflict, frames[1], frames[2]}, "conflicting duplicate"},
		{"mixed ID", []Frame{frames[0], mixed, frames[2]}, "mixed message IDs"},
		{"bad index", []Frame{frames[0], frames[1], badIndex}, "bad header"},
		{"corrupt data", []Frame{conflict, frames[1], frames[2]}, "checksum mismatch"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Reassemble(tt.frames)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v; want an error containing %q", err, tt.want)
			}
		})
	}
}

func TestUnmarshalBadHeader(t *testing.T) {
	badVersion := make([]byte, 46)
	badVersion[0], badVersion[1], badVersion[13] = 2, TypeText, 1
	for _, input := range []string{"wrong:", "SM1:??", "SM1:AQ", "SM1:" + base64.RawURLEncoding.EncodeToString(badVersion)} {
		if _, err := Unmarshal(input); err == nil || !strings.Contains(err.Error(), "bad header") {
			t.Errorf("Unmarshal(%q) = %v; want a bad header error", input, err)
		}
	}
}

func TestSplitEmpty(t *testing.T) {
	frames, err := Split(TypeText, nil, 1)
	if err != nil || len(frames) != 1 {
		t.Fatalf("Split(empty) = %d frames, %v", len(frames), err)
	}
	gotType, got, err := Reassemble(frames)
	if err != nil || gotType != TypeText || len(got) != 0 {
		t.Fatalf("Reassemble(empty) = %d, %q, %v", gotType, got, err)
	}
}

func TestSplitInvalidChunkSize(t *testing.T) {
	if _, err := Split(TypeText, []byte("test"), 0); err == nil {
		t.Fatal("Split accepted a zero chunk size")
	}
	if _, err := Split(TypeText, make([]byte, 65536), 1); err == nil {
		t.Fatal("Split accepted more parts than the header can hold")
	}
}
