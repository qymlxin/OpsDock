package ports

import (
	"context"
	"time"
)

// --- v0.9.0 Tiered Edition (Personal / Team / Enterprise) & Dynamic Feature Switchboard ---

type EditionState struct {
	ID            string    `json:"id"`            // singleton "default"
	ActiveEdition string    `json:"activeEdition"` // personal | team | enterprise
	Revision      int64     `json:"revision"`
	UpdatedBy     string    `json:"updatedBy"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type FeatureCatalogItem struct {
	Key            string    `json:"key"`
	PluginID       string    `json:"pluginId"`
	Category       string    `json:"category"` // core | ops | governance | ecosystem | system
	MinEdition     string    `json:"minEdition"` // personal | team | enterprise
	DefaultEnabled bool      `json:"defaultEnabled"`
	TitleZh        string    `json:"titleZh"`
	TitleEn        string    `json:"titleEn"`
	DescriptionZh  string    `json:"descriptionZh"`
	DescriptionEn  string    `json:"descriptionEn"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type FeatureOverride struct {
	FeatureKey string    `json:"featureKey"`
	State      string    `json:"state"` // inherit | enabled | disabled
	Reason     string    `json:"reason,omitempty"`
	UpdatedBy  string    `json:"updatedBy"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type EditionStore interface {
	GetEditionState(ctx context.Context) (EditionState, error)
	SetEditionState(ctx context.Context, st EditionState) error
	ListFeatureCatalog(ctx context.Context) ([]FeatureCatalogItem, error)
	UpsertFeatureCatalogItem(ctx context.Context, item FeatureCatalogItem) error
	ListFeatureOverrides(ctx context.Context) ([]FeatureOverride, error)
	UpsertFeatureOverride(ctx context.Context, ov FeatureOverride) error
	DeleteFeatureOverride(ctx context.Context, featureKey string) error
}
