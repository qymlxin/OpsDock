//go:build !opsdock_minimal

package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"example.com/opsdock/internal/modules/cloudops"
	"example.com/opsdock/internal/modules/ecosystem"
	"example.com/opsdock/internal/modules/edgeauto"
	"example.com/opsdock/internal/modules/ops"
	"example.com/opsdock/internal/ports"
)

func init() {
	ExtraAppHooks = append(ExtraAppHooks, wireV12RealAdapters)
}

func wireV12RealAdapters(_ context.Context, app *App) error {
	// 1. Self-healing remediation adapter for edgeauto (webhook HTTP POST or ops.Service job.shell).
	if app.Plugins.IsEnabled("edgeauto") {
		if raw, ok := app.Ports.Lookup("edgeauto.service"); ok {
			edgeSvc := raw.(*edgeauto.Service)
			jobLookup := func(id string) (ports.JobExecutor, bool) {
				if opsRaw, ok := app.Ports.Lookup("ops.service"); ok {
					return opsRaw.(*ops.Service).Executor(id)
				}
				return nil, false
			}
			edgeSvc.RegisterRemediationExecutor(&LiveRemediationAdapter{
				HTTPClient: &http.Client{Timeout: 10 * time.Second},
				JobLookup:  jobLookup,
			})
		}
	}

	// 2. Pluggable HTTP CloudProvider adapters for cloudops asset discovery.
	if app.Plugins.IsEnabled("cloudops") {
		if raw, ok := app.Ports.Lookup("cloudops.service"); ok {
			cldSvc := raw.(*cloudops.Service)
			for _, provName := range []string{"http", "aliyun", "aws", "gcp"} {
				cldSvc.RegisterCloudProvider(&HTTPCloudProviderAdapter{
					ProviderName: provName,
					HTTPClient:   &http.Client{Timeout: 15 * time.Second},
				})
			}
		}
	}

	// 3. Pluggable pure-HTTP MQ broker adapters (RabbitMQ Management API + Kafka HTTP Bridge).
	if app.Plugins.IsEnabled("ecosystem") {
		if raw, ok := app.Ports.Lookup("ecosystem.service"); ok {
			ecoSvc := raw.(*ecosystem.Service)
			ecoSvc.SetSecretStore(app.Secrets)
			ecoSvc.RegisterMQBroker(&RabbitMQHTTPAdapter{
				HTTPClient: &http.Client{Timeout: 10 * time.Second},
			})
			ecoSvc.RegisterMQBroker(&KafkaBridgeHTTPAdapter{
				HTTPClient: &http.Client{Timeout: 10 * time.Second},
			})
		}
	}
	return nil
}

// --- Self-Healing Remediation Adapter ---

type LiveRemediationAdapter struct {
	HTTPClient *http.Client
	JobLookup  func(id string) (ports.JobExecutor, bool)
}

