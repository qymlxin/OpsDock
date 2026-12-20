package links

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "observe.links"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindObservability,
		Requires:     []string{"catalog"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"observe.prometheus.query", "observe.links.build"},
		Permissions:  []string{"target.read"},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(settings map[string]any) (kernel.Plugin, error) {
	return &plugin{settings: settings}, nil
}

type plugin struct {
	settings map[string]any
}

type ObserverRegistrar interface {
	RegisterObserver(o ports.ObservabilityProvider) error
}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	promURL, _ := p.settings["prometheusUrl"].(string)
	grafURL, _ := p.settings["grafanaUrl"].(string)
	logsURL, _ := p.settings["logsUrl"].(string)
	prov := NewProvider(promURL, grafURL, logsURL)
	_ = host.RegisterService("observe.provider."+PluginID, prov)
	if raw, ok := host.LookupService("releases.service"); ok {
		if reg, ok := raw.(ObserverRegistrar); ok {
			_ = reg.RegisterObserver(prov)
		}
	}
	return nil
}
func (p *plugin) Start(context.Context) error                       { return nil }
func (p *plugin) Health(context.Context) error                      { return nil }
func (p *plugin) Drain(context.Context) error                       { return nil }
func (p *plugin) Stop(context.Context) error                        { return nil }

// Provider implements ports.ObservabilityProvider using Prometheus HTTP API + Grafana/Loki deep links (OBS-01, OBS-02, ARC-18).
type Provider struct {
	promURL    string
	grafanaURL string
	logsURL    string
	httpClient *http.Client
}

func NewProvider(promURL, grafanaURL, logsURL string) *Provider {
	return &Provider{
		promURL:    strings.TrimRight(promURL, "/"),
		grafanaURL: strings.TrimRight(grafanaURL, "/"),
		logsURL:    strings.TrimRight(logsURL, "/"),
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (p *Provider) ID() string { return PluginID }

func (p *Provider) BuildDashboardLink(serviceID, targetID string, from, to time.Time) string {
	q := url.Values{
		"var-service": {serviceID},
		"var-target":  {targetID},
		"from":        {fmt.Sprintf("%d", from.UnixMilli())},
		"to":          {fmt.Sprintf("%d", to.UnixMilli())},
	}
	return fmt.Sprintf("%s/d/opsdock-service?%s", p.grafanaURL, q.Encode())
}

func (p *Provider) BuildLogsLink(serviceID, targetID string, from, to time.Time) string {
	q := url.Values{
		"service": {serviceID},
		"target":  {targetID},
		"start":   {from.UTC().Format(time.RFC3339)},
		"end":     {to.UTC().Format(time.RFC3339)},
	}
	return fmt.Sprintf("%s/explore?%s", p.logsURL, q.Encode())
}

func (p *Provider) QueryHealth(ctx context.Context, target ports.Target, window time.Duration) (ports.HealthEvaluation, error) {
	now := time.Now().UTC()
	if p.promURL == "" {
		return ports.HealthEvaluation{Status: "unavailable", Details: "prometheus url not configured", CheckedAt: now}, nil
	}
	expr := fmt.Sprintf(`opsdock_error_rate{target=%q}`, target.ID)
	u := fmt.Sprintf("%s/api/v1/query?query=%s", p.promURL, url.QueryEscape(expr))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ports.HealthEvaluation{Status: "unavailable", CheckedAt: now}, err
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return ports.HealthEvaluation{Status: "missing_metrics", Details: err.Error(), CheckedAt: now}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ports.HealthEvaluation{Status: "unauthorized", Details: "prometheus auth denied", CheckedAt: now}, nil
	}
	if resp.StatusCode >= 300 {
		return ports.HealthEvaluation{Status: "unavailable", Details: fmt.Sprintf("HTTP %d", resp.StatusCode), CheckedAt: now}, nil
	}
	var payload struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Value []any `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ports.HealthEvaluation{Status: "unavailable", Details: err.Error(), CheckedAt: now}, nil
	}
	// Empty result MUST return missing_metrics so rollouts pause per onMissingMetrics=pause (ARC-18)!
	if len(payload.Data.Result) == 0 {
		return ports.HealthEvaluation{Status: "missing_metrics", SampleRate: 0, Details: fmt.Sprintf("no metrics samples in %s window", window), CheckedAt: now}, nil
	}
	valStr := "0"
	if len(payload.Data.Result[0].Value) >= 2 {
		valStr = fmt.Sprint(payload.Data.Result[0].Value[1])
	}
	var errRate float64
	_, _ = fmt.Sscanf(valStr, "%f", &errRate)
	if errRate > 0.05 {
		return ports.HealthEvaluation{Status: "unhealthy", SampleRate: 1, Details: fmt.Sprintf("error_rate=%.4f exceeds 0.05", errRate), CheckedAt: now}, nil
	}
	return ports.HealthEvaluation{Status: "healthy", SampleRate: 1, Details: fmt.Sprintf("error_rate=%.4f", errRate), CheckedAt: now}, nil
}
