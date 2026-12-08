package facematch_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/facematch/facematchtest"
)

func poses(front, left, right []byte) []facematch.Image {
	return []facematch.Image{
		{Pose: facematch.PoseFront, Data: front},
		{Pose: facematch.PoseLeft, Data: left},
		{Pose: facematch.PoseRight, Data: right},
	}
}

func TestCheckRefusesFakeInProduction(t *testing.T) {
	for _, tc := range []struct {
		name, env string
		want      error
	}{
		{facematch.ProviderFake, "development", nil},
		{facematch.ProviderFake, "production", facematch.ErrFakeInProduction},
		{facematch.ProviderFake, "", facematch.ErrFakeInProduction},
		{facematch.ProviderNone, "production", nil},
		{"acme", "development", facematch.ErrUnknownProvider},
	} {
		if err := facematch.Check(tc.name, tc.env); !errors.Is(err, tc.want) {
			t.Errorf("Check(%q, %q) = %v, want %v", tc.name, tc.env, err, tc.want)
		}
		p, err := facematch.New(tc.name, tc.env)
		if !errors.Is(err, tc.want) {
			t.Errorf("New(%q, %q) error = %v, want %v", tc.name, tc.env, err, tc.want)
		}
		if err == nil && (p == nil) != (tc.name == facematch.ProviderNone) {
			t.Errorf("New(%q, %q) = %v", tc.name, tc.env, p)
		}
	}
}

func TestFakeEnrollAndVerify(t *testing.T) {
	fake := facematch.NewFake()
	ctx := t.Context()
	en, err := fake.Enroll(ctx, poses(facematchtest.Scene(0), facematchtest.Scene(-20), facematchtest.Scene(20)))
	if err != nil {
		t.Fatal(err)
	}
	if !en.Accepted() || en.Quality <= 0 || en.Quality > 100 || len(en.Poses) != 3 {
		t.Fatalf("enroll = %+v, want a template with quality", en)
	}
	for _, p := range en.Poses {
		if !p.Accepted() || p.Quality == nil {
			t.Errorf("pose %s: %+v", p.Pose, p)
		}
	}
	// Deterministic.
	again, _ := fake.Enroll(ctx, poses(facematchtest.Scene(0), facematchtest.Scene(-20), facematchtest.Scene(20)))
	if !bytes.Equal(again.Template, en.Template) {
		t.Error("same photos gave another template")
	}

	same, err := fake.Verify(ctx, en.Template, facematch.Image{Data: facematchtest.Scene(5)}, facematch.Liveness{Data: []byte("blink")})
	if err != nil || same.Score < 0.9 || !same.LivenessPassed {
		t.Errorf("verify same scene = %+v, %v; want score ≥ 0.9 and liveness", same, err)
	}
	other, err := fake.Verify(ctx, en.Template, facematch.Image{Data: facematchtest.Other()}, facematch.Liveness{})
	if err != nil || other.Score > 0.6 || other.LivenessPassed {
		t.Errorf("verify other = %+v, %v; want a low score and no liveness", other, err)
	}
	if _, err := fake.Verify(ctx, []byte("x"), facematch.Image{Data: facematchtest.Scene(0)}, facematch.Liveness{}); err == nil {
		t.Error("verify with a foreign template: want an error")
	}
}

func TestFakeRejectsPoorPhotos(t *testing.T) {
	fake := facematch.NewFake()
	for _, tc := range []struct {
		name  string
		photo []byte
		want  facematch.Issue
	}{
		{"dark", facematchtest.Dark(), facematch.IssueTooDark},
		{"bright", facematchtest.Bright(), facematch.IssueTooBright},
		{"flat", facematchtest.Flat(), facematch.IssueBlurry},
		{"small", facematchtest.Small(), facematch.IssueTooSmall},
		{"other person", facematchtest.Other(), facematch.IssueDifferentPerson},
		{"not an image", []byte("hello, this is text"), facematch.IssueInvalidFormat},
		{"too large", append(facematchtest.Scene(0), make([]byte, facematch.MaxImageBytes)...), facematch.IssueTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			en, err := fake.Enroll(t.Context(), poses(facematchtest.Scene(0), tc.photo, facematchtest.Scene(20)))
			if err != nil {
				t.Fatal(err)
			}
			if en.Accepted() || en.Template != nil {
				t.Fatal("enrollment accepted, want rejected")
			}
			if !en.Poses[0].Accepted() || !en.Poses[2].Accepted() {
				t.Errorf("good poses rejected: %+v", en.Poses)
			}
			if !slices.Contains(en.Poses[1].Issues, tc.want) {
				t.Errorf("issues = %v, want %s", en.Poses[1].Issues, tc.want)
			}
		})
	}
}

func TestDecodeFormats(t *testing.T) {
	if img, issue := facematch.Decode(facematchtest.JPEG()); img == nil || issue != "" {
		t.Errorf("jpeg: %v", issue)
	}
	// A PNG header with garbage after it.
	if _, issue := facematch.Decode([]byte("\x89PNG\r\n\x1a\nnot really")); issue != facematch.IssueInvalidFormat {
		t.Errorf("broken png: %v", issue)
	}
}
