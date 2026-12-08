package attendance

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/facematch/facematchtest"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func TestReadFacePhotos(t *testing.T) {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for name, data := range map[string][]byte{
		"front": facematchtest.Scene(0), "left": facematchtest.Scene(-20), "other": []byte("x"),
	} {
		w, err := mw.CreateFormFile(name, name+".png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	big, _ := mw.CreateFormFile("right", "right.jpg")
	_, _ = big.Write(make([]byte, facematch.MaxImageBytes+100))
	_ = mw.Close()

	photos, err := readFacePhotos(multipart.NewReader(&b, mw.Boundary()))
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) != 3 || !bytes.Equal(photos[facematch.PoseFront], facematchtest.Scene(0)) {
		t.Fatalf("photos = %d parts", len(photos))
	}
	// Read one byte past the limit, so the provider reports too_large.
	if n := len(photos[facematch.PoseRight]); n != facematch.MaxImageBytes+1 {
		t.Errorf("right part = %d bytes, want %d", n, facematch.MaxImageBytes+1)
	}
}

// TestRejectedPosesProblem: the 422 body carries errors[] per pose and the
// assessment of every pose (FaceEnrollmentProblem).
func TestRejectedPosesProblem(t *testing.T) {
	q := int32(12)
	err := rejectedPoses([]httpapi.FacePose{
		{Pose: httpapi.FacePoseCodeFront, Accepted: true, Quality: &q, Issues: []httpapi.FaceIssueCode{}},
		{Pose: httpapi.FacePoseCodeLeft, Quality: &q, Issues: []httpapi.FaceIssueCode{httpapi.FaceIssueCodeTooDark, httpapi.FaceIssueCodeBlurry}},
		{Pose: httpapi.FacePoseCodeRight, Issues: []httpapi.FaceIssueCode{httpapi.FaceIssueCodeInvalidFormat}},
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/me/face-enrollments", nil)
	httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(io.Discard, nil))).WriteError(rec, req, err)
	var p httpapi.FaceEnrollmentProblem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnprocessableEntity || p.Type != httpapi.ProblemTypeValidation || p.Poses == nil || len(*p.Poses) != 3 ||
		p.Errors == nil || len(*p.Errors) != 3 {
		t.Fatalf("problem = %d %s", rec.Code, rec.Body)
	}
	for _, fe := range *p.Errors {
		if fe.Message == "" || (fe.Field != "left" && fe.Field != "right") {
			t.Errorf("field error = %+v", fe)
		}
	}
}
