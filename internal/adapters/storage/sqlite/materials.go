package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// --- Materials & Schemas ---

func (s *Store) UpsertMaterialType(ctx context.Context, mt ports.MaterialType) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO material_types(id, contract_version, owner_plugin, display_name, family, actions_json, schema_version, ui_component, active)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET contract_version=excluded.contract_version, owner_plugin=excluded.owner_plugin,
		display_name=excluded.display_name, family=excluded.family, actions_json=excluded.actions_json,
		schema_version=excluded.schema_version, ui_component=excluded.ui_component, active=excluded.active`,
		mt.ID, mt.ContractVersion, mt.OwnerPlugin, mt.DisplayName, mt.Family, mustJSON(mt.Actions), mt.SchemaVersion, mt.UIComponent, boolToInt(mt.Active))
	return err
}

func (s *Store) ListMaterialTypes(ctx context.Context) ([]ports.MaterialType, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, contract_version, owner_plugin, display_name, family, actions_json, schema_version, ui_component, active FROM material_types ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MaterialType{}
	for rows.Next() {
		var mt ports.MaterialType
		var actJSON string
		var active int
		if err := rows.Scan(&mt.ID, &mt.ContractVersion, &mt.OwnerPlugin, &mt.DisplayName, &mt.Family, &actJSON, &mt.SchemaVersion, &mt.UIComponent, &active); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(actJSON), &mt.Actions)
		mt.Active = active != 0
		out = append(out, mt)
	}
	return out, rows.Err()
}

func (s *Store) GetMaterialType(ctx context.Context, id string) (ports.MaterialType, error) {
	var mt ports.MaterialType
	var actJSON string
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT id, contract_version, owner_plugin, display_name, family, actions_json, schema_version, ui_component, active FROM material_types WHERE id=?`, id).Scan(
		&mt.ID, &mt.ContractVersion, &mt.OwnerPlugin, &mt.DisplayName, &mt.Family, &actJSON, &mt.SchemaVersion, &mt.UIComponent, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return mt, kernel.NewError(kernel.ErrCodeNotFound, "material type not found")
	}
	_ = json.Unmarshal([]byte(actJSON), &mt.Actions)
	mt.Active = active != 0
	return mt, err
}

func (s *Store) CreateMaterialSchema(ctx context.Context, ms ports.MaterialSchema) error {
	if ms.CreatedAt.IsZero() {
		ms.CreatedAt = time.Now().UTC()
	}
	var existingDigest string
	err := s.db.QueryRowContext(ctx, `SELECT digest FROM material_schemas WHERE type_id=? AND schema_version=?`, ms.TypeID, ms.SchemaVersion).Scan(&existingDigest)
	if err == nil {
		if existingDigest == ms.Digest {
			return nil
		}
		return kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("schema %s@v%d already exists with different digest", ms.TypeID, ms.SchemaVersion))
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO material_schemas(type_id, schema_version, schema_json, ui_hints_json, digest, created_at) VALUES(?,?,?,?,?,?)`,
		ms.TypeID, ms.SchemaVersion, ms.SchemaJSON, ms.UIHintsJSON, ms.Digest, ts(ms.CreatedAt))
	return mapConflict(err, "material schema already exists")
}

func (s *Store) GetMaterialSchema(ctx context.Context, typeID string, version int) (ports.MaterialSchema, error) {
	var ms ports.MaterialSchema
	var ca string
	err := s.db.QueryRowContext(ctx, `SELECT type_id, schema_version, schema_json, ui_hints_json, digest, created_at FROM material_schemas WHERE type_id=? AND schema_version=?`,
		typeID, version).Scan(&ms.TypeID, &ms.SchemaVersion, &ms.SchemaJSON, &ms.UIHintsJSON, &ms.Digest, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return ms, kernel.NewError(kernel.ErrCodeNotFound, "material schema not found")
	}
	ms.CreatedAt = parseTS(ca)
	return ms, err
}

func (s *Store) CreateMaterial(ctx context.Context, m ports.Material) error {
	now := time.Now().UTC()
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	if m.UpdatedAt.IsZero() {
		m.UpdatedAt = now
	}
	if m.Status == "" {
		m.Status = "active"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO materials(id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		m.ID, m.WorkspaceID, m.ProjectID, m.TypeID, m.Name, m.Owner, m.Status, ts(m.CreatedAt), ts(m.UpdatedAt))
	return mapConflict(err, "material already exists")
}

func (s *Store) GetMaterial(ctx context.Context, workspaceID, id string) (ports.Material, error) {
	var m ports.Material
	var ca, ua string
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at FROM materials WHERE workspace_id=? AND id=?`,
		workspaceID, id).Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.TypeID, &m.Name, &m.Owner, &m.Status, &ca, &ua)
	if errors.Is(err, sql.ErrNoRows) {
		return m, kernel.NewError(kernel.ErrCodeNotFound, "material not found")
	}
	m.CreatedAt = parseTS(ca)
	m.UpdatedAt = parseTS(ua)
	return m, err
}

