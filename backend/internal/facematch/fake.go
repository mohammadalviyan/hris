package facematch

import (
	"context"
	"errors"
	"image"
	"math"
	"math/bits"
)

// Fake is the development and test provider. It finds no faces: quality
// comes from simple image statistics and "identity" from an 8×8 average
// hash of the whole photo, so the same scene matches and a very different
// one does not. Deterministic, no network, keeps nothing.
//
// Rules, for tests and for trying the flow in a browser:
//   - mean luminance below 60 → too_dark, above 200 → too_bright;
//   - luminance standard deviation below 12 (flat image) → blurry;
//   - the left or right photo differing from the front photo in more than
//     32 of 64 hash bits → different_person;
//   - Verify scores 1 − (hamming distance to the closest pose hash)/64;
//   - liveness passes when the evidence is not empty.
type Fake struct{}

// NewFake returns the fake provider.
func NewFake() Fake { return Fake{} }

// Fake thresholds.
const (
	fakeMinMean        = 60
	fakeMaxMean        = 200
	fakeMinStdDev      = 12
	fakeMaxPoseHamming = 32
	fakeTemplateFormat = 0x01
	fakeTemplateSize   = 1 + 8*3
)

var errFakeTemplate = errors.New("facematch: not a fake template")

// Name implements Provider.
func (Fake) Name() string { return ProviderFake }

// Enroll implements Provider.
func (Fake) Enroll(_ context.Context, images []Image) (Enrollment, error) {
	out := Enrollment{Poses: make([]PoseResult, len(images))}
	hashes := make([]uint64, len(images))
	decoded := make([]bool, len(images))
	frontIdx := -1
	for i, im := range images {
		res := PoseResult{Pose: im.Pose, Issues: []Issue{}}
		img, issue := Decode(im.Data)
		if issue != "" {
			res.Issues = append(res.Issues, issue)
		}
		if img != nil {
			st := luminanceStats(img)
			q := fakeQuality(st)
			res.Quality = &q
			if st.mean < fakeMinMean {
				res.Issues = append(res.Issues, IssueTooDark)
			} else if st.mean > fakeMaxMean {
				res.Issues = append(res.Issues, IssueTooBright)
			}
			if st.stdDev < fakeMinStdDev {
				res.Issues = append(res.Issues, IssueBlurry)
			}
			hashes[i], decoded[i] = averageHash(img), true
			if im.Pose == PoseFront {
				frontIdx = i
			}
		}
		out.Poses[i] = res
	}
	if frontIdx >= 0 {
		for i := range images {
			if i == frontIdx || !decoded[i] {
				continue
			}
			if bits.OnesCount64(hashes[i]^hashes[frontIdx]) > fakeMaxPoseHamming {
				out.Poses[i].Issues = append(out.Poses[i].Issues, IssueDifferentPerson)
			}
		}
	}

	quality := 100
	for _, p := range out.Poses {
		if !p.Accepted() || p.Quality == nil {
			return out, nil
		}
		quality = min(quality, *p.Quality)
	}
	if len(images) == 0 {
		return out, nil
	}
	tpl := make([]byte, 0, 1+8*len(images))
	tpl = append(tpl, fakeTemplateFormat)
	for _, h := range hashes {
		for s := 56; s >= 0; s -= 8 {
			tpl = append(tpl, byte(h>>s))
		}
	}
	out.Template, out.Quality = tpl, quality
	return out, nil
}

// Verify implements Provider.
func (Fake) Verify(_ context.Context, template []byte, probe Image, liveness Liveness) (Verification, error) {
	if len(template) < 9 || template[0] != fakeTemplateFormat || (len(template)-1)%8 != 0 {
		return Verification{}, errFakeTemplate
	}
	v := Verification{LivenessPassed: len(liveness.Data) > 0, Issues: []Issue{}}
	img, issue := Decode(probe.Data)
	if issue != "" {
		v.Issues = append(v.Issues, issue)
	}
	if img == nil {
		return v, nil
	}
	h := averageHash(img)
	best := 64
	for i := 1; i+8 <= len(template); i += 8 {
		var t uint64
		for _, b := range template[i : i+8] {
			t = t<<8 | uint64(b)
		}
		best = min(best, bits.OnesCount64(h^t))
	}
	v.Score = 1 - float64(best)/64
	return v, nil
}

// Delete implements Provider; the fake keeps nothing.
func (Fake) Delete(context.Context, string) error { return nil }

type lumStats struct{ mean, stdDev float64 }

// luminanceStats samples at most 128×128 points of img.
func luminanceStats(img image.Image) lumStats {
	b := img.Bounds()
	stepX, stepY := max(1, b.Dx()/128), max(1, b.Dy()/128)
	var sum, sumSq, n float64
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			l := luminance(img, x, y)
			sum += l
			sumSq += l * l
			n++
		}
	}
	mean := sum / n
	return lumStats{mean: mean, stdDev: math.Sqrt(max(0, sumSq/n-mean*mean))}
}

// fakeQuality scores 0-100 from brightness (best at mid grey) and
// contrast (full at a standard deviation of 50).
func fakeQuality(st lumStats) int {
	brightness := 100 - math.Abs(st.mean-128)*100/128
	contrast := math.Min(100, st.stdDev*2)
	return int(math.Round(math.Max(0, math.Min(100, (brightness+contrast)/2))))
}

// averageHash is the 64-bit average hash: the image in 8×8 blocks, one bit
// per block brighter than the mean of all blocks.
func averageHash(img image.Image) uint64 {
	b := img.Bounds()
	var blocks [64]float64
	for by := range 8 {
		for bx := range 8 {
			x0, x1 := b.Min.X+bx*b.Dx()/8, b.Min.X+(bx+1)*b.Dx()/8
			y0, y1 := b.Min.Y+by*b.Dy()/8, b.Min.Y+(by+1)*b.Dy()/8
			stepX, stepY := max(1, (x1-x0)/8), max(1, (y1-y0)/8)
			var sum, n float64
			for y := y0; y < y1; y += stepY {
				for x := x0; x < x1; x += stepX {
					sum += luminance(img, x, y)
					n++
				}
			}
			if n > 0 {
				blocks[by*8+bx] = sum / n
			}
		}
	}
	var mean float64
	for _, v := range blocks {
		mean += v
	}
	mean /= 64
	var h uint64
	for i, v := range blocks {
		if v > mean {
			h |= 1 << (63 - i)
		}
	}
	return h
}

// luminance is the Rec. 601 luma of the pixel, 0-255.
func luminance(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}
