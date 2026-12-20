package jenkins

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "ci.jenkins"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindCIProvider,
		Requires:     []string{"materials"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"ci.jenkins.trigger", "ci.jenkins.query", "ci.jenkins.webhook"},
		Permissions:  []string{"material.version.create"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type plugin struct {
	settings map[string]any
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	baseURL, _ := p.settings["baseUrl"].(string)
	user, _ := p.settings["user"].(string)
	token := resolveOpt(ctx, host, p.settings["tokenRef"])
	secret := resolveOpt(ctx, host, p.settings["webhookSecretRef"])
	if secret == "" {
		secret, _ = p.settings["webhookSecret"].(string)
	}
	if baseURL == "" {
		return nil
	}
	return host.RegisterService("ci.provider."+PluginID, NewClient(baseURL, user, token, secret))
}

func resolveOpt(ctx context.Context, host kernel.PluginHost, v any) string {
	ref, _ := v.(string)
	if ref == "" {
		return ""
	}
	if secRaw, ok := host.LookupService("secrets"); ok {
		if sec, ok := secRaw.(ports.SecretStore); ok {
			if val, err := sec.Resolve(ctx, ref); err == nil {
				return val
			}
		}
	}
	return ""
}
func (p *plugin) Start(context.Context) error                       { return nil }
func (p *plugin) Health(context.Context) error                      { return nil }
func (p *plugin) Drain(context.Context) error                       { return nil }
func (p *plugin) Stop(context.Context) error                        { return nil }

// Client implements ports.CIProvider against the real Jenkins REST API.
type Client struct {
	baseURL       string
	user          string
	token         string
	webhookSecret string
	httpClient    *http.Client
}

func NewClient(baseURL, user, token, webhookSecret string) *Client {
	return &Client{
		baseURL:       strings.TrimRight(baseURL, "/"),
		user:          user,
		token:         token,
		webhookSecret: webhookSecret,
		httpClient:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) ID() string { return PluginID }

func (c *Client) Trigger(ctx context.Context, jobName string, params map[string]string) (string, error) {
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	u := fmt.Sprintf("%s/job/%s/buildWithParameters?%s", c.baseURL, url.PathEscape(jobName), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return "", err
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("jenkins trigger HTTP %d", resp.StatusCode))
	}
	loc := resp.Header.Get("Location")
	if loc != "" {
		return loc, nil
	}
	return fmt.Sprintf("jenkins-%s-%d", jobName, time.Now().Unix()), nil
}

func (c *Client) GetRun(ctx context.Context, jobName, runID string) (ports.CIRunResult, error) {
	u := fmt.Sprintf("%s/job/%s/%s/api/json", c.baseURL, url.PathEscape(jobName), url.PathEscape(runID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ports.CIRunResult{}, err
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ports.CIRunResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return ports.CIRunResult{}, kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("jenkins get run HTTP %d", resp.StatusCode))
	}
	var payload struct {
		Result string `json:"result"`
		Number int    `json:"number"`
		URL    string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ports.CIRunResult{}, err
	}
	st := "running"
	switch strings.ToUpper(payload.Result) {
	case "SUCCESS":
		st = "succeeded"
	case "FAILURE", "UNSTABLE":
		st = "failed"
	case "ABORTED":
		st = "cancelled"
	}
	return ports.CIRunResult{
		RunID:      fmt.Sprintf("%d", payload.Number),
		Status:     st,
		LogURL:     payload.URL,
		TestPassed: st == "succeeded",
	}, nil
}

func (c *Client) Cancel(ctx context.Context, jobName, runID string) error {
	u := fmt.Sprintf("%s/job/%s/%s/stop", c.baseURL, url.PathEscape(jobName), url.PathEscape(runID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(nil))
	if err != nil {
		return err
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

func (c *Client) VerifyWebhook(_ context.Context, headers map[string]string, body []byte) (string, ports.CIRunResult, error) {
	if c.webhookSecret != "" {
		sig := headers["X-Jenkins-Signature"]
		if sig == "" {
			sig = headers["x-jenkins-signature"]
		}
		mac := hmac.New(sha256.New, []byte(c.webhookSecret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return "", ports.CIRunResult{}, kernel.NewError(kernel.ErrCodeForbidden, "invalid Jenkins webhook signature")
		}
	}
	var payload struct {
		EventID    string `json:"eventId"`
		RunID      string `json:"runId"`
		Status     string `json:"status"`
		CommitSHA  string `json:"commitSha"`
		ImageRef   string `json:"imageRef"`
		Digest     string `json:"digest"`
		LogURL     string `json:"logUrl"`
		TestPassed bool   `json:"testPassed"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", ports.CIRunResult{}, err
	}
	return payload.EventID, ports.CIRunResult{
		RunID:      payload.RunID,
		Status:     payload.Status,
		CommitSHA:  payload.CommitSHA,
		ImageRef:   payload.ImageRef,
		Digest:     payload.Digest,
		LogURL:     payload.LogURL,
		TestPassed: payload.TestPassed,
	}, nil
}
