package codec

import (
	"bytes"
	"testing"

	"github.com/Yueming-Shi/ScanMe/internal/protocol"
)

func TestTextCodec(t *testing.T) {
	c, err := Lookup(protocol.TypeText)
	if err != nil {
		t.Fatal(err)
	}
	if c.Type() != protocol.TypeText || c.Name() != "text" {
		t.Fatalf("Lookup returned type %d with name %q", c.Type(), c.Name())
	}
	for name, transform := range map[string]func([]byte) ([]byte, error){"encode": c.Encode, "decode": c.Decode} {
		t.Run(name, func(t *testing.T) {
			input := []byte("Hello, 你好\r\n")
			if got, err := transform(input); err != nil || !bytes.Equal(got, input) {
				t.Fatalf("got %q, %v; want %q", got, err, input)
			}
			if _, err := transform([]byte{0xff}); err == nil {
				t.Fatal("accepted invalid UTF-8")
			}
		})
	}
}

func TestLookupUnsupportedType(t *testing.T) {
	if _, err := Lookup(protocol.TypePicture); err == nil {
		t.Fatal("Lookup accepted an unregistered content type")
	}
}
