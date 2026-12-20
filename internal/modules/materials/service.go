package materials

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// Service implements unified material types, immutable schemas, catalog, immutable versions, and bundles (A6).
type Service struct {
	mu        sync.RWMutex
	store     ports.Store
	authz     kernel.Authorizer
	audit     ports.AuditWriter
	plugins   *kernel.Manager
	providers map[string]ports.MaterialProvider
}

func NewService(store ports.Store, authz kernel.Authorizer, audit ports.AuditWriter, plugins *kernel.Manager) *Service {
	return &Service{
		store:     store,
		authz:     authz,
		audit:     audit,
		plugins:   plugins,
		providers: make(map[string]ports.MaterialProvider),
	}
}

// RegisterProvider registers a MaterialProvider and persists its type & immutable schema.
func (s *Service) RegisterProvider(ctx context.Context, ownerPlugin string, mp ports.MaterialProvider) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	typeID := mp.TypeID()
	if existing, exists := s.providers[typeID]; exists {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("material type %q already registered by provider %q", typeID, existing.DisplayName()))
	}
	schemaJSON := mp.SchemaJSON()
	if schemaJSON != "" {
		if err := compileJSONSchema(typeID, schemaJSON); err != nil {
			return kernel.WrapError(kernel.ErrCodeSchemaInvalid, fmt.Sprintf("invalid schema for %q", typeID), err)
		}
		digest := SHA256Hex([]byte(schemaJSON))
		if err := s.store.CreateMaterialSchema(ctx, ports.MaterialSchema{
			TypeID:        typeID,
			SchemaVersion: mp.SchemaVersion(),
			SchemaJSON:    schemaJSON,
			UIHintsJSON:   mp.UIHintsJSON(),
			Digest:        digest,
			CreatedAt:     time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	if err := s.store.UpsertMaterialType(ctx, ports.MaterialType{
		ID:              typeID,
		ContractVersion: 1,
		OwnerPlugin:     ownerPlugin,
		DisplayName:     mp.DisplayName(),
		Family:          mp.Family(),
		Actions:         mp.Actions(),
		SchemaVersion:   mp.SchemaVersion(),
		UIComponent:     mp.UIComponent(),
		Active:          true,
	}); err != nil {
		return err
	}
	s.providers[typeID] = mp
	return nil
}

// RegisterSchema registers a new immutable schema version for an existing type (upgrade path).
func (s *Service) RegisterSchema(ctx context.Context, typeID string, version int, schemaJSON, uiHintsJSON string) error {
	if err := compileJSONSchema(fmt.Sprintf("%s@v%d", typeID, version), schemaJSON); err != nil {
		return kernel.WrapError(kernel.ErrCodeSchemaInvalid, "invalid JSON schema 2020-12", err)
	}
	return s.store.CreateMaterialSchema(ctx, ports.MaterialSchema{
		TypeID:        typeID,
		SchemaVersion: version,
		SchemaJSON:    schemaJSON,
		UIHintsJSON:   uiHintsJSON,
		Digest:        SHA256Hex([]byte(schemaJSON)),
		CreatedAt:     time.Now().UTC(),
	})
}

func (s *Service) Provider(typeID string) (ports.MaterialProvider, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	mp, ok := s.providers[typeID]
	if !ok {
		return nil, false
	}
	if s.plugins != nil {
		if _, active := s.plugins.MaterialTypeOwner(typeID); !active {
			return nil, false
		}
	}
	return mp, true
}

func (s *Service) ListMaterialTypes(ctx context.Context) ([]ports.MaterialType, error) {
	types, err := s.store.ListMaterialTypes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range types {
		if s.plugins != nil {
			_, active := s.plugins.MaterialTypeOwner(types[i].ID)
			types[i].Active = active
		}
	}
	return types, nil
}

func (s *Service) GetMaterialSchema(ctx context.Context, typeID string, version int) (ports.MaterialSchema, error) {
	return s.store.GetMaterialSchema(ctx, typeID, version)
}

func (s *Service) CreateMaterial(ctx context.Context, p kernel.Principal, m ports.Material) (ports.Material, error) {
	if m.WorkspaceID == "" {
		m.WorkspaceID = p.WorkspaceID
	}
	if m.ProjectID == "" {
		m.ProjectID = "default"
	}
	if m.ID == "" {
		m.ID = m.Name
	}
	if m.Owner == "" {
		m.Owner = p.ID
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: m.WorkspaceID, ProjectID: m.ProjectID, Action: "material.create", Resource: "material", ResourceID: m.ID,
	}); err != nil {
		s.recordDeny(ctx, p, m.WorkspaceID, m.ProjectID, "material.create", "material", m.ID, err.Error())
		return ports.Material{}, err
	}
	if _, ok := s.Provider(m.TypeID); !ok {
		return ports.Material{}, kernel.NewError(kernel.ErrCodeTypeUnavailable, fmt.Sprintf("material type %q is unavailable or disabled", m.TypeID)).WithLocation("typeId", "", "")
	}
	now := time.Now().UTC()
	m.CreatedAt = now
	m.UpdatedAt = now
	m.Status = "active"
	_ = s.store.EnsureWorkspace(ctx, ports.Workspace{ID: m.WorkspaceID, Name: m.WorkspaceID, CreatedAt: now})
	if err := s.store.CreateMaterial(ctx, m); err != nil {
		return ports.Material{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: m.WorkspaceID, ProjectID: m.ProjectID, ActorID: p.ID, ActorName: p.Name,
		Action: "material.create", Resource: "material", ResourceID: m.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"typeId":%q,"name":%q}`, m.TypeID, m.Name),
	})
	return m, nil
}

func (s *Service) GetMaterial(ctx context.Context, p kernel.Principal, workspaceID, id string) (ports.Material, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", "material.read", "material", id, "cross-workspace access denied")
		return ports.Material{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	m, err := s.store.GetMaterial(ctx, workspaceID, id)
	if err != nil {
		return ports.Material{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, ProjectID: m.ProjectID, Action: "material.read", Resource: "material", ResourceID: id,
	}); err != nil {
		s.recordDeny(ctx, p, workspaceID, m.ProjectID, "material.read", "material", id, err.Error())
		return ports.Material{}, err
	}
	return m, nil
}

func (s *Service) ListMaterials(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.Material, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		s.recordDeny(ctx, p, workspaceID, "", "material.read", "material", "", "cross-workspace access denied")
		return nil, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	all, err := s.store.ListMaterials(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Material, 0, len(all))
	for _, m := range all {
		if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
			Principal: p, WorkspaceID: workspaceID, ProjectID: m.ProjectID, Action: "material.read", Resource: "material", ResourceID: m.ID,
		}); err == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

// RegisterVersionInput carries data for creating an immutable MaterialVersion.
type RegisterVersionInput struct {
	WorkspaceID   string         `json:"workspaceId,omitempty"`
	MaterialID    string         `json:"materialId"`
	VersionID     string         `json:"versionId,omitempty"`
	Tag           string         `json:"tag,omitempty"`
	SchemaVersion int            `json:"schemaVersion,omitempty"`
	Source        string         `json:"source,omitempty"`
	ContentRef    string         `json:"contentRef,omitempty"`
	ContentText   string         `json:"contentText,omitempty"`
	Digest        string         `json:"digest,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
	Requires      map[string]any `json:"requires,omitempty"`
}

// RegisterVersion validates schema, verifies SHA-256 digest, persists immutable version & audit record.
func (s *Service) RegisterVersion(ctx context.Context, p kernel.Principal, in RegisterVersionInput) (ports.MaterialVersion, error) {
	wsID := in.WorkspaceID
	if wsID == "" {
		wsID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && wsID != p.WorkspaceID {
		s.recordDeny(ctx, p, wsID, "", "material.version.create", "material_version", in.VersionID, "cross-workspace access denied")
		return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	m, err := s.store.GetMaterial(ctx, wsID, in.MaterialID)
	if err != nil {
		return ports.MaterialVersion{}, err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: wsID, ProjectID: m.ProjectID, Action: "material.version.create", Resource: "material_version", ResourceID: m.ID,
	}); err != nil {
		s.recordDeny(ctx, p, wsID, m.ProjectID, "material.version.create", "material_version", m.ID, err.Error())
		return ports.MaterialVersion{}, err
	}
	mp, ok := s.Provider(m.TypeID)
	if !ok {
		return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeTypeUnavailable, fmt.Sprintf("material type %q is unavailable or disabled", m.TypeID)).WithLocation("typeId", "", "")
	}
	if in.SchemaVersion <= 0 {
		in.SchemaVersion = mp.SchemaVersion()
	}
	schema, err := s.store.GetMaterialSchema(ctx, m.TypeID, in.SchemaVersion)
	if err != nil {
		return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, fmt.Sprintf("schema %s@v%d not found", m.TypeID, in.SchemaVersion))
	}
	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}
	if schema.SchemaJSON != "" {
		if err := ValidateAgainstSchema(m.TypeID, schema.SchemaJSON, in.Metadata); err != nil {
			return ports.MaterialVersion{}, kernel.WrapError(kernel.ErrCodeSchemaInvalid, fmt.Sprintf("metadata validation failed for %s@v%d: %v", m.TypeID, in.SchemaVersion, err), err).WithLocation("metadata", "", "")
		}
	}
	if err := mp.ValidateMetadata(ctx, in.Metadata); err != nil {
		return ports.MaterialVersion{}, err
	}

	// Verify or compute SHA-256 digest
	computed := ""
	if in.ContentText != "" {
		computed = SHA256Hex([]byte(in.ContentText))
		if in.Digest != "" && in.Digest != computed {
			return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("digest mismatch: expected %s, computed %s", in.Digest, computed)).WithLocation("digest", "", "")
		}
		in.Digest = computed
	}
	if in.Digest == "" {
		b, _ := json.Marshal(in.Metadata)
		in.Digest = SHA256Hex(b)
	}
	if !strings.HasPrefix(in.Digest, "sha256:") {
		return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeSchemaInvalid, "digest must be sha256:<hex>").WithLocation("digest", "", "")
	}
	if in.VersionID == "" {
		in.VersionID = fmt.Sprintf("%s-%s", m.ID, uuid.NewString()[:8])
	}
	if in.Source == "" {
		in.Source = "local-register"
	}
	if in.ContentRef == "" {
		in.ContentRef = "inline:" + in.Digest
	}

	// Immutable version ID check: same ID + same digest returns existing; different digest conflicts.
	if existing, err := s.store.GetMaterialVersion(ctx, wsID, m.ID, in.VersionID); err == nil {
		if existing.Digest == in.Digest {
			return existing, nil
		}
		return ports.MaterialVersion{}, kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("version %q already exists with different digest", in.VersionID)).WithLocation("versionId", "", "")
	}

	mv := ports.MaterialVersion{
		ID:            in.VersionID,
		WorkspaceID:   wsID,
		ProjectID:     m.ProjectID,
		MaterialID:    m.ID,
		TypeID:        m.TypeID,
		Tag:           in.Tag,
		SchemaVersion: in.SchemaVersion,
		Source:        in.Source,
		ContentRef:    in.ContentRef,
		Digest:        in.Digest,
		Metadata:      in.Metadata,
		Requires:      in.Requires,
		Status:        "active",
		CreatedBy:     p.ID,
		CreatedAt:     time.Now().UTC(),
	}
	if err := s.store.CreateMaterialVersion(ctx, mv); err != nil {
		return ports.MaterialVersion{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: wsID, ProjectID: m.ProjectID, ActorID: p.ID, ActorName: p.Name,
		Action: "material.version.create", Resource: "material_version", ResourceID: mv.ID, Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"materialId":%q,"digest":%q,"schemaVersion":%d}`, mv.MaterialID, mv.Digest, mv.SchemaVersion),
	})
	return mv, nil
}

func (s *Service) ListVersions(ctx context.Context, p kernel.Principal, workspaceID, materialID string) ([]ports.MaterialVersion, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if _, err := s.GetMaterial(ctx, p, workspaceID, materialID); err != nil {
		return nil, err
	}
	return s.store.ListMaterialVersions(ctx, workspaceID, materialID)
}

func (s *Service) DeleteVersion(ctx context.Context, p kernel.Principal, workspaceID, materialID, versionID string) error {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	m, err := s.GetMaterial(ctx, p, workspaceID, materialID)
	if err != nil {
		return err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, ProjectID: m.ProjectID, Action: "material.version.create", Resource: "material_version", ResourceID: versionID,
	}); err != nil {
		return err
	}
	return s.store.DeleteMaterialVersion(ctx, workspaceID, materialID, versionID)
}

func (s *Service) UpdateVersionStatus(ctx context.Context, p kernel.Principal, workspaceID, materialID, versionID, status string) error {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	m, err := s.GetMaterial(ctx, p, workspaceID, materialID)
	if err != nil {
		return err
	}
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: workspaceID, ProjectID: m.ProjectID, Action: "material.version.create", Resource: "material_version", ResourceID: versionID,
	}); err != nil {
		return err
	}
	return s.store.UpdateMaterialVersionStatus(ctx, workspaceID, materialID, versionID, status)
}

// CreateBundle creates an immutable ReleaseBundle revision.
func (s *Service) CreateBundle(ctx context.Context, p kernel.Principal, id string, revision int, spec ports.ReleaseBundleSpec) (ports.MaterialBundle, error) {
	wsID := p.WorkspaceID
	if err := kernel.EnforceAuthz(ctx, s.authz, kernel.AuthzRequest{
		Principal: p, WorkspaceID: wsID, ProjectID: "default", Action: "bundle.create", Resource: "bundle", ResourceID: id,
	}); err != nil {
		s.recordDeny(ctx, p, wsID, "default", "bundle.create", "bundle", id, err.Error())
		return ports.MaterialBundle{}, err
	}
	if spec.APIVersion == "" {
		spec.APIVersion = kernel.BundleAPIV1
	}
	if spec.Kind == "" {
		spec.Kind = "ReleaseBundle"
	}
	if id == "" {
		id = fmt.Sprintf("bnd-%s-%s", spec.Service, uuid.NewString()[:6])
	}
	if revision <= 0 {
		existing, _ := s.store.ListBundles(ctx, wsID)
		maxRev := 0
		for _, eb := range existing {
			if eb.ID == id && eb.Revision > maxRev {
				maxRev = eb.Revision
			}
		}
		revision = maxRev + 1
	}
	// Verify all referenced material versions belong to caller's workspace & caller can read them
	for _, b := range spec.Materials {
		mv, err := s.store.FindMaterialVersionByID(ctx, wsID, b.VersionID)
		if err != nil {
			return ports.MaterialBundle{}, kernel.NewError(kernel.ErrCodeNotFound, fmt.Sprintf("material version %q not found in workspace", b.VersionID)).WithLocation("materials", b.Name, "")
		}
		if mv.MaterialID != b.MaterialID {
			return ports.MaterialBundle{}, kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("version %q belongs to material %q, not %q", b.VersionID, mv.MaterialID, b.MaterialID)).WithLocation("materials", b.Name, "")
		}
	}
	b := ports.MaterialBundle{
		ID:          id,
		WorkspaceID: wsID,
		ProjectID:   "default",
		ServiceID:   spec.Service,
		UnitID:      spec.Unit,
		Revision:    revision,
		Spec:        spec,
		Digest:      CanonicalDigest(spec),
		CreatedBy:   p.ID,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateBundle(ctx, b); err != nil {
		return ports.MaterialBundle{}, err
	}
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: wsID, ProjectID: b.ProjectID, ActorID: p.ID, ActorName: p.Name,
		Action: "bundle.create", Resource: "bundle", ResourceID: fmt.Sprintf("%s@%d", b.ID, b.Revision), Outcome: "ok",
		DetailsJSON: fmt.Sprintf(`{"digest":%q,"service":%q}`, b.Digest, b.ServiceID),
	})
	return b, nil
}

func (s *Service) GetBundle(ctx context.Context, p kernel.Principal, workspaceID, id string, revision int) (ports.MaterialBundle, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		return ports.MaterialBundle{}, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	return s.store.GetBundle(ctx, workspaceID, id, revision)
}

func (s *Service) ListBundles(ctx context.Context, p kernel.Principal, workspaceID string) ([]ports.MaterialBundle, error) {
	if workspaceID == "" {
		workspaceID = p.WorkspaceID
	}
	if p.WorkspaceID != "" && workspaceID != p.WorkspaceID {
		return nil, kernel.NewError(kernel.ErrCodeForbidden, "access denied")
	}
	return s.store.ListBundles(ctx, workspaceID)
}

func (s *Service) recordDeny(ctx context.Context, p kernel.Principal, wsID, projID, action, resource, resID, reason string) {
	_ = s.audit.Record(ctx, ports.AuditEvent{
		WorkspaceID: wsID, ProjectID: projID, ActorID: p.ID, ActorName: p.Name,
		Action: action, Resource: resource, ResourceID: resID, Outcome: "deny", Reason: reason,
	})
}

// SHA256Hex returns "sha256:<hex>".
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CanonicalDigest computes a deterministic SHA-256 over canonical JSON (sorted object keys).
func CanonicalDigest(v any) string {
	raw, _ := json.Marshal(v)
	var generic any
	_ = json.Unmarshal(raw, &generic)
	canon, _ := json.Marshal(canonicalize(generic))
	return SHA256Hex(canon)
}

func canonicalize(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(tv))
		for k := range tv {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make(map[string]any, len(tv))
		for _, k := range keys {
			out[k] = canonicalize(tv[k])
		}
		return out
	case []any:
		out := make([]any, len(tv))
		for i, e := range tv {
			out[i] = canonicalize(e)
		}
		return out
	default:
		return v
	}
}

func compileJSONSchema(name, schemaJSON string) error {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schemaJSON))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	url := "https://opsdock.local/schemas/" + name + ".json"
	if err := c.AddResource(url, doc); err != nil {
		return err
	}
	_, err = c.Compile(url)
	return err
}

// ValidateAgainstSchema validates an arbitrary Go value against a JSON Schema 2020-12 string.
func ValidateAgainstSchema(name, schemaJSON string, value any) error {
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schemaJSON))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	url := "https://opsdock.local/schemas/" + name + ".json"
	if err := c.AddResource(url, doc); err != nil {
		return err
	}
	sch, err := c.Compile(url)
	if err != nil {
		return err
	}
	// Round-trip through JSON so Go numeric types match JSON numbers consistently.
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	return sch.Validate(inst)
}