func (s *Store) ListMaterials(ctx context.Context, workspaceID string) ([]ports.Material, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at FROM materials WHERE workspace_id=? ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Material{}
	for rows.Next() {
		var m ports.Material
		var ca, ua string
		if err := rows.Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.TypeID, &m.Name, &m.Owner, &m.Status, &ca, &ua); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTS(ca)
		m.UpdatedAt = parseTS(ua)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMaterialStatus(ctx context.Context, workspaceID, id, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE materials SET status=?, updated_at=? WHERE workspace_id=? AND id=?`, status, ts(time.Now().UTC()), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeNotFound, "material not found")
	}
	return nil
}

func (s *Store) CreateMaterialVersion(ctx context.Context, mv ports.MaterialVersion) error {
	if mv.CreatedAt.IsZero() {
		mv.CreatedAt = time.Now().UTC()
	}
	if mv.Status == "" {
		mv.Status = "active"
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO material_versions(workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		mv.WorkspaceID, mv.MaterialID, mv.ID, mv.ProjectID, mv.TypeID, mv.Tag, mv.SchemaVersion, mv.Source, mv.ContentRef, mv.Digest, mustJSON(mv.Metadata), mustJSON(mv.Requires), mv.Status, mv.CreatedBy, ts(mv.CreatedAt))
	return mapConflict(err, "material version already exists")
}

func (s *Store) scanMaterialVersion(row interface{ Scan(...any) error }) (ports.MaterialVersion, error) {
	var mv ports.MaterialVersion
	var metaJSON, reqJSON, ca string
	err := row.Scan(&mv.WorkspaceID, &mv.MaterialID, &mv.ID, &mv.ProjectID, &mv.TypeID, &mv.Tag, &mv.SchemaVersion, &mv.Source, &mv.ContentRef, &mv.Digest, &metaJSON, &reqJSON, &mv.Status, &mv.CreatedBy, &ca)
	if errors.Is(err, sql.ErrNoRows) {
		return mv, kernel.NewError(kernel.ErrCodeNotFound, "material version not found")
	}
	mv.Metadata = map[string]any{}
	_ = json.Unmarshal([]byte(metaJSON), &mv.Metadata)
	mv.Requires = map[string]any{}
	_ = json.Unmarshal([]byte(reqJSON), &mv.Requires)
	mv.CreatedAt = parseTS(ca)
	return mv, err
}

func (s *Store) GetMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) (ports.MaterialVersion, error) {
	return s.scanMaterialVersion(s.db.QueryRowContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=? AND material_id=? AND version_id=?`, workspaceID, materialID, versionID))
}

