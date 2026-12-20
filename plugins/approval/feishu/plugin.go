package feishu

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "approval.feishu"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindApprovalProvider,
		Requires:     []string{"approvals"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"approval.feishu.create", "approval.feishu.verify"},
		Permissions:  []string{"approval.read"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type ApprovalRegistrar interface {
	RegisterProvider(ap ports.ApprovalProvider) error
}

type plugin struct {
	settings map[string]any
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("approvals.service")
	if !ok {
		return nil
	}
	reg, ok := raw.(ApprovalRegistrar)
	if !ok {
		return nil
	}
	baseURL, _ := p.settings["baseUrl"].(string)
	token := ""
	secret := ""
	if secRaw, ok := host.LookupService("secrets"); ok {
		if sec, ok := secRaw.(ports.SecretStore); ok {
			if ref, _ := p.settings["tenantTokenRef"].(string); ref != "" {
				token, _ = sec.Resolve(ctx, ref)
			}
			if ref, _ := p.settings["encryptKeyRef"].(string); ref != "" {
				secret, _ = sec.Resolve(ctx, ref)
			}
		}
	}
	if secret == "" {
		secret, _ = p.settings["encryptKey"].(string)
	}
	return reg.RegisterProvider(NewClient(baseURL, token, secret))
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Client implements ports.ApprovalProvider against Feishu / Lark Open Platform Approval APIs (IAM-11).
type Client struct {
	baseURL     string
	tenantToken string
	encryptKey  string
	httpClient  *http.Client
}

func NewClient(baseURL, tenantToken, encryptKey string) *Client {
	return &Client{
		baseURL:     strings.TrimRight(baseURL, "/"),
		tenantToken: tenantToken,
		encryptKey:  encryptKey,
		httpClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) ID() string                    { return PluginID }
func (c *Client) IsAuthoritativeExternal() bool { return true }

func (c *Client) Create(ctx context.Context, req ports.ApprovalRequest) (string, string, error) {
	payload, _ := json.Marshal(map[string]any{
		"approval_code": "OPSDOCK_RELEASE",
		"user_id":       req.ApplicantID,
		"form": map[string]any{
			"planId":     req.PlanID,
			"planDigest": req.PlanDigest,
			"targets":    req.Targets,
			"summary":    req.Summary,
		},
	})
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/open-apis/approval/v4/instances", bytes.NewReader(payload))
	if err != nil {
		return "", "", err
	}
	hreq.Header.Set("Content-Type", "application/json")
	if c.tenantToken != "" {
		hreq.Header.Set("Authorization", "Bearer "+c.tenantToken)
	}
	resp, err := c.httpClient.Do(hreq)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("feishu create instance failed: status %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			InstanceCode string `json:"instance_code"`
			DeepLink     string `json:"deep_link"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", err
	}
	if out.Data.InstanceCode == "" {
		return "", "", fmt.Errorf("feishu returned empty instance_code")
	}
	return out.Data.InstanceCode, out.Data.DeepLink, nil
}

func (c *Client) GetStatus(ctx context.Context, externalID string) (ports.ApprovalStatus, string, string, error) {
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/open-apis/approval/v4/instances/"+externalID, nil)
	if err != nil {
		return "", "", "", err
	}
	if c.tenantToken != "" {
		hreq.Header.Set("Authorization", "Bearer "+c.tenantToken)
	}
	resp, err := c.httpClient.Do(hreq)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", "", "", fmt.Errorf("feishu get status failed: %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Status     string `json:"status"`
			ApproverID string `json:"approver_id"`
			Reason     string `json:"reason"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", "", err
	}
	return mapFeishuStatus(out.Data.Status), out.Data.ApproverID, out.Data.Reason, nil
}

func (c *Client) VerifyEvent(_ context.Context, headers map[string]string, body []byte) (string, string, ports.ApprovalStatus, string, error) {
	if c.encryptKey != "" {
		sig := headers["X-Lark-Signature"]
		if sig == "" {
			sig = headers["x-lark-signature"]
		}
		mac := hmac.New(sha256.New, []byte(c.encryptKey))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return "", "", "", "", kernel.NewError(kernel.ErrCodeUnauthorized, "invalid feishu webhook signature")
		}
	}
	var ev struct {
		Header struct {
			EventID string `json:"event_id"`
		} `json:"header"`
		Event struct {
			InstanceCode string `json:"instance_code"`
			Status       string `json:"status"`
			ApproverID   string `json:"approver_id"`
		} `json:"event"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		return "", "", "", "", err
	}
	return ev.Header.EventID, ev.Event.InstanceCode, mapFeishuStatus(ev.Event.Status), ev.Event.ApproverID, nil
}

func (c *Client) Cancel(ctx context.Context, externalID string) error {
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/open-apis/approval/v4/instances/"+externalID+"/cancel", nil)
	if err != nil {
		return err
	}
	if c.tenantToken != "" {
		hreq.Header.Set("Authorization", "Bearer "+c.tenantToken)
	}
	resp, err := c.httpClient.Do(hreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("feishu cancel failed: %d", resp.StatusCode)
	}
	return nil
}

func mapFeishuStatus(s string) ports.ApprovalStatus {
	switch strings.ToUpper(s) {
	case "APPROVED":
		return ports.ApprovalApproved
	case "REJECTED":
		return ports.ApprovalRejected
	case "CANCELED", "WITHDRAWN":
		return ports.ApprovalWithdrawn
	case "EXPIRED":
		return ports.ApprovalExpired
	default:
		return ports.ApprovalPending
	}
}
