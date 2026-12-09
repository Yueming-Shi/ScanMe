package protocol

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
)

const (
	TypeText    byte = 1
	TypePicture byte = 2
	TypeAudio   byte = 3
	TypeVideo   byte = 4

	MaxParts        = 65535
	MaxPayloadBytes = 64 << 20

	prefix     = "SM1:"
	version    = 1
	headerSize = 46
)

type Frame struct {
	ContentType byte
	MessageID   [8]byte
	Index       uint16
	Total       uint16
	Checksum    [sha256.Size]byte
	Chunk       []byte
}

func Split(contentType byte, data []byte, chunkSize int) ([]Frame, error) {
	if !validContentType(contentType) {
		return nil, fmt.Errorf("invalid content type %d", contentType)
	}
	if chunkSize <= 0 {
		return nil, fmt.Errorf("chunk size must be positive")
	}
	total := 1
	if len(data) > 0 {
		total = 1 + (len(data)-1)/chunkSize
	}
	if total > MaxParts {
		return nil, fmt.Errorf("message needs %d parts; maximum is %d", total, MaxParts)
	}

	head := Frame{ContentType: contentType, Total: uint16(total), Checksum: sha256.Sum256(data)}
	if _, err := rand.Read(head.MessageID[:]); err != nil {
		return nil, fmt.Errorf("generate message ID: %w", err)
	}
	frames := make([]Frame, total)
	for i := range frames {
		n := min(chunkSize, len(data))
		frames[i] = head
		frames[i].Index = uint16(i)
		frames[i].Chunk = data[:n:n]
		data = data[n:]
	}
	return frames, nil
}

func Marshal(frame Frame) (string, error) {
	if err := frame.validate(); err != nil {
		return "", err
	}
	raw := make([]byte, headerSize+len(frame.Chunk))
	raw[0], raw[1] = version, frame.ContentType
	copy(raw[2:10], frame.MessageID[:])
	binary.BigEndian.PutUint16(raw[10:12], frame.Index)
	binary.BigEndian.PutUint16(raw[12:14], frame.Total)
	copy(raw[14:46], frame.Checksum[:])
	copy(raw[headerSize:], frame.Chunk)
	return prefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func Unmarshal(encoded string) (Frame, error) {
	body, ok := strings.CutPrefix(encoded, prefix)
	if !ok {
		return Frame{}, fmt.Errorf("bad header: expected %s prefix", prefix)
	}
	if strings.ContainsAny(body, "\r\n") {
		return Frame{}, fmt.Errorf("bad header: newline in base64url frame")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil {
		return Frame{}, fmt.Errorf("bad header: invalid base64url: %w", err)
	}
	if len(raw) < headerSize {
		return Frame{}, fmt.Errorf("bad header: frame is shorter than %d bytes", headerSize)
	}
	if raw[0] != version {
		return Frame{}, fmt.Errorf("bad header: unsupported version %d", raw[0])
	}
	frame := Frame{
		ContentType: raw[1],
		Index:       binary.BigEndian.Uint16(raw[10:12]),
		Total:       binary.BigEndian.Uint16(raw[12:14]),
		Chunk:       raw[headerSize:],
	}
	copy(frame.MessageID[:], raw[2:10])
	copy(frame.Checksum[:], raw[14:46])
	if err := frame.validate(); err != nil {
		return Frame{}, err
	}
	return frame, nil
}

func Reassemble(frames []Frame) (byte, []byte, error) {
	var assembly Assembly
	for _, frame := range frames {
		if err := assembly.Add(frame); err != nil {
			return 0, nil, err
		}
	}
	return assembly.Finish()
}

// Assembly validates and retains the unique frames of one message.
type Assembly struct {
	first Frame
	parts map[uint16][]byte
	size  int
}

func (a *Assembly) Add(frame Frame) error {
	if err := frame.validate(); err != nil {
		return err
	}
	if a.parts != nil {
		if frame.MessageID != a.first.MessageID {
			return fmt.Errorf("mixed message IDs")
		}
		if frame.Total != a.first.Total || frame.ContentType != a.first.ContentType || frame.Checksum != a.first.Checksum {
			return fmt.Errorf("bad header: inconsistent metadata for part %d", int(frame.Index)+1)
		}
		if previous, ok := a.parts[frame.Index]; ok {
			if !bytes.Equal(previous, frame.Chunk) {
				return fmt.Errorf("conflicting duplicate part %d", int(frame.Index)+1)
			}
			return nil
		}
	}
	if len(frame.Chunk) > MaxPayloadBytes-a.size {
		return fmt.Errorf("decoded payload exceeds %d MiB", MaxPayloadBytes>>20)
	}
	if a.parts == nil {
		a.first = frame
		a.first.Chunk = nil
		a.parts = make(map[uint16][]byte)
	}
	a.parts[frame.Index] = frame.Chunk
	a.size += len(frame.Chunk)
	return nil
}

func (a *Assembly) Finish() (byte, []byte, error) {
	if len(a.parts) == 0 {
		return 0, nil, fmt.Errorf("missing parts: no frames supplied")
	}
	if len(a.parts) != int(a.first.Total) {
		for i := uint16(0); i < a.first.Total; i++ {
			if _, ok := a.parts[i]; !ok {
				return 0, nil, fmt.Errorf("missing part %d of %d", int(i)+1, a.first.Total)
			}
		}
	}
	if a.size == 0 && a.first.Total > 1 {
		return 0, nil, fmt.Errorf("bad header: empty payload must use a single part")
	}
	var data []byte
	if a.size > 0 {
		data = make([]byte, 0, a.size)
	}
	for i := uint16(0); i < a.first.Total; i++ {
		data = append(data, a.parts[i]...)
	}
	if sha256.Sum256(data) != a.first.Checksum {
		return 0, nil, fmt.Errorf("checksum mismatch")
	}
	return a.first.ContentType, data, nil
}

func (f Frame) validate() error {
	if !validContentType(f.ContentType) {
		return fmt.Errorf("bad header: invalid content type %d", f.ContentType)
	}
	if f.Total == 0 || f.Index >= f.Total {
		return fmt.Errorf("bad header: part index %d out of range for total %d", f.Index, f.Total)
	}
	return nil
}

func validContentType(contentType byte) bool {
	return contentType >= TypeText && contentType <= TypeVideo
}
