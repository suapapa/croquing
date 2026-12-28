package storage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // Register WebP decoder.
)

const (
	maxImagePixels    = 25_000_000
	maxImageEdge      = 8192
	maxOutputEdge     = 2400
	thumbMaxEdge      = 640
	maxAvatarEdge     = 1024
	DefaultAvatarSize = 256
)

var (
	// ErrFileTooLarge is returned when an upload exceeds the configured byte limit.
	ErrFileTooLarge = errors.New("image file exceeds size limit")
	// ErrUnsupportedFormat is returned when a file is not JPEG, PNG, or WebP.
	ErrUnsupportedFormat = errors.New("unsupported image format")
	// ErrInvalidImage is returned when an image cannot be decoded or exceeds dimension bounds.
	ErrInvalidImage = errors.New("invalid image")
)

// ProcessedImage contains the sanitized full image and generated thumbnail.
type ProcessedImage struct {
	Data      []byte
	ThumbData []byte
	MimeType  string
	Ext       string
	Width     int
	Height    int
}

// ProcessDrawingImage validates size and magic bytes, applies EXIF orientation,
// strips metadata by re-encoding, and generates a gallery thumbnail.
func ProcessDrawingImage(r io.Reader, maxBytes int64) (ProcessedImage, error) {
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return ProcessedImage{}, fmt.Errorf("read upload: %w", err)
	}
	if int64(len(raw)) > maxBytes {
		return ProcessedImage{}, ErrFileTooLarge
	}
	if len(raw) == 0 {
		return ProcessedImage{}, ErrInvalidImage
	}

	detected := http.DetectContentType(raw)
	switch detected {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return ProcessedImage{}, ErrUnsupportedFormat
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageEdge || cfg.Height > maxImageEdge || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return ProcessedImage{}, ErrInvalidImage
	}

	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return ProcessedImage{}, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}

	if detected == "image/jpeg" {
		if orient := readJPEGExifOrientation(raw); orient > 1 && orient <= 8 {
			img = applyExifOrientation(img, orient)
		}
	}

	img = resizeWithin(img, maxOutputEdge)
	bounds := img.Bounds()

	var fullBuf bytes.Buffer
	var outMime, outExt string
	if detected == "image/png" {
		if err := png.Encode(&fullBuf, img); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode png: %w", err)
		}
		outMime = "image/png"
		outExt = "png"
	} else {
		flat := flattenToWhite(img)
		if err := jpeg.Encode(&fullBuf, flat, &jpeg.Options{Quality: 88}); err != nil {
			return ProcessedImage{}, fmt.Errorf("encode jpeg: %w", err)
		}
		outMime = "image/jpeg"
		outExt = "jpg"
	}

	thumbImg := flattenToWhite(resizeWithin(img, thumbMaxEdge))
	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: 82}); err != nil {
		return ProcessedImage{}, fmt.Errorf("encode thumbnail: %w", err)
	}

	return ProcessedImage{
		Data:      fullBuf.Bytes(),
		ThumbData: thumbBuf.Bytes(),
		MimeType:  outMime,
		Ext:       outExt,
		Width:     bounds.Dx(),
		Height:    bounds.Dy(),
	}, nil
}

// ProcessAvatarImage validates that an uploaded avatar is a reasonably sized WebP image.
func ProcessAvatarImage(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read avatar upload: %w", err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, ErrFileTooLarge
	}
	if len(raw) == 0 {
		return nil, ErrInvalidImage
	}

	if http.DetectContentType(raw) != "image/webp" {
		return nil, ErrUnsupportedFormat
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxAvatarEdge || cfg.Height > maxAvatarEdge {
		return nil, ErrInvalidImage
	}

	if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImage, err)
	}

	return raw, nil
}

func resizeWithin(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxEdge && h <= maxEdge {
		return src
	}

	var dstW, dstH int
	if w >= h {
		dstW = maxEdge
		dstH = max(1, h*maxEdge/w)
	} else {
		dstH = maxEdge
		dstW = max(1, w*maxEdge/h)
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func flattenToWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	return dst
}

// readJPEGExifOrientation scans JPEG APP1 Exif segments for TIFF tag 0x0112 (Orientation).
// Returns 1 if not present or unreadable.
func readJPEGExifOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		i += 2
		if marker == 0xD9 || marker == 0xDA {
			return 1
		}
		if marker == 0x00 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 {
			continue
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return 1
		}
		seg := data[i+2 : i+segLen]
		i += segLen

		if marker == 0xE1 && len(seg) >= 14 && string(seg[:6]) == "Exif\x00\x00" {
			return parseTIFFOrientation(seg[6:])
		}
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(order.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	entryCount := int(order.Uint16(tiff[ifdOffset : ifdOffset+2]))
	pos := ifdOffset + 2
	for range entryCount {
		if pos+12 > len(tiff) {
			return 1
		}
		tag := order.Uint16(tiff[pos : pos+2])
		if tag == 0x0112 {
			val := int(order.Uint16(tiff[pos+8 : pos+10]))
			if val >= 1 && val <= 8 {
				return val
			}
			return 1
		}
		pos += 12
	}
	return 1
}

func applyExifOrientation(src image.Image, orient int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch orient {
	case 2: // Flip horizontal
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 3: // Rotate 180
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 4: // Flip vertical
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 5: // Transpose
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 6: // Rotate 90 CW
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(h-1-y, x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 7: // Transverse
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(h-1-y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 8: // Rotate 270 CW (90 CCW)
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				dst.Set(y, w-1-x, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return src
	}
}
