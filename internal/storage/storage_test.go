package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"
)

func TestLocalDiskStoreLifecycleAndSecurity(t *testing.T) {
	ctx := context.Background()
	store, err := NewLocalDiskStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	key := "drawings/lobby-1/r1/d1.jpg"
	payload := []byte("hello-image-bytes")
	if err := store.Save(ctx, key, bytes.NewReader(payload)); err != nil {
		t.Fatalf("Save: %v", err)
	}

	rc, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("got %q, want %q", got, payload)
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	for _, badKey := range []string{"", "../escape.jpg", "/etc/passwd", `a\b.jpg`, "a/../../b"} {
		if err := store.Save(ctx, badKey, bytes.NewReader(payload)); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Save(%q) error = %v, want ErrInvalidKey", badKey, err)
		}
	}
}

func TestProcessDrawingImage(t *testing.T) {
	// Create a 1200x600 synthetic image.
	src := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	for y := range 600 {
		for x := range 1200 {
			src.Set(x, y, color.RGBA{R: 120, G: 160, B: 200, A: 255})
		}
	}

	var jpegBuf bytes.Buffer
	if err := jpeg.Encode(&jpegBuf, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode sample jpeg: %v", err)
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}

	t.Run("jpeg processed with thumbnail", func(t *testing.T) {
		proc, err := ProcessDrawingImage(bytes.NewReader(jpegBuf.Bytes()), 10<<20)
		if err != nil {
			t.Fatalf("ProcessDrawingImage jpeg: %v", err)
		}
		if proc.MimeType != "image/jpeg" || proc.Ext != "jpg" || proc.Width != 1200 || proc.Height != 600 {
			t.Fatalf("unexpected jpeg metadata: %+v", proc)
		}
		thumbCfg, _, err := image.DecodeConfig(bytes.NewReader(proc.ThumbData))
		if err != nil {
			t.Fatalf("decode thumb config: %v", err)
		}
		if thumbCfg.Width != thumbMaxEdge || thumbCfg.Height != 320 {
			t.Fatalf("thumb dims = %dx%d, want %dx320", thumbCfg.Width, thumbCfg.Height, thumbMaxEdge)
		}
	})

	t.Run("png preserved", func(t *testing.T) {
		proc, err := ProcessDrawingImage(bytes.NewReader(pngBuf.Bytes()), 10<<20)
		if err != nil {
			t.Fatalf("ProcessDrawingImage png: %v", err)
		}
		if proc.MimeType != "image/png" || proc.Ext != "png" {
			t.Fatalf("unexpected png metadata: %+v", proc)
		}
	})

	t.Run("rejects oversized upload", func(t *testing.T) {
		if _, err := ProcessDrawingImage(bytes.NewReader(jpegBuf.Bytes()), 100); !errors.Is(err, ErrFileTooLarge) {
			t.Fatalf("expected ErrFileTooLarge, got %v", err)
		}
	})

	t.Run("rejects non-image payload", func(t *testing.T) {
		if _, err := ProcessDrawingImage(bytes.NewReader([]byte("<html>not an image</html>")), 10<<20); !errors.Is(err, ErrUnsupportedFormat) {
			t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
		}
	})

	t.Run("exif rotate 90 swaps dimensions", func(t *testing.T) {
		small := image.NewRGBA(image.Rect(0, 0, 20, 10))
		rotated := applyExifOrientation(small, 6)
		if rotated.Bounds().Dx() != 10 || rotated.Bounds().Dy() != 20 {
			t.Fatalf("rotated bounds = %v, want 10x20", rotated.Bounds())
		}
	})
}

func TestProcessAvatarImage(t *testing.T) {
	webpBytes, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAUAAAAdQsiJXpv+BiOh/AAA=")
	if err != nil {
		t.Fatalf("decode webp fixture: %v", err)
	}

	got, err := ProcessAvatarImage(bytes.NewReader(webpBytes), 2<<20)
	if err != nil {
		t.Fatalf("ProcessAvatarImage valid webp: %v", err)
	}
	if !bytes.Equal(got, webpBytes) {
		t.Fatalf("expected original valid webp bytes back")
	}

	if _, err := ProcessAvatarImage(bytes.NewReader([]byte("not webp")), 2<<20); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("expected ErrUnsupportedFormat, got %v", err)
	}
	if _, err := ProcessAvatarImage(bytes.NewReader(webpBytes), 10); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
}
