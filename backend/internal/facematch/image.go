package facematch

import (
	"bytes"
	"image"
	_ "image/jpeg" // register JPEG for image.Decode
	_ "image/png"  // register PNG for image.Decode

	_ "golang.org/x/image/webp" // register WebP for image.Decode
)

// Limits on one photo, the same for every provider (the API contract
// states them).
const (
	// MaxImageBytes is the largest photo accepted.
	MaxImageBytes = 2 << 20
	// MinShortSide is the smallest accepted shorter side in pixels.
	MinShortSide = 320
	// maxPixels refuses images that would take too much memory to decode
	// (a small file can declare a huge canvas).
	maxPixels = 25_000_000
)

// Decode checks size, format (JPEG, PNG, WebP) and dimensions and decodes
// the photo. It returns the image, or nil with the issue that stopped it;
// a decoded image below MinShortSide is returned with IssueTooSmall.
func Decode(data []byte) (image.Image, Issue) {
	if len(data) > MaxImageBytes {
		return nil, IssueTooLarge
	}
	if !knownFormat(data) {
		return nil, IssueInvalidFormat
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, IssueInvalidFormat
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, IssueTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, IssueInvalidFormat
	}
	if min(cfg.Width, cfg.Height) < MinShortSide {
		return img, IssueTooSmall
	}
	return img, ""
}

// knownFormat sniffs the magic bytes of JPEG, PNG and WebP, so a file
// whose name or content type lies is refused before decoding.
func knownFormat(b []byte) bool {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return true
	case len(b) >= 12 && bytes.Equal(b[0:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return true
	}
	return false
}
