package codec

import (
	"fmt"
	"unicode/utf8"

	"github.com/Yueming-Shi/ScanMe/internal/protocol"
)

type Codec interface {
	Type() byte
	Name() string
	Encode(input []byte) ([]byte, error)
	Decode(payload []byte) ([]byte, error)
}

type TextCodec struct{}

func (TextCodec) Type() byte   { return protocol.TypeText }
func (TextCodec) Name() string { return "text" }

func (TextCodec) Encode(input []byte) ([]byte, error) {
	return validateText(input)
}

func (TextCodec) Decode(payload []byte) ([]byte, error) {
	return validateText(payload)
}

func validateText(data []byte) ([]byte, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("text is not valid UTF-8")
	}
	return data, nil
}

var codecs = map[byte]Codec{
	protocol.TypeText: TextCodec{},
}

func Lookup(contentType byte) (Codec, error) {
	c, ok := codecs[contentType]
	if !ok {
		return nil, fmt.Errorf("unsupported content type %d", contentType)
	}
	return c, nil
}
