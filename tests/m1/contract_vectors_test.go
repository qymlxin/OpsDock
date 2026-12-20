package m1_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
)

type fixtureCatalog struct {
	Scope    string `json:"scope"`
	Versions []struct {
		MaterialID  string         `json:"materialId"`
		Type        string         `json:"type"`
		VersionID   string         `json:"versionId"`
		FixtureText string         `json:"fixtureText"`
		Digest      string         `json:"digest"`
		Requires    map[string]any `json:"requires"`
	} `json:"versions"`
	Targets map[string]struct {
		BindingRevision int            `json:"bindingRevision"`
		Facts           map[string]any `json:"facts"`
	} `json:"targets"`
}

type vectorCase struct {
	ID           string  `json:"id"`
	Bundle       string  `json:"bundle"`
	Check        string  `json:"check"`
	Scenario     string  `json:"scenario"`
	BundleEdits  [][]any `json:"bundleEdits"`
	CatalogEdits [][]any `json:"catalogEdits"`
	Expected     struct {
		Result           string            `json:"result"`
		ConfigByTarget   map[string]string `json:"configByTarget"`
		ChangedBindings  []string          `json:"changedBindings"`
		NewBuilds        *int              `json:"newBuilds"`
		ReusableApproval *bool             `json:"reusableApproval"`
		ExternalWrites   int               `json:"externalWrites"`
	} `json:"expected"`
}

type mapLookup struct {
	versions map[string]ports.MaterialVersion
	targets  map[string]ports.Target
}

func (l mapLookup) LookupVersion(_ context.Context, _, versionID string) (ports.MaterialVersion, error) {
	mv, ok := l.versions[versionID]
	if !ok {
		return mv, kernel.NewError(kernel.ErrCodeNotFound, "version not found")
	}
	return mv, nil
}
func (l mapLookup) LookupTarget(_ context.Context, _, targetID string) (ports.Target, error) {
	t, ok := l.targets[targetID]
	if !ok {
		return t, kernel.NewError(kernel.ErrCodeNotFound, "target not found")
	}
	return t, nil
}

func applyPointer(doc any, ptr string, val any) {
	parts := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
	cur := doc
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		switch node := cur.(type) {
		case map[string]any:
			if node[seg] == nil {
				node[seg] = map[string]any{}
			}
			cur = node[seg]
		case []any:
			idx, _ := strconv.Atoi(seg)
			cur = node[idx]
		}
	}
	last := parts[len(parts)-1]
	switch node := cur.(type) {
	case map[string]any:
		node[last] = val
	case []any:
		idx, _ := strconv.Atoi(last)
		node[idx] = val
	}
}

func deepCopyMap(t *testing.T, src any) any {
	t.Helper()
	b, err := json.Marshal(src)
	if err != nil {
		t.Fatal(err)
	}
	var dst any
	if err := json.Unmarshal(b, &dst); err != nil {
		t.Fatal(err)
	}
	return dst
}

func toBundleSpec(t *testing.T, doc any) ports.ReleaseBundleSpec {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var spec ports.ReleaseBundleSpec
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	return spec
}

func toLookup(t *testing.T, catDoc any) mapLookup {
	t.Helper()
	b, err := json.Marshal(catDoc)
	if err != nil {
		t.Fatal(err)
	}
	var cat fixtureCatalog
	if err := json.Unmarshal(b, &cat); err != nil {
		t.Fatal(err)
	}
	l := mapLookup{
		versions: map[string]ports.MaterialVersion{},
		targets:  map[string]ports.Target{},
	}
	for _, v := range cat.Versions {
		l.versions[v.VersionID] = ports.MaterialVersion{
			ID: v.VersionID, MaterialID: v.MaterialID, TypeID: v.Type,
			Digest: v.Digest, Requires: v.Requires, Status: "active", SchemaVersion: 1,
		}
	}
	for tid, td := range cat.Targets {
		l.targets[tid] = ports.Target{
			ID: tid, BindingRevision: td.BindingRevision, Facts: td.Facts,
		}
	}
	return l
}

