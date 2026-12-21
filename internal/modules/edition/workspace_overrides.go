package edition

import (
	"context"
	"strings"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Service) SetIAMStore(iam ports.EnterpriseIAMStore) {
	s.iam = iam
}

// EffectiveEditionForWorkspace resolves a workspace-specific edition override if present, else global active edition.
func (s *Service) EffectiveEditionForWorkspace(ctx context.Context, workspaceID string) string {
	if s.iam != nil && workspaceID != "" {
		if ov, err := s.iam.GetWorkspaceEditionOverride(ctx, workspaceID); err == nil && isValidTier(ov.Edition) {
			return ov.Edition
		}
	}
	ed, _ := s.ActiveEdition(ctx)
	return ed
}

func (s *Service) ListWorkspaceOverrides(ctx context.Context, p kernel.Principal) ([]ports.WorkspaceEditionOverride, error) {
	if err := s.authorize(ctx, p, "admin.edition.read"); err != nil {
		return nil, err
	}
	if s.iam == nil {
		return []ports.WorkspaceEditionOverride{}, nil
	}
	return s.iam.ListWorkspaceEditionOverrides(ctx)
}

func (s *Service) UpsertWorkspaceOverride(ctx context.Context, p kernel.Principal, ov ports.WorkspaceEditionOverride) (ports.WorkspaceEditionOverride, error) {
	if err := s.authorize(ctx, p, "admin.edition.write"); err != nil {
		return ports.WorkspaceEditionOverride{}, err
	}
	if s.iam == nil {
		return ports.WorkspaceEditionOverride{}, kernel.NewError(kernel.ErrCodeUnavailable, "workspace edition store unavailable")
	}
	ov.WorkspaceID = strings.TrimSpace(ov.WorkspaceID)
	ov.Edition = strings.ToLower(strings.TrimSpace(ov.Edition))
	if ov.WorkspaceID == "" || !isValidTier(ov.Edition) {
		return ports.WorkspaceEditionOverride{}, kernel.NewError(kernel.ErrCodeBadRequest, "workspaceId and valid edition (personal|team|enterprise) are required")
	}
	ov.UpdatedBy = p.ID
	ov.UpdatedAt = time.Now().UTC()
	if err := s.iam.UpsertWorkspaceEditionOverride(ctx, ov); err != nil {
		return ports.WorkspaceEditionOverride{}, err
	}
	s.recordAudit(ctx, p, "edition.workspace.override", ov.WorkspaceID, "edition="+ov.Edition)
	return ov, nil
}

func (s *Service) DeleteWorkspaceOverride(ctx context.Context, p kernel.Principal, workspaceID string) error {
	if err := s.authorize(ctx, p, "admin.edition.write"); err != nil {
		return err
	}
	if s.iam == nil {
		return kernel.NewError(kernel.ErrCodeUnavailable, "workspace edition store unavailable")
	}
	if err := s.iam.DeleteWorkspaceEditionOverride(ctx, workspaceID); err != nil {
		return err
	}
	s.recordAudit(ctx, p, "edition.workspace.override.delete", workspaceID, "restored global edition")
	return nil
}