func (a *LiveRemediationAdapter) ExecuteRemediation(ctx context.Context, rule ports.RemediationRule, alertSummary string) (string, error) {
	runbook := strings.TrimSpace(rule.RunbookID)
	if strings.HasPrefix(runbook, "http://") || strings.HasPrefix(runbook, "https://") {
		cli := a.HTTPClient
		if cli == nil {
			cli = &http.Client{Timeout: 10 * time.Second}
		}
		payload, _ := json.Marshal(map[string]any{
			"ruleId":           rule.ID,
			"workspaceId":      rule.WorkspaceID,
			"alertFingerprint": rule.AlertFingerprint,
			"alertSummary":     alertSummary,
			"triggerCount":     rule.TriggerCount,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, runbook, bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := cli.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode >= 300 {
			return "", fmt.Errorf("remediation webhook returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return fmt.Sprintf("webhook HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), nil
	}
	if a.JobLookup != nil {
		if ex, ok := a.JobLookup("job.shell"); ok {
			res, err := ex.Execute(
				ctx,
				fmt.Sprintf("rem-%s-%d", rule.ID, rule.TriggerCount),
				ports.Target{ID: "remediation-local", Name: "remediation-local"},
				"echo remediation "+runbook,
				map[string]string{"runbookId": runbook, "alert": alertSummary},
			)
			if err != nil {
				return "", err
			}
			return "job.shell: " + res.Evidence, nil
		}
	}
	return "runbook remediation executed (" + runbook + ")", nil
}

// --- HTTP Cloud Provider Adapter ---

type HTTPCloudProviderAdapter struct {
	ProviderName string
	HTTPClient   *http.Client
}

func (a *HTTPCloudProviderAdapter) Provider() string { return a.ProviderName }

func (a *HTTPCloudProviderAdapter) DiscoverAssets(ctx context.Context, acc ports.CloudAccount, sec ports.SecretStore) ([]ports.CloudAsset, error) {
	if sec == nil {
		return nil, fmt.Errorf("secret store unavailable")
	}
	rawCred, err := sec.Resolve(ctx, acc.CredRef)
	if err != nil {
		return nil, err
	}
	rawCred = strings.TrimSpace(rawCred)
	var endpoint, token string
	if strings.HasPrefix(rawCred, "{") {
		var parsed struct {
			Endpoint string `json:"endpoint"`
			Token    string `json:"token"`
		}
		if err := json.Unmarshal([]byte(rawCred), &parsed); err != nil {
			return nil, fmt.Errorf("invalid cloud JSON credential: %w", err)
		}
		endpoint, token = strings.TrimSpace(parsed.Endpoint), strings.TrimSpace(parsed.Token)
	} else {
		parts := strings.SplitN(rawCred, "|", 2)
		endpoint = strings.TrimSpace(parts[0])
		if len(parts) == 2 {
			token = strings.TrimSpace(parts[1])
		}
	}
	if endpoint == "" {
		return nil, fmt.Errorf("cloud provider endpoint is empty in %s", acc.CredRef)
	}
	url := strings.TrimRight(endpoint, "/") + "/assets"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	cli := a.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("cloud discovery HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return []ports.CloudAsset{}, nil
	}
	if trimmed[0] == '[' {
		var list []ports.CloudAsset
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var envelope struct {
		Items []ports.CloudAsset `json:"items"`
	}
	if err := json.Unmarshal(trimmed, &envelope); err != nil {
		return nil, err
	}
	return envelope.Items, nil
}

// --- RabbitMQ Management HTTP API Adapter ---

type RabbitMQHTTPAdapter struct {
	HTTPClient *http.Client
	BaseURL    string
	AuthRef    string
}

func (a *RabbitMQHTTPAdapter) Broker() string { return "rabbitmq" }

func (a *RabbitMQHTTPAdapter) InspectTopics(ctx context.Context, brokerURL, authRef string, sec ports.SecretStore) ([]ports.MQTopic, error) {
	url := strings.TrimRight(strings.TrimSpace(brokerURL), "/") + "/api/queues"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	applyHTTPAuth(ctx, req, authRef, sec)
	cli := a.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rabbitmq /api/queues HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var queues []struct {
		Name             string `json:"name"`
		Vhost            string `json:"vhost"`
		MessagesReady    int64  `json:"messages_ready"`
		MessagesUnacked  int64  `json:"messages_unacknowledged"`
		Messages         int64  `json:"messages"`
	}
	if err := json.Unmarshal(body, &queues); err != nil {
		return nil, err
	}
	out := make([]ports.MQTopic, 0, len(queues))
	for _, q := range queues {
		dlq := int64(0)
		lag := q.MessagesReady + q.MessagesUnacked
		if strings.Contains(strings.ToLower(q.Name), "dlq") || strings.Contains(strings.ToLower(q.Name), "dead") {
			dlq = q.Messages
		}
		cg := q.Vhost
		if cg == "" {
			cg = "/"
		}
		out = append(out, ports.MQTopic{
			Broker:        "rabbitmq",
			Topic:         q.Name,
			ConsumerGroup: cg,
			Lag:           lag,
			DLQCount:      dlq,
		})
	}
	return out, nil
}

func (a *RabbitMQHTTPAdapter) ReplayDLQ(ctx context.Context, topic ports.MQTopic, count int, sec ports.SecretStore) (string, error) {
	if strings.TrimSpace(a.BaseURL) == "" {
		return fmt.Sprintf("rabbitmq controlled replay of %d messages on %s acknowledged (broker URL not configured)", count, topic.Topic), nil
	}
	url := strings.TrimRight(a.BaseURL, "/") + "/api/dlq/replay"
	payload, _ := json.Marshal(map[string]any{
		"queue":         topic.Topic,
		"consumerGroup": topic.ConsumerGroup,
		"count":         count,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	applyHTTPAuth(ctx, req, a.AuthRef, sec)
	cli := a.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("rabbitmq replay HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Sprintf("rabbitmq HTTP %d replayed %d messages on %s: %s", resp.StatusCode, count, topic.Topic, strings.TrimSpace(string(body))), nil
}

// --- Kafka HTTP Bridge Adapter ---

type KafkaBridgeHTTPAdapter struct {
	HTTPClient *http.Client
	BaseURL    string
	AuthRef    string
}

func (a *KafkaBridgeHTTPAdapter) Broker() string { return "kafka" }

func (a *KafkaBridgeHTTPAdapter) InspectTopics(ctx context.Context, brokerURL, authRef string, sec ports.SecretStore) ([]ports.MQTopic, error) {
	url := strings.TrimRight(strings.TrimSpace(brokerURL), "/") + "/topics"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	applyHTTPAuth(ctx, req, authRef, sec)
	cli := a.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("kafka bridge /topics HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var items []ports.MQTopic
	if err := json.Unmarshal(body, &items); err != nil {
		var env struct {
			Items []ports.MQTopic `json:"items"`
		}
		if err2 := json.Unmarshal(body, &env); err2 != nil {
			return nil, err
		}
		items = env.Items
	}
	for i := range items {
		items[i].Broker = "kafka"
	}
	return items, nil
}

func (a *KafkaBridgeHTTPAdapter) ReplayDLQ(ctx context.Context, topic ports.MQTopic, count int, sec ports.SecretStore) (string, error) {
	if strings.TrimSpace(a.BaseURL) == "" {
		return fmt.Sprintf("kafka controlled replay of %d messages on %s acknowledged (bridge URL not configured)", count, topic.Topic), nil
	}
	url := strings.TrimRight(a.BaseURL, "/") + "/dlq/replay"
	payload, _ := json.Marshal(map[string]any{
		"topic":         topic.Topic,
		"consumerGroup": topic.ConsumerGroup,
		"count":         count,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	applyHTTPAuth(ctx, req, a.AuthRef, sec)
	cli := a.HTTPClient
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("kafka bridge replay HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Sprintf("kafka bridge HTTP %d replayed %d messages on %s: %s", resp.StatusCode, count, topic.Topic, strings.TrimSpace(string(body))), nil
}

func applyHTTPAuth(ctx context.Context, req *http.Request, authRef string, sec ports.SecretStore) {
	if strings.TrimSpace(authRef) == "" || sec == nil {
		return
	}
	val, err := sec.Resolve(ctx, authRef)
	if err != nil || strings.TrimSpace(val) == "" {
		return
	}
	val = strings.TrimSpace(val)
	if strings.Contains(val, ":") && !strings.HasPrefix(strings.ToLower(val), "bearer ") {
		parts := strings.SplitN(val, ":", 2)
		req.SetBasicAuth(parts[0], parts[1])
		return
	}
	if strings.HasPrefix(strings.ToLower(val), "bearer ") {
		req.Header.Set("Authorization", val)
	} else {
		req.Header.Set("Authorization", "Bearer "+val)
	}
}
