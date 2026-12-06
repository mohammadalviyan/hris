// Package storage talks to the S3-compatible object storage that holds
// employee files (MinIO in development, an S3-compatible service in an
// Indonesian region in production).
//
// The API never streams file bodies: browsers upload and download directly
// with presigned URLs (AWS Signature Version 4, query-string form), so
// request bodies stay under the 1 MiB API limit. The server only signs URLs,
// checks that an uploaded object exists (Stat) and creates the bucket in
// development (EnsureBucket). Requests use path-style URLs
// (endpoint/bucket/key), which MinIO and S3 both accept.
package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Config configures a Client.
type Config struct {
	// Endpoint is where the server reaches the storage, e.g.
	// http://localhost:9000.
	Endpoint *url.URL
	// PublicEndpoint is the origin put in presigned URLs for browsers; it
	// defaults to Endpoint. The signature covers the host, so it must be the
	// host the browser sends.
	PublicEndpoint *url.URL
	Region         string
	Bucket         string
	AccessKeyID    string
	SecretKey      string
}

// Errors callers may branch on.
var (
	// ErrNotFound means the object does not exist.
	ErrNotFound = errors.New("storage: object not found")
	// ErrDisabled means no storage is configured.
	ErrDisabled = errors.New("storage: not configured")
)

// ObjectInfo describes a stored object.
type ObjectInfo struct {
	Size        int64
	ContentType string
}

// Client signs URLs for one bucket. It is safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client
	now  func() time.Time
}

// New returns a client for cfg.
func New(cfg Config) (*Client, error) {
	if cfg.Endpoint == nil || cfg.Endpoint.Host == "" {
		return nil, errors.New("storage: endpoint is required")
	}
	if cfg.Bucket == "" || cfg.Region == "" || cfg.AccessKeyID == "" || cfg.SecretKey == "" {
		return nil, errors.New("storage: bucket, region, access key and secret key are required")
	}
	if cfg.PublicEndpoint == nil {
		cfg.PublicEndpoint = cfg.Endpoint
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: 10 * time.Second}, now: time.Now}, nil
}

// PresignPut returns a URL that accepts one PUT of exactly size bytes with
// the given content type for ttl, and the headers the client must send.
// Content-Length is signed, so a different size is refused by the storage;
// browsers set it from the body.
func (c *Client) PresignPut(key, contentType string, size int64, ttl time.Duration) (string, map[string]string, time.Time, error) {
	headers := map[string]string{"content-type": contentType, "content-length": strconv.FormatInt(size, 10)}
	u, exp, err := c.presign(c.cfg.PublicEndpoint, http.MethodPut, c.objectPath(key), nil, headers, ttl)
	return u, map[string]string{"Content-Type": contentType}, exp, err
}

// PresignGet returns a URL that downloads the object for ttl. A non-empty
// fileName asks the storage to answer with Content-Disposition attachment.
func (c *Client) PresignGet(key, fileName string, ttl time.Duration) (string, time.Time, error) {
	var q url.Values
	if fileName != "" {
		q = url.Values{"response-content-disposition": {contentDisposition(fileName)}}
	}
	return c.presign(c.cfg.PublicEndpoint, http.MethodGet, c.objectPath(key), q, nil, ttl)
}

// Stat returns the size and content type of an object, or ErrNotFound.
func (c *Client) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	u, _, err := c.presign(c.cfg.Endpoint, http.MethodHead, c.objectPath(key), nil, nil, time.Minute)
	if err != nil {
		return ObjectInfo{}, err
	}
	resp, err := c.do(ctx, http.MethodHead, u)
	if err != nil {
		return ObjectInfo{}, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return ObjectInfo{Size: resp.ContentLength, ContentType: resp.Header.Get("Content-Type")}, nil
	case http.StatusNotFound:
		return ObjectInfo{}, ErrNotFound
	default:
		return ObjectInfo{}, fmt.Errorf("storage: head object: status %d", resp.StatusCode)
	}
}

