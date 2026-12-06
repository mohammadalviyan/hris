package storage

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func testClient(t *testing.T, endpoint string) *Client {
	t.Helper()
	u, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(Config{
		Endpoint: u, Region: "us-east-1", Bucket: "examplebucket",
		AccessKeyID: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.now = func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }
	return c
}

// TestPresignMatchesAWSExample checks the signer against the presigned URL
// example of the AWS Signature Version 4 documentation ("Authenticating
// Requests: Using Query Parameters").
func TestPresignMatchesAWSExample(t *testing.T) {
	c := testClient(t, "https://examplebucket.s3.amazonaws.com")
	u, exp, err := c.presign(c.cfg.Endpoint, "GET", "/test.txt", nil, nil, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	const want = "https://examplebucket.s3.amazonaws.com/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request" +
		"&X-Amz-Date=20130524T000000Z&X-Amz-Expires=86400&X-Amz-SignedHeaders=host" +
		"&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if u != want {
		t.Errorf("url\n got %s\nwant %s", u, want)
	}
	if !exp.Equal(time.Date(2013, 5, 25, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expires = %s", exp)
	}
}

func TestPresignPutSignsTypeAndLength(t *testing.T) {
	c := testClient(t, "http://localhost:9000")
	u, headers, _, err := c.PresignPut("t/e/a b.pdf", "application/pdf", 1234, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(u, "http://localhost:9000/examplebucket/t/e/a%20b.pdf?") {
		t.Errorf("url = %s", u)
	}
	if !strings.Contains(u, "X-Amz-SignedHeaders=content-length%3Bcontent-type%3Bhost") {
		t.Errorf("signed headers missing in %s", u)
	}
	if headers["Content-Type"] != "application/pdf" || len(headers) != 1 {
		t.Errorf("headers = %v", headers)
	}
}

func TestPresignGetAsksForAttachment(t *testing.T) {
	c := testClient(t, "http://localhost:9000")
	u, _, err := c.PresignGet("k", `Ijazah "S1".pdf`, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u, "response-content-disposition=attachment%3B%20filename%3D%22Ijazah%20_S1_.pdf%22") {
		t.Errorf("content disposition missing in %s", u)
	}
	if _, _, err := c.PresignGet("k", "", 8*24*time.Hour); err == nil {
		t.Error("ttl over 7 days accepted")
	}
}