func (s *Store) FindMaterialVersionByID(ctx context.Context, workspaceID, versionID string) (ports.MaterialVersion, error) {
	return s.scanMaterialVersion(s.db.QueryRowContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=? AND version_id=?`, workspaceID, versionID))
}

func (s *Store) ListMaterialVersions(ctx context.Context, workspaceID, materialID string) ([]ports.MaterialVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=? AND material_id=? ORDER BY created_at DESC`, workspaceID, materialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MaterialVersion{}
	for rows.Next() {
		mv, err := s.scanMaterialVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, mv)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMaterialVersionStatus(ctx context.Context, workspaceID, materialID, versionID, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE material_versions SET status=? WHERE workspace_id=? AND material_id=? AND version_id=?`, status, workspaceID, materialID, versionID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeNotFound, "material version not found")
	}
	return nil
}

func (s *Store) CountMaterialVersionReferences(ctx context.Context, workspaceID, versionID string) (int, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM material_version_refs WHERE workspace_id=? AND version_id=?`, workspaceID, versionID).Scan(&cnt)
	return cnt, err
}

func (s *Store) DeleteMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) error {
	cnt, err := s.CountMaterialVersionReferences(ctx, workspaceID, versionID)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("material version %s is still referenced by %d bundle/plan/release records", versionID, cnt))
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM material_versions WHERE workspace_id=? AND material_id=? AND version_id=?`, workspaceID, materialID, versionID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeNotFound, "material version not found")
	}
	return nil
}

// --- Templates & Bundles ---

func (s *Store) CreateTemplate(ctx context.Context, tpl ports.ServiceTemplate) error {
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO service_templates(workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		tpl.WorkspaceID, tpl.ID, tpl.Version, tpl.ProjectID, tpl.Name, tpl.DeployerType, tpl.ParametersJSON, mustJSON(tpl.Defaults), mustJSON(tpl.ProtectedFields), tpl.TemplateBody, tpl.Digest, tpl.CreatedBy, ts(tpl.CreatedAt))
	return mapConflict(err, "template version already exists")
}

func (s *Store) GetTemplate(ctx context.Context, workspaceID, id string, version int) (ports.ServiceTemplate, error) {
	var tpl ports.ServiceTemplate
	var defJSON, protJSON, ca string
	var err error
	if version > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
			FROM service_templates WHERE workspace_id=? AND id=? AND version=?`, workspaceID, id, version).Scan(
			&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &ca)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
			FROM service_templates WHERE workspace_id=? AND id=? ORDER BY version DESC LIMIT 1`, workspaceID, id).Scan(
			&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &ca)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return tpl, kernel.NewError(kernel.ErrCodeNotFound, "template not found")
	}
	_ = json.Unmarshal([]byte(defJSON), &tpl.Defaults)
	_ = json.Unmarshal([]byte(protJSON), &tpl.ProtectedFields)
	tpl.CreatedAt = parseTS(ca)
	return tpl, err
}

func (s *Store) ListTemplates(ctx context.Context, workspaceID string) ([]ports.ServiceTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
		FROM service_templates WHERE workspace_id=? ORDER BY id, version DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ServiceTemplate{}
	for rows.Next() {
		var tpl ports.ServiceTemplate
		var defJSON, protJSON, ca string
		if err := rows.Scan(&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &ca); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(defJSON), &tpl.Defaults)
		_ = json.Unmarshal([]byte(protJSON), &tpl.ProtectedFields)
		tpl.CreatedAt = parseTS(ca)
		out = append(out, tpl)
	}
	return out, rows.Err()
}

func (s *Store) CreateBundle(ctx context.Context, b ports.MaterialBundle) error {
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO material_bundles(workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		b.WorkspaceID, b.ID, b.Revision, b.ProjectID, b.ServiceID, b.UnitID, mustJSON(b.Spec), b.Digest, b.CreatedBy, ts(b.CreatedAt))
	if err != nil {
		return mapConflict(err, "bundle revision already exists")
	}
	for _, m := range b.Spec.Materials {
		_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES(?,?,?,?)`,
			b.WorkspaceID, m.VersionID, "bundle", fmt.Sprintf("%s@%d", b.ID, b.Revision))
	}
	for _, t := range b.Spec.Targets {
		for _, ov := range t.MaterialOverrides {
			_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES(?,?,?,?)`,
				b.WorkspaceID, ov.VersionID, "bundle", fmt.Sprintf("%s@%d", b.ID, b.Revision))
		}
	}
	return tx.Commit()
}

func (s *Store) GetBundle(ctx context.Context, workspaceID, id string, revision int) (ports.MaterialBundle, error) {
	var b ports.MaterialBundle
	var specJSON, ca string
	var err error
	if revision > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
			FROM material_bundles WHERE workspace_id=? AND id=? AND revision=?`, workspaceID, id, revision).Scan(
			&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &ca)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
			FROM material_bundles WHERE workspace_id=? AND id=? ORDER BY revision DESC LIMIT 1`, workspaceID, id).Scan(
			&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &ca)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return b, kernel.NewError(kernel.ErrCodeNotFound, "bundle not found")
	}
	_ = json.Unmarshal([]byte(specJSON), &b.Spec)
	b.CreatedAt = parseTS(ca)
	return b, err
}

func (s *Store) ListBundles(ctx context.Context, workspaceID string) ([]ports.MaterialBundle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
		FROM material_bundles WHERE workspace_id=? ORDER BY id, revision DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MaterialBundle{}
	for rows.Next() {
		var b ports.MaterialBundle
		var specJSON, ca string
		if err := rows.Scan(&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &ca); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(specJSON), &b.Spec)
		b.CreatedAt = parseTS(ca)
		out = append(out, b)
	}
	return out, rows.Err()
}