// EnsureBucket creates the bucket when it does not exist. Meant for
// development; production buckets are provisioned with their encryption and
// lifecycle settings.
func (c *Client) EnsureBucket(ctx context.Context) error {
	path := "/" + c.cfg.Bucket
	u, _, err := c.presign(c.cfg.Endpoint, http.MethodHead, path, nil, nil, time.Minute)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodHead, u)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	u, _, err = c.presign(c.cfg.Endpoint, http.MethodPut, path, nil, nil, time.Minute)
	if err != nil {
		return err
	}
	resp, err = c.do(ctx, http.MethodPut, u)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("storage: create bucket %s: status %d", c.cfg.Bucket, resp.StatusCode)
	}
	return nil
}

// reply is what the client reads of a storage response; the body is
// never needed.
type reply struct {
	StatusCode    int
	ContentLength int64
	Header        http.Header
}

func (c *Client) do(ctx context.Context, method, u string) (reply, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return reply{}, fmt.Errorf("storage: request: %w", err)
	}
	resp, err := c.http.Do(req) //nolint:gosec // G704: the URL is built from configuration, not input
	if err != nil {
		return reply{}, fmt.Errorf("storage: %s: %w", strings.ToLower(method), err)
	}
	_ = resp.Body.Close()
	return reply{StatusCode: resp.StatusCode, ContentLength: resp.ContentLength, Header: resp.Header}, nil
}

func (c *Client) objectPath(key string) string { return "/" + c.cfg.Bucket + "/" + key }

// presign signs method on path with AWS Signature Version 4 in the query
// string (UNSIGNED-PAYLOAD). headers are lower-case names the request must
// carry with exactly these values; host is always signed.
func (c *Client) presign(endpoint *url.URL, method, path string, query url.Values, headers map[string]string, ttl time.Duration) (string, time.Time, error) {
	if ttl < time.Second || ttl > 7*24*time.Hour {
		return "", time.Time{}, fmt.Errorf("storage: ttl %s out of range", ttl)
	}
	now := c.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	scope := day + "/" + c.cfg.Region + "/s3/aws4_request"

	signed := map[string]string{"host": endpoint.Host}
	for k, v := range headers {
		signed[strings.ToLower(k)] = v
	}
	names := make([]string, 0, len(signed))
	for k := range signed {
		names = append(names, k)
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, k := range names {
		canonHeaders.WriteString(k + ":" + strings.TrimSpace(signed[k]) + "\n")
	}
	signedHeaders := strings.Join(names, ";")

	q := url.Values{}
	for k, vs := range query {
		q[k] = vs
	}
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", c.cfg.AccessKeyID+"/"+scope)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", strconv.Itoa(int(ttl/time.Second)))
	q.Set("X-Amz-SignedHeaders", signedHeaders)

	canonPath := escapePath(path)
	canonQuery := canonicalQuery(q)
	canonRequest := strings.Join([]string{
		method, canonPath, canonQuery, canonHeaders.String(), signedHeaders, "UNSIGNED-PAYLOAD",
	}, "\n")
	digest := sha256.Sum256([]byte(canonRequest))
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(digest[:])

	key := hmacSHA256([]byte("AWS4"+c.cfg.SecretKey), day)
	key = hmacSHA256(key, c.cfg.Region)
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(key, stringToSign))

	u := endpoint.Scheme + "://" + endpoint.Host + canonPath + "?" + canonQuery + "&X-Amz-Signature=" + signature
	return u, now.Add(ttl), nil
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

// canonicalQuery sorts by name and escapes names and values the SigV4 way.
func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string(nil), q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, escape(k, true)+"="+escape(v, true))
		}
	}
	return strings.Join(parts, "&")
}

func escapePath(p string) string { return escape(p, false) }

// escape percent-encodes every byte except the unreserved characters
// (A-Z a-z 0-9 - _ . ~), and keeps '/' when encodeSlash is false.
func escape(s string, encodeSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9',
			ch == '-', ch == '_', ch == '.', ch == '~':
			b.WriteByte(ch)
		case ch == '/' && !encodeSlash:
			b.WriteByte(ch)
		default:
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

// contentDisposition is an attachment header with the file name in ASCII
// (other characters replaced) and in RFC 5987 form.
func contentDisposition(name string) string {
	var ascii strings.Builder
	for _, r := range name {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			ascii.WriteByte('_')
			continue
		}
		ascii.WriteRune(r)
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii.String(), escape(name, true))
}
