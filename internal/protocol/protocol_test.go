package protocol

import (
	"bytes"
	"crypto/sha256"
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

func TestUnmarshalRejectsNoncanonicalBase64(t *testing.T) {
	raw := make([]byte, 46)
	raw[0], raw[1], raw[13] = 1, TypeText, 1
	canonical := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := Unmarshal("SM1:" + canonical); err != nil {
		t.Fatalf("canonical frame rejected: %v", err)
	}
	for _, body := range []string{canonical + "==", canonical[:len(canonical)-1] + "B"} {
		if _, err := Unmarshal("SM1:" + body); err == nil {
			t.Errorf("accepted noncanonical base64url %q", body)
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

func TestReassembleRejectsMultipartEmpty(t *testing.T) {
	first := Frame{ContentType: TypeText, Total: 2, Checksum: sha256.Sum256(nil)}
	second := first
	second.Index = 1
	if _, _, err := Reassemble([]Frame{first, second}); err == nil {
		t.Fatal("Reassemble accepted a multipart empty message")
	}
}

func TestAssemblyLimitsUniquePayload(t *testing.T) {
	var assembly Assembly
	chunk := make([]byte, 2048)
	frame := Frame{ContentType: TypeText, Total: 32769, Chunk: chunk}
	for frame.Index = 0; frame.Index < 32768; frame.Index++ {
		if err := assembly.Add(frame); err != nil {
			t.Fatalf("add part %d: %v", frame.Index, err)
		}
	}
	duplicate := frame
	duplicate.Index--
	if err := assembly.Add(duplicate); err != nil {
		t.Fatalf("duplicate at payload limit: %v", err)
	}
	if err := assembly.Add(frame); err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Fatalf("add part beyond payload limit: %v", err)
	}
}

func TestSplitMaximumParts(t *testing.T) {
	data := bytes.Repeat([]byte{'x'}, 65535)
	frames, err := Split(TypeText, data, 1)
	if err != nil || len(frames) != 65535 {
		t.Fatalf("Split = %d frames, %v; want 65535 frames", len(frames), err)
	}
	last := frames[len(frames)-1]
	if last.Total != 65535 || last.Index != 65534 {
		t.Fatalf("last frame index = %d, total = %d", last.Index, last.Total)
	}
	if _, got, err := Reassemble(frames); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Reassemble = %d bytes, %v; want %d bytes", len(got), err, len(data))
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
