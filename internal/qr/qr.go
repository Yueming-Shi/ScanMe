package qr

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"github.com/makiuchi-d/gozxing"
	reader "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/skip2/go-qrcode"
)

func Write(path, content string, size int) error {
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

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(file, img)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func Read(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("unreadable image %q: %w", path, err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return "", fmt.Errorf("unreadable image %q: %w", path, err)
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", fmt.Errorf("unreadable image %q: %w", path, err)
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
		return "", fmt.Errorf("unreadable QR code in %q: %w", path, err)
	}
	return result.GetText(), nil
}
