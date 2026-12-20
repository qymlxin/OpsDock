package dingtalk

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

const PluginID = "approval.dingtalk"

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
		Capabilities: []string{"approval.dingtalk.create", "approval.dingtalk.verify"},
		Permissions:  []string{"approval.read"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type plugin struct {
	settings map[string]any
}

type ApprovalRegistrar interface {
	RegisterProvider(ap ports.ApprovalProvider) error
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
			if ref, _ := p.settings["accessTokenRef"].(string); ref != "" {
				token, _ = sec.Resolve(ctx, ref)
			}
			if ref, _ := p.settings["callbackSecretRef"].(string); ref != "" {
				secret, _ = sec.Resolve(ctx, ref)
			}
		}
	}
	if secret == "" {
		secret, _ = p.settings["callbackSecret"].(string)
	}
	return reg.RegisterProvider(NewClient(baseURL, token, secret))
}
func (p *plugin) Start(context.Context) error                       { return nil }
func (p *plugin) Health(context.Context) error                      { return nil }
func (p *plugin) Drain(context.Context) error                       { return nil }
func (p *plugin) Stop(context.Context) error                        { return nil }

// Client implements ports.ApprovalProvider against DingTalk OA workflow APIs.
type Client struct {
	baseURL        string
	accessToken    string
	callbackSecret string
	httpClient     *http.Client
}

func NewClient(baseURL, accessToken, callbackSecret string) *Client {
	return &Client{
		baseURL:        strings.TrimRight(baseURL, "/"),
		accessToken:    accessToken,
		callbackSecret: callbackSecret,
		httpClient:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) ID() string                    { return PluginID }
func (c *Client) IsAuthoritativeExternal() bool { return true }

func (c *Client) Create(ctx context.Context, req ports.ApprovalRequest) (string, string, error) {
	body, _ := json.Marshal(map[string]any{
		"planId":      req.PlanID,
		"planDigest":  req.PlanDigest,
		"applicantId": req.ApplicantID,
		"targets":     req.Targets,
		"summary":     req.Summary,
	})
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1.0/workflow/processInstances", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	hreq.Header.Set("Content-Type", "application/json")
	if c.accessToken != "" {
		hreq.Header.Set("x-acs-dingtalk-access-token", c.accessToken)
	}
	resp, err := c.httpClient.Do(hreq)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", "", kernel.NewError(kernel.ErrCodeUnavailable, fmt.Sprintf("dingtalk create HTTP %d", resp.StatusCode))
	}
	var out struct {
		InstanceID string `json:"instanceId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", err
	}
	return out.InstanceID, fmt.Sprintf("dingtalk://dingtalkclient/page/link?instanceId=%s", out.InstanceID), nil
}

func (c *Client) GetStatus(ctx context.Context, externalID string) (ports.ApprovalStatus, string, string, error) {
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1.0/workflow/processInstances/"+externalID, nil)
	if err != nil {
		return "", "", "", err
	}
	if c.accessToken != "" {
		hreq.Header.Set("x-acs-dingtalk-access-token", c.accessToken)
	}
	resp, err := c.httpClient.Do(hreq)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	var out struct {
		Status     string `json:"status"`
		Result     string `json:"result"`
		ApproverID string `json:"approverId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", "", "", err
	}
	if strings.ToUpper(out.Status) != "COMPLETED" {
		return ports.ApprovalPending, "", out.Status, nil
	}
	if strings.ToLower(out.Result) == "agree" {
		return ports.ApprovalApproved, out.ApproverID, "agree", nil
	}
	return ports.ApprovalRejected, out.ApproverID, out.Result, nil
}

func (c *Client) VerifyEvent(_ context.Context, headers map[string]string, body []byte) (string, string, ports.ApprovalStatus, string, error) {
	if c.callbackSecret != "" {
		sig := headers["X-Dingtalk-Signature"]
		if sig == "" {
			sig = headers["x-dingtalk-signature"]
		}
		mac := hmac.New(sha256.New, []byte(c.callbackSecret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(expected)) {
			return "", "", "", "", kernel.NewError(kernel.ErrCodeForbidden, "invalid DingTalk callback signature")
		}
	}
	var payload struct {
		EventID           string `json:"eventId"`
		ProcessInstanceID string `json:"processInstanceId"`
		Type              string `json:"type"`   // finish = terminal; tasks = node-level only
		Result            string `json:"result"` // agree | refuse
		StaffID           string `json:"staffId"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", "", "", err
	}
	// Node-level events MUST NOT be treated as terminal approval (A4 / ARC-17)!
	if strings.ToLower(payload.Type) != "finish" {
		return payload.EventID, payload.ProcessInstanceID, ports.ApprovalPending, payload.StaffID, nil
	}
	st := ports.ApprovalRejected
	if strings.ToLower(payload.Result) == "agree" {
		st = ports.ApprovalApproved
	}
	return payload.EventID, payload.ProcessInstanceID, st, payload.StaffID, nil
}

func (c *Client) Cancel(_ context.Context, _ string) error {
	return nil
}
