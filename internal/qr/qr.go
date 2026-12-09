package qr

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"

	"github.com/makiuchi-d/gozxing"
	reader "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/skip2/go-qrcode"
)

const (
	MaxPNGBytes    = 20 << 20
	MaxImageSide   = 8192
	MaxImagePixels = 32_000_000
	MinRenderSize  = 128
	MaxRenderSize  = 4096
)

func Write(w io.Writer, content string, size int) error {
	if size < MinRenderSize || size > MaxRenderSize {
		return fmt.Errorf("image size must be between %d and %d pixels", MinRenderSize, MaxRenderSize)
	}
	code, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return err
	}
	modules := code.Bitmap() // Includes the quiet zone.
	scale := size / len(modules)
	if scale < 1 {
		return fmt.Errorf("image size %d is too small; need at least %d pixels", size, len(modules))
	}
	// Center the symbol and keep each module an exact square of pixels.
	offset := (size - len(modules)*scale) / 2
	img := image.NewPaletted(image.Rect(0, 0, size, size), color.Palette{color.White, color.Black})
	ink := image.NewUniform(color.Black)
	for y, row := range modules {
		for x, black := range row {
			if black {
				left, top := offset+x*scale, offset+y*scale
				draw.Draw(img, image.Rect(left, top, left+scale, top+scale), ink, image.Point{}, draw.Src)
			}
		}
	}

	return png.Encode(w, img)
}

func Read(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxPNGBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxPNGBytes {
		return "", fmt.Errorf("PNG exceeds %d MiB", MaxPNGBytes>>20)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > MaxImageSide || config.Height > MaxImageSide ||
		config.Width > MaxImagePixels/config.Height {
		return "", fmt.Errorf("PNG dimensions %dx%d exceed limits (%d pixels per side, %d pixels total)",
			config.Width, config.Height, MaxImageSide, MaxImagePixels)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	decoder := reader.NewQRCodeReader()
	result, err := decoder.Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	})
	if err != nil {
		result, err = decoder.Decode(bitmap, map[gozxing.DecodeHintType]interface{}{
			gozxing.DecodeHintType_PURE_BARCODE: true,
		})
	}
	if err != nil {
		return "", fmt.Errorf("unreadable QR code: %w", err)
	}
	return result.GetText(), nil
}
