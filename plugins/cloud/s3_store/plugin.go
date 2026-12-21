package s3_store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "cloud.s3"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindDataSource,
		Requires:     []string{"cloudops"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"cloud.s3"},
		Permissions:  []string{"cloud.read", "cloud.write"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error { return nil }
func (f *Factory) New(cfg map[string]any) (kernel.Plugin, error) {
	region := "us-east-1"
	if r, ok := cfg["region"].(string); ok && strings.TrimSpace(r) != "" {
		region = strings.TrimSpace(r)
	}
	return &plugin{region: region}, nil
}

type ObjectStorageRegistrar interface {
	RegisterObjectStorage(c ports.ObjectStorageClient)
}

type plugin struct {
	region string
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("cloudops.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(ObjectStorageRegistrar); ok {
		reg.RegisterObjectStorage(NewClientWithRegion(p.region))
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Client implements a pure-Go AWS SigV4 S3/MinIO HTTP client (CLD-06) with zero external SDK dependencies.
type Client struct {
	httpClient *http.Client
	region     string
}

func NewClient() *Client {
	return NewClientWithRegion("us-east-1")
}

func NewClientWithRegion(region string) *Client {
	if strings.TrimSpace(region) == "" {
		region = "us-east-1"
	}
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		region:     strings.TrimSpace(region),
	}
}

func (c *Client) ID() string { return PluginID }

func (c *Client) doSigV4(ctx context.Context, method, endpoint, accessKey, secretKey, path string, body []byte) (*http.Response, error) {
	base := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	region := c.region
	if parsed, err := url.Parse(base); err == nil {
		if qr := strings.TrimSpace(parsed.Query().Get("region")); qr != "" {
			region = qr
			parsed.RawQuery = ""
			base = strings.TrimRight(parsed.String(), "/")
		}
	}
	canonURI := encodeS3Path(path)
	fullURL := base + canonURI

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(body)

	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	if len(body) > 0 {
		req.ContentLength = int64(len(body))
	}

	host := req.URL.Host
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		method,
		canonURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(secretKey, dateStamp, region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, signature)
	req.Header.Set("Authorization", authHeader)

	return c.httpClient.Do(req)
}

type listBucketsXML struct {
	Buckets []struct {
		Name string `xml:"Name"`
	} `xml:"Buckets>Bucket"`
}

func (c *Client) ListBuckets(ctx context.Context, endpoint, accessKey, secretKey string) ([]string, error) {
	resp, err := c.doSigV4(ctx, http.MethodGet, endpoint, accessKey, secretKey, "/", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 ListBuckets status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed listBucketsXML
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("parse s3 ListBuckets XML: %w", err)
	}
	names := make([]string, 0, len(parsed.Buckets))
	for _, b := range parsed.Buckets {
		names = append(names, b.Name)
	}
	return names, nil
}

func (c *Client) CreateBucket(ctx context.Context, endpoint, accessKey, secretKey, bucket string) error {
	resp, err := c.doSigV4(ctx, http.MethodPut, endpoint, accessKey, secretKey, "/"+bucket, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusConflict {
		return nil
	}
	return fmt.Errorf("s3 CreateBucket %s status %d: %s", bucket, resp.StatusCode, strings.TrimSpace(string(raw)))
}

func (c *Client) PutObject(ctx context.Context, endpoint, accessKey, secretKey, bucket, key string, body []byte) error {
	resp, err := c.doSigV4(ctx, http.MethodPut, endpoint, accessKey, secretKey, "/"+bucket+"/"+strings.TrimPrefix(key, "/"), body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("s3 PutObject %s/%s status %d: %s", bucket, key, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (c *Client) GetObject(ctx context.Context, endpoint, accessKey, secretKey, bucket, key string) ([]byte, error) {
	resp, err := c.doSigV4(ctx, http.MethodGet, endpoint, accessKey, secretKey, "/"+bucket+"/"+strings.TrimPrefix(key, "/"), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("s3 GetObject %s/%s status %d: %s", bucket, key, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, nil
}

func encodeS3Path(path string) string {
	if path == "" || path == "/" {
		return "/"
	}
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return "/" + strings.Join(segs, "/")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func deriveSigningKey(secretKey, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}
