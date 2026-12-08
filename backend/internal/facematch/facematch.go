// Package facematch is the adapter between the attendance module and a
// face matching provider (docs/02-architecture.md). The attendance module
// only sees Provider: a vendor with an Indonesian data center (open
// question #5 in docs/08-open-questions.md) replaces the fake without
// touching it.
//
// A provider turns the three enrollment photos into a template and later
// compares a clock-in photo with that template. Photos never leave the
// request: the caller keeps only the template, sealed with fieldcrypt, and
// the provider reference when the vendor keeps its own copy.
//
// The fake provider (Fake) is for development and tests. It needs no
// network, is deterministic, and refuses to run in production (New).
package facematch

import (
	"context"
	"errors"
	"fmt"
)

// Pose is one of the three enrollment photos.
type Pose string

// Enrollment poses, in the order the API takes them.
const (
	PoseFront Pose = "front"
	PoseLeft  Pose = "left"
	PoseRight Pose = "right"
)

// Poses are the poses an enrollment needs, in order.
var Poses = []Pose{PoseFront, PoseLeft, PoseRight}

// Issue is why a photo is not good enough. The values are the stable
// FaceIssueCode of the API contract.
type Issue string

// Issues a provider may report. A provider need not use every one.
const (
	IssueTooLarge        Issue = "too_large"
	IssueInvalidFormat   Issue = "invalid_format"
	IssueTooSmall        Issue = "too_small"
	IssueTooDark         Issue = "too_dark"
	IssueTooBright       Issue = "too_bright"
	IssueBlurry          Issue = "blurry"
	IssueNoFace          Issue = "no_face"
	IssueMultipleFaces   Issue = "multiple_faces"
	IssueFaceTooSmall    Issue = "face_too_small"
	IssueFaceNotCentered Issue = "face_not_centered"
	IssueWrongPose       Issue = "wrong_pose"
	IssueDifferentPerson Issue = "different_person"
)

// Image is one photo as received, never stored.
type Image struct {
	Pose Pose
	Data []byte
}

// PoseResult is the assessment of one enrollment photo.
type PoseResult struct {
	Pose Pose
	// Quality is 0-100, nil when the photo could not be read.
	Quality *int
	Issues  []Issue
}

// Accepted reports whether the photo has no issue.
func (r PoseResult) Accepted() bool { return len(r.Issues) == 0 }

// Enrollment is the result of Provider.Enroll.
type Enrollment struct {
	// Poses has one result per input image, in input order.
	Poses []PoseResult
	// Template is the provider's face template, set only when every pose
	// is accepted. The caller stores it encrypted and never sends it.
	Template []byte
	// Ref is the provider's own reference when it keeps a copy of the
	// template (deleted with Provider.Delete); empty otherwise.
	Ref string
	// Quality is the lowest pose quality when the template is set.
	Quality int
}

// Accepted reports whether a template was made.
func (e Enrollment) Accepted() bool { return e.Template != nil }

// Liveness is the evidence the browser collected that a live person is in
// front of the camera (method and payload depend on the provider, see
// docs/08-open-questions.md #5).
type Liveness struct {
	Method string
	Data   []byte
}

// Verification is the result of Provider.Verify.
type Verification struct {
	// Score is the similarity of the probe to the template, 0-1. The
	// threshold is the caller's (configurable per tenant in HRIS-016).
	Score          float64
	LivenessPassed bool
	// Issues are problems with the probe photo itself (e.g. too dark).
	Issues []Issue
}

// Provider is a face matching provider. Implementations must be safe for
// concurrent use and must not keep the images they are given.
type Provider interface {
	// Name is stored with each template (face_enrollments.provider), so a
	// template is only used with the provider that made it.
	Name() string
	// Enroll assesses the photos (one per pose) and, when all are good
	// enough, returns a template. A rejected enrollment is not an error.
	Enroll(ctx context.Context, images []Image) (Enrollment, error)
	// Verify compares a clock-in photo with a template.
	Verify(ctx context.Context, template []byte, probe Image, liveness Liveness) (Verification, error)
	// Delete removes the provider's own copy named by ref (Enrollment.Ref).
	// Providers that keep nothing return nil.
	Delete(ctx context.Context, ref string) error
}

// Provider names accepted by New (FACEMATCH_PROVIDER).
const (
	// ProviderNone turns face matching off: enrollment answers 503.
	ProviderNone = ""
	// ProviderFake is the deterministic fake for development and tests.
	ProviderFake = "fake"
)

// Errors of New and Check.
var (
	ErrUnknownProvider  = errors.New("facematch: unknown provider")
	ErrFakeInProduction = errors.New("facematch: the fake provider is not allowed in production")
)

// Check validates a provider name for the environment appEnv
// ("development" or "production"): the fake provider is refused outside
// development, so a production deploy cannot verify faces with it.
func Check(name, appEnv string) error {
	switch name {
	case ProviderNone:
		return nil
	case ProviderFake:
		if appEnv != "development" {
			return fmt.Errorf("%w (APP_ENV=%s)", ErrFakeInProduction, appEnv)
		}
		return nil
	default:
		return fmt.Errorf("%w %q: want %q or empty", ErrUnknownProvider, name, ProviderFake)
	}
}

// New returns the provider called name, or nil for ProviderNone. It
// applies Check first.
func New(name, appEnv string) (Provider, error) {
	if err := Check(name, appEnv); err != nil {
		return nil, err
	}
	if name == ProviderFake {
		return NewFake(), nil
	}
	return nil, nil
}
