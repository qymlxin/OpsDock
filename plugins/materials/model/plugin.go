package model

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// PluginID preserves "example.model" in-place for SemVer MINOR backward compatibility
// while evolving into the canonical inference model artifact provider (zero parallel duplicate plugins).
const PluginID = "example.model"

const schemaJSON = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "推理模型制品兼容性元数据 v1.2",
  "type": "object",
  "required": ["architecture", "runtimeProfile", "interfaceRevision"],
  "properties": {
    "architecture": {"type": "string", "enum": ["arm64", "amd64"]},
    "runtimeProfile": {"type": "string", "minLength": 1},
    "interfaceRevision": {"type": "integer", "minimum": 1},
    "minVramMiB": {"type": "integer", "minimum": 0},
    "minCudaVersion": {"type": "string", "minLength": 1},
    "inferenceEngine": {"type": "string", "enum": ["tensorrt", "vllm", "triton", "onnxruntime", "sglang"]},
    "precision": {"type": "string", "enum": ["fp32", "fp16", "bf16", "fp8", "int8", "int4"]},
    "migProfile": {"type": "string", "minLength": 1}
  },
  "additionalProperties": false
}`

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:       PluginID,
		Version:  "1.2.0",
		Contract: kernel.PluginContractV1,
		Kind:     kernel.KindMaterialProvider,
		Requires: []string{"materials"},
		Roles:    []string{"api", "worker"},
		Provides: []kernel.ProvidedMaterialType{
			{Type: "ai.tensorrt", SchemaVersion: 1, Actions: []string{"resolve", "validate", "check-compatibility"}, SchemaJSON: schemaJSON},
		},
		Capabilities: []string{"material.model.inspect"},
		Permissions:  []string{"material.read"},
		UI: kernel.UIConfig{
			Contributions: []kernel.UIContribution{
				{Slot: "material.edit", Component: "schema-form", Requires: "material.model.inspect"},
			},
		},
	}
}
func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type plugin struct{}
type Registrar interface {
	RegisterProvider(ctx context.Context, ownerPlugin string, mp ports.MaterialProvider) error
}

func (p *plugin) Register(ctx context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("materials.service")
	if !ok {
		return kernel.NewError(kernel.ErrCodeInternal, "materials.service missing")
	}
	return raw.(Registrar).RegisterProvider(ctx, PluginID, &provider{})
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

type provider struct{}

func (p *provider) TypeID() string      { return "ai.tensorrt" }
func (p *provider) DisplayName() string { return "推理模型制品（VRAM / CUDA / 推理引擎预检）" }
func (p *provider) Family() string      { return "ai" }
func (p *provider) SchemaVersion() int  { return 1 }
func (p *provider) SchemaJSON() string  { return schemaJSON }
func (p *provider) UIHintsJSON() string {
	return `{"fields":{"architecture":{"label":"设备架构"},"runtimeProfile":{"label":"推理运行时"},"interfaceRevision":{"label":"接口修订号"},"minVramMiB":{"label":"最低显存 (MiB)"},"minCudaVersion":{"label":"最低 CUDA 版本"},"inferenceEngine":{"label":"推理引擎"},"precision":{"label":"量化精度"},"migProfile":{"label":"MIG 切分规格"}}}`
}
func (p *provider) UIComponent() string { return "schema-form" }
func (p *provider) Actions() []string   { return []string{"resolve", "validate", "check-compatibility"} }
func (p *provider) IsReversible() bool  { return true }
func (p *provider) ValidateMetadata(context.Context, map[string]any) error {
	return nil
}

// CheckCompatibility enforces architecture, runtimeProfile, interfaceRevision,
// plus v1.2 GPU preflight checks for minVramMiB, minCudaVersion, inferenceEngine, and migProfile.
func (p *provider) CheckCompatibility(_ context.Context, mv ports.MaterialVersion, target ports.Target) error {
	req := mv.Requires
	if len(req) == 0 {
		req = mv.Metadata
	}
	// 1. Strict equality fields (v1.0/v1.1 compatibility preserved)
	for _, field := range []string{"architecture", "runtimeProfile", "interfaceRevision"} {
		reqVal, hasReq := req[field]
		if !hasReq || reqVal == nil {
			continue
		}
		actual, hasActual := target.Facts[field]
		if !hasActual || actual == nil {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required fact %q", target.ID, field)).WithLocation("facts."+field, "", target.ID)
		}
		if fmt.Sprint(actual) != fmt.Sprint(reqVal) {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s fact %s=%v incompatible with required %v", target.ID, field, actual, reqVal)).WithLocation("facts."+field, "", target.ID)
		}
	}

	// 2. Minimum VRAM MiB preflight
	if reqVRAM, ok := toInt64(req["minVramMiB"]); ok && reqVRAM > 0 {
		actualVRAM, has := toInt64(target.Facts["vramMiB"])
		if !has {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required GPU fact \"vramMiB\" (required >= %d MiB)", target.ID, reqVRAM)).WithLocation("facts.vramMiB", "", target.ID)
		}
		if actualVRAM < reqVRAM {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s VRAM %d MiB is below model requirement %d MiB", target.ID, actualVRAM, reqVRAM)).WithLocation("facts.vramMiB", "", target.ID)
		}
	}

	// 3. Minimum CUDA version preflight (major.minor numeric comparison)
	if reqCUDA, ok := req["minCudaVersion"].(string); ok && strings.TrimSpace(reqCUDA) != "" {
		actualCUDA, has := target.Facts["cudaVersion"].(string)
		if !has || strings.TrimSpace(actualCUDA) == "" {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required GPU fact \"cudaVersion\" (required >= %s)", target.ID, reqCUDA)).WithLocation("facts.cudaVersion", "", target.ID)
		}
		if compareDotVersion(actualCUDA, reqCUDA) < 0 {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s CUDA version %s is below model requirement %s", target.ID, actualCUDA, reqCUDA)).WithLocation("facts.cudaVersion", "", target.ID)
		}
	}

	// 4. Inference engine compatibility preflight
	if reqEngine, ok := req["inferenceEngine"].(string); ok && strings.TrimSpace(reqEngine) != "" {
		actualRaw, has := target.Facts["inferenceEngine"]
		if !has || actualRaw == nil {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s missing required fact \"inferenceEngine\" (required %s)", target.ID, reqEngine)).WithLocation("facts.inferenceEngine", "", target.ID)
		}
		if !engineSupported(actualRaw, reqEngine) {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s inferenceEngine=%v does not support required engine %q", target.ID, actualRaw, reqEngine)).WithLocation("facts.inferenceEngine", "", target.ID)
		}
	}

	// 5. Optional MIG profile match
	if reqMIG, ok := req["migProfile"].(string); ok && strings.TrimSpace(reqMIG) != "" {
		actualMIG, _ := target.Facts["migProfile"].(string)
		if !strings.EqualFold(strings.TrimSpace(actualMIG), strings.TrimSpace(reqMIG)) {
			return kernel.NewError(kernel.ErrCodeIncompatibleTarget, fmt.Sprintf("target %s migProfile=%q incompatible with required %q", target.ID, actualMIG, reqMIG)).WithLocation("facts.migProfile", "", target.ID)
		}
	}

	return nil
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func compareDotVersion(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func engineSupported(actual any, required string) bool {
	req := strings.ToLower(strings.TrimSpace(required))
	switch x := actual.(type) {
	case string:
		for _, part := range strings.Split(x, ",") {
			if strings.ToLower(strings.TrimSpace(part)) == req {
				return true
			}
		}
	case []string:
		for _, item := range x {
			if strings.ToLower(strings.TrimSpace(item)) == req {
				return true
			}
		}
	case []any:
		for _, item := range x {
			if strings.ToLower(strings.TrimSpace(fmt.Sprint(item))) == req {
				return true
			}
		}
	}
	return false
}
