package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/secrets"
	"example.com/opsdock/internal/ports"
)

// Service appends scrubbed, immutable audit events into the Store.
type Service struct {
	store ports.Store
}

func NewService(store ports.Store) *Service {
	return &Service{store: store}
}

func (s *Service) Record(ctx context.Context, evt ports.AuditEvent) error {
	if evt.ID == "" {
		evt.ID = "aud-" + uuid.NewString()[:12]
	}
	if evt.RequestID == "" {
		evt.RequestID = kernel.RequestIDFromContext(ctx)
	}
	if evt.CreatedAt.IsZero() {
		evt.CreatedAt = time.Now().UTC()
	}
	evt.Reason = secrets.Scrub(evt.Reason)
	if evt.DetailsJSON != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(evt.DetailsJSON), &m); err == nil {
			b, _ := json.Marshal(secrets.ScrubMap(m))
			evt.DetailsJSON = string(b)
		} else {
			evt.DetailsJSON = secrets.Scrub(evt.DetailsJSON)
		}
	}
	if err := s.store.RecordAudit(ctx, evt); err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return nil
}

func (s *Service) List(ctx context.Context, filter ports.AuditFilter) ([]ports.AuditEvent, error) {
	if filter.Limit <= 0 || filter.Limit > 500 {
		filter.Limit = 100
	}
	return s.store.ListAudit(ctx, filter)
}