// TestM1_ContractVectors_D01_to_D12 validates ALL 12 official vectors from docs/opsdock-handoff/examples/cases.json.
func TestM1_ContractVectors_D01_to_D12(t *testing.T) {
	exDir := filepath.Join("..", "..", "docs", "opsdock-handoff", "examples")
	casesRaw, err := os.ReadFile(filepath.Join(exDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []vectorCase
	if err := json.Unmarshal(casesRaw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 12 {
		t.Fatalf("expected 12 vectors, got %d", len(cases))
	}

	catRaw, err := os.ReadFile(filepath.Join(exDir, "fixture-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseCat any
	_ = json.Unmarshal(catRaw, &baseCat)

	bundleCache := map[string]any{}
	for _, name := range []string{"order-dual-target.yaml", "vision-edge.yaml"} {
		raw, err := os.ReadFile(filepath.Join(exDir, name))
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		// Normalize via JSON so all maps are map[string]any
		bundleCache[name] = deepCopyMap(t, doc)
	}

	ctx := context.Background()
	for _, tc := range cases {
		t.Run(tc.ID+"_"+tc.Check+"_"+tc.Scenario, func(t *testing.T) {
			baseBundle := bundleCache[tc.Bundle]
			basePlan, baseErr := releases.EvaluateBundle(ctx, "demo", toBundleSpec(t, baseBundle), toLookup(t, baseCat), nil, "pol-v1", nil)
			if baseErr != nil {
				t.Fatalf("baseline plan for %s failed unexpectedly: %v", tc.Bundle, baseErr)
			}

			modBundle := deepCopyMap(t, baseBundle)
			modCat := deepCopyMap(t, baseCat)
			for _, ed := range tc.BundleEdits {
				applyPointer(modBundle, ed[0].(string), ed[1])
			}
			for _, ed := range tc.CatalogEdits {
				applyPointer(modCat, ed[0].(string), ed[1])
			}

			plan, err := releases.EvaluateBundle(ctx, "demo", toBundleSpec(t, modBundle), toLookup(t, modCat), nil, "pol-v1", nil)

			if tc.Expected.Result == "PLAN_OK" {
				if err != nil {
					t.Fatalf("expected PLAN_OK, got error: %v", err)
				}
				if tc.Expected.ConfigByTarget != nil {
					for tid, wantVer := range tc.Expected.ConfigByTarget {
						got := plan.TargetPlans[tid].Bindings["config"].VersionID
						if got != wantVer {
							t.Fatalf("target %s config expected %s, got %s", tid, wantVer, got)
						}
					}
				}
				if tc.Expected.ChangedBindings != nil {
					var got []string
					for tid, tp := range plan.TargetPlans {
						btp := basePlan.TargetPlans[tid]
						for role, eb := range tp.Bindings {
							if btp.Bindings[role].VersionID != eb.VersionID {
								got = append(got, tid+"/"+role)
							}
						}
					}
					sort.Strings(got)
					want := append([]string(nil), tc.Expected.ChangedBindings...)
					sort.Strings(want)
					if len(got) == 0 && len(want) == 0 {
						// match
					} else if !reflect.DeepEqual(got, want) {
						t.Fatalf("changedBindings mismatch: got %v, want %v", got, want)
					}
				}
				if tc.Expected.ReusableApproval != nil && !*tc.Expected.ReusableApproval {
					if plan.PlanDigest == basePlan.PlanDigest {
						t.Fatalf("expected planDigest to change so old approval is invalidated (D07/D12)")
					}
				}
			} else {
				if err == nil {
					t.Fatalf("expected error code %s, got PLAN_OK", tc.Expected.Result)
				}
				ke, ok := err.(*kernel.Error)
				if !ok {
					t.Fatalf("expected *kernel.Error, got %T: %v", err, err)
				}
				if string(ke.Code) != tc.Expected.Result {
					t.Fatalf("expected error code %s, got %s (%s)", tc.Expected.Result, ke.Code, ke.Message)
				}
			}
		})
	}
}
