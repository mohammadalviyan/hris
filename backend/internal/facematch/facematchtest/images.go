// Package facematchtest makes photos for tests of the fake provider
// (facematch.Fake): a scene that passes, its slightly shifted poses, and
// photos that fail each rule.
package facematchtest

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
)

// Size is the side of the generated photos, above facematch.MinShortSide.
const Size = 400

// Scene is a photo of the "same person": a lit oval on a gradient. shift
// moves the oval sideways in pixels, like a head turned slightly, while
// keeping the average hash close to the unshifted photo.
func Scene(shift int) []byte {
	return encodePNG(draw(Size, Size, func(x, y int) int {
		dx, dy := float64(x-Size/2-shift)/90, float64(y-Size/2)/120
		if dx*dx+dy*dy < 1 {
			return 200
		}
		return 40 + 100*y/Size
	}))
}

// Other is a photo of "another person": Scene(0) in negative, so almost
// every average hash bit flips while brightness and contrast stay fine.
func Other() []byte {
	return encodePNG(draw(Size, Size, func(x, y int) int {
		dx, dy := float64(x-Size/2)/90, float64(y-Size/2)/120
		if dx*dx+dy*dy < 1 {
			return 255 - 200
		}
		return 255 - (40 + 100*y/Size)
	}))
}

// Dark is too dark (mean luminance well below 60).
func Dark() []byte {
	return encodePNG(draw(Size, Size, func(x, y int) int { return 5 + (x+y)%40 }))
}

// Bright is too bright (mean luminance above 200).
func Bright() []byte {
	return encodePNG(draw(Size, Size, func(x, y int) int { return 215 + (x+y)%40 }))
}

// Flat is one grey: no contrast, so blurry.
func Flat() []byte {
	return encodePNG(draw(Size, Size, func(int, int) int { return 128 }))
}

// Small is a good scene below the minimum size.
func Small() []byte {
	return encodePNG(draw(200, 200, func(x, y int) int { return 40 + (x*y)%180 }))
}

// JPEG is Scene(0) as a JPEG.
func JPEG() []byte {
	img, err := png.Decode(bytes.NewReader(Scene(0)))
	if err != nil {
		panic(err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// draw paints a grey image; lum returns 0-255 (clamped).
func draw(w, h int, lum func(x, y int) int) image.Image {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := min(255, max(0, lum(x, y)))
			img.SetGray(x, y, color.Gray{Y: uint8(v)}) //nolint:gosec // clamped to 0-255.
		}
	}
	return img
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}
