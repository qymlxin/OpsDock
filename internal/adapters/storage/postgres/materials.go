package postgres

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

// --- Materials, Schemas, Templates & Bundles ---

func (s *Store) UpsertMaterialType(ctx context.Context, mt ports.MaterialType) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO material_types(id, contract_version, owner_plugin, display_name, family, actions_json, schema_version, ui_component, active)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT(id) DO UPDATE SET contract_version=EXCLUDED.contract_version, owner_plugin=EXCLUDED.owner_plugin,
		display_name=EXCLUDED.display_name, family=EXCLUDED.family, actions_json=EXCLUDED.actions_json,
		schema_version=EXCLUDED.schema_version, ui_component=EXCLUDED.ui_component, active=EXCLUDED.active`,
		mt.ID, mt.ContractVersion, mt.OwnerPlugin, mt.DisplayName, mt.Family, mustJSON(mt.Actions), mt.SchemaVersion, mt.UIComponent, mt.Active)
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
		if err := rows.Scan(&mt.ID, &mt.ContractVersion, &mt.OwnerPlugin, &mt.DisplayName, &mt.Family, &actJSON, &mt.SchemaVersion, &mt.UIComponent, &mt.Active); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(actJSON), &mt.Actions)
		out = append(out, mt)
	}
	return out, rows.Err()
}

func (s *Store) GetMaterialType(ctx context.Context, id string) (ports.MaterialType, error) {
	var mt ports.MaterialType
	var actJSON string
	err := s.db.QueryRowContext(ctx, `SELECT id, contract_version, owner_plugin, display_name, family, actions_json, schema_version, ui_component, active FROM material_types WHERE id=$1`, id).Scan(
		&mt.ID, &mt.ContractVersion, &mt.OwnerPlugin, &mt.DisplayName, &mt.Family, &actJSON, &mt.SchemaVersion, &mt.UIComponent, &mt.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return mt, kernel.NewError(kernel.ErrCodeNotFound, "material type not found")
	}
	_ = json.Unmarshal([]byte(actJSON), &mt.Actions)
	return mt, err
}

func (s *Store) CreateMaterialSchema(ctx context.Context, ms ports.MaterialSchema) error {
	if ms.CreatedAt.IsZero() {
		ms.CreatedAt = time.Now().UTC()
	}
	var existingDigest string
	err := s.db.QueryRowContext(ctx, `SELECT digest FROM material_schemas WHERE type_id=$1 AND schema_version=$2`, ms.TypeID, ms.SchemaVersion).Scan(&existingDigest)
	if err == nil {
		if existingDigest == ms.Digest {
			return nil
		}
		return kernel.NewError(kernel.ErrCodeVersionConflict, fmt.Sprintf("schema %s@v%d already exists with different digest", ms.TypeID, ms.SchemaVersion))
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO material_schemas(type_id, schema_version, schema_json, ui_hints_json, digest, created_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(type_id, schema_version) DO NOTHING`,
		ms.TypeID, ms.SchemaVersion, ms.SchemaJSON, ms.UIHintsJSON, ms.Digest, ms.CreatedAt.UTC())
	return nil
}

func (s *Store) GetMaterialSchema(ctx context.Context, typeID string, version int) (ports.MaterialSchema, error) {
	var ms ports.MaterialSchema
	err := s.db.QueryRowContext(ctx, `SELECT type_id, schema_version, schema_json, ui_hints_json, digest, created_at FROM material_schemas WHERE type_id=$1 AND schema_version=$2`,
		typeID, version).Scan(&ms.TypeID, &ms.SchemaVersion, &ms.SchemaJSON, &ms.UIHintsJSON, &ms.Digest, &ms.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ms, kernel.NewError(kernel.ErrCodeNotFound, "material schema not found")
	}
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
	_, err := s.db.ExecContext(ctx, `INSERT INTO materials(id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		m.ID, m.WorkspaceID, m.ProjectID, m.TypeID, m.Name, m.Owner, m.Status, m.CreatedAt.UTC(), m.UpdatedAt.UTC())
	return mapConflict(err, "material already exists")
}

func (s *Store) GetMaterial(ctx context.Context, workspaceID, id string) (ports.Material, error) {
	var m ports.Material
	err := s.db.QueryRowContext(ctx, `SELECT id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at FROM materials WHERE workspace_id=$1 AND id=$2`,
		workspaceID, id).Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.TypeID, &m.Name, &m.Owner, &m.Status, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, kernel.NewError(kernel.ErrCodeNotFound, "material not found")
	}
	return m, err
}

func (s *Store) ListMaterials(ctx context.Context, workspaceID string) ([]ports.Material, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id, project_id, type_id, name, owner, status, created_at, updated_at FROM materials WHERE workspace_id=$1 ORDER BY created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.Material{}
	for rows.Next() {
		var m ports.Material
		if err := rows.Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.TypeID, &m.Name, &m.Owner, &m.Status, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMaterialStatus(ctx context.Context, workspaceID, id, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE materials SET status=$1, updated_at=$2 WHERE workspace_id=$3 AND id=$4`, status, time.Now().UTC(), workspaceID, id)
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
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		mv.WorkspaceID, mv.MaterialID, mv.ID, mv.ProjectID, mv.TypeID, mv.Tag, mv.SchemaVersion, mv.Source, mv.ContentRef, mv.Digest, mustJSON(mv.Metadata), mustJSON(mv.Requires), mv.Status, mv.CreatedBy, mv.CreatedAt.UTC())
	return mapConflict(err, "material version already exists")
}

func (s *Store) scanMV(row interface{ Scan(...any) error }) (ports.MaterialVersion, error) {
	var mv ports.MaterialVersion
	var metaJSON, reqJSON string
	err := row.Scan(&mv.WorkspaceID, &mv.MaterialID, &mv.ID, &mv.ProjectID, &mv.TypeID, &mv.Tag, &mv.SchemaVersion, &mv.Source, &mv.ContentRef, &mv.Digest, &metaJSON, &reqJSON, &mv.Status, &mv.CreatedBy, &mv.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return mv, kernel.NewError(kernel.ErrCodeNotFound, "material version not found")
	}
	mv.Metadata = map[string]any{}
	_ = json.Unmarshal([]byte(metaJSON), &mv.Metadata)
	mv.Requires = map[string]any{}
	_ = json.Unmarshal([]byte(reqJSON), &mv.Requires)
	return mv, err
}

func (s *Store) GetMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) (ports.MaterialVersion, error) {
	return s.scanMV(s.db.QueryRowContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=$1 AND material_id=$2 AND version_id=$3`, workspaceID, materialID, versionID))
}

func (s *Store) FindMaterialVersionByID(ctx context.Context, workspaceID, versionID string) (ports.MaterialVersion, error) {
	return s.scanMV(s.db.QueryRowContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=$1 AND version_id=$2`, workspaceID, versionID))
}

func (s *Store) ListMaterialVersions(ctx context.Context, workspaceID, materialID string) ([]ports.MaterialVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, material_id, version_id, project_id, type_id, tag, schema_version, source, content_ref, digest, metadata_json, requires_json, status, created_by, created_at
		FROM material_versions WHERE workspace_id=$1 AND material_id=$2 ORDER BY created_at DESC`, workspaceID, materialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MaterialVersion{}
	for rows.Next() {
		mv, err := s.scanMV(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, mv)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMaterialVersionStatus(ctx context.Context, workspaceID, materialID, versionID, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE material_versions SET status=$1 WHERE workspace_id=$2 AND material_id=$3 AND version_id=$4`, status, workspaceID, materialID, versionID)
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
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM material_version_refs WHERE workspace_id=$1 AND version_id=$2`, workspaceID, versionID).Scan(&cnt)
	return cnt, err
}

func (s *Store) DeleteMaterialVersion(ctx context.Context, workspaceID, materialID, versionID string) error {
	cnt, err := s.CountMaterialVersionReferences(ctx, workspaceID, versionID)
	if err != nil {
		return err
	}
	if cnt > 0 {
		return kernel.NewError(kernel.ErrCodeConflict, fmt.Sprintf("material version %s is still referenced by %d records", versionID, cnt))
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM material_versions WHERE workspace_id=$1 AND material_id=$2 AND version_id=$3`, workspaceID, materialID, versionID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return kernel.NewError(kernel.ErrCodeNotFound, "material version not found")
	}
	return nil
}

func (s *Store) CreateTemplate(ctx context.Context, tpl ports.ServiceTemplate) error {
	if tpl.CreatedAt.IsZero() {
		tpl.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO service_templates(workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		tpl.WorkspaceID, tpl.ID, tpl.Version, tpl.ProjectID, tpl.Name, tpl.DeployerType, tpl.ParametersJSON, mustJSON(tpl.Defaults), mustJSON(tpl.ProtectedFields), tpl.TemplateBody, tpl.Digest, tpl.CreatedBy, tpl.CreatedAt.UTC())
	return mapConflict(err, "template version already exists")
}

func (s *Store) GetTemplate(ctx context.Context, workspaceID, id string, version int) (ports.ServiceTemplate, error) {
	var tpl ports.ServiceTemplate
	var defJSON, protJSON string
	var err error
	if version > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
			FROM service_templates WHERE workspace_id=$1 AND id=$2 AND version=$3`, workspaceID, id, version).Scan(
			&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &tpl.CreatedAt)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
			FROM service_templates WHERE workspace_id=$1 AND id=$2 ORDER BY version DESC LIMIT 1`, workspaceID, id).Scan(
			&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &tpl.CreatedAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return tpl, kernel.NewError(kernel.ErrCodeNotFound, "template not found")
	}
	_ = json.Unmarshal([]byte(defJSON), &tpl.Defaults)
	_ = json.Unmarshal([]byte(protJSON), &tpl.ProtectedFields)
	return tpl, err
}

func (s *Store) ListTemplates(ctx context.Context, workspaceID string) ([]ports.ServiceTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, version, project_id, name, deployer_type, parameters_json, defaults_json, protected_fields_json, template_body, digest, created_by, created_at
		FROM service_templates WHERE workspace_id=$1 ORDER BY id, version DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.ServiceTemplate{}
	for rows.Next() {
		var tpl ports.ServiceTemplate
		var defJSON, protJSON string
		if err := rows.Scan(&tpl.WorkspaceID, &tpl.ID, &tpl.Version, &tpl.ProjectID, &tpl.Name, &tpl.DeployerType, &tpl.ParametersJSON, &defJSON, &protJSON, &tpl.TemplateBody, &tpl.Digest, &tpl.CreatedBy, &tpl.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(defJSON), &tpl.Defaults)
		_ = json.Unmarshal([]byte(protJSON), &tpl.ProtectedFields)
		out = append(out, tpl)
	}
	return out, rows.Err()
}

func (s *Store) CreateBundle(ctx context.Context, b ports.MaterialBundle) error {
	if b.CreatedAt.IsZero() {
		b.CreatedAt = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO material_bundles(workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		b.WorkspaceID, b.ID, b.Revision, b.ProjectID, b.ServiceID, b.UnitID, mustJSON(b.Spec), b.Digest, b.CreatedBy, b.CreatedAt.UTC())
	if err != nil {
		return mapConflict(err, "bundle revision already exists")
	}
	for _, m := range b.Spec.Materials {
		_, _ = tx.ExecContext(ctx, `INSERT INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
			b.WorkspaceID, m.VersionID, "bundle", fmt.Sprintf("%s@%d", b.ID, b.Revision))
	}
	for _, t := range b.Spec.Targets {
		for _, ov := range t.MaterialOverrides {
			_, _ = tx.ExecContext(ctx, `INSERT INTO material_version_refs(workspace_id, version_id, ref_kind, ref_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
				b.WorkspaceID, ov.VersionID, "bundle", fmt.Sprintf("%s@%d", b.ID, b.Revision))
		}
	}
	return tx.Commit()
}

func (s *Store) GetBundle(ctx context.Context, workspaceID, id string, revision int) (ports.MaterialBundle, error) {
	var b ports.MaterialBundle
	var specJSON string
	var err error
	if revision > 0 {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
			FROM material_bundles WHERE workspace_id=$1 AND id=$2 AND revision=$3`, workspaceID, id, revision).Scan(
			&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &b.CreatedAt)
	} else {
		err = s.db.QueryRowContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
			FROM material_bundles WHERE workspace_id=$1 AND id=$2 ORDER BY revision DESC LIMIT 1`, workspaceID, id).Scan(
			&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &b.CreatedAt)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return b, kernel.NewError(kernel.ErrCodeNotFound, "bundle not found")
	}
	_ = json.Unmarshal([]byte(specJSON), &b.Spec)
	return b, err
}

func (s *Store) ListBundles(ctx context.Context, workspaceID string) ([]ports.MaterialBundle, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT workspace_id, id, revision, project_id, service_id, unit_id, spec_json, digest, created_by, created_at
		FROM material_bundles WHERE workspace_id=$1 ORDER BY id, revision DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.MaterialBundle{}
	for rows.Next() {
		var b ports.MaterialBundle
		var specJSON string
		if err := rows.Scan(&b.WorkspaceID, &b.ID, &b.Revision, &b.ProjectID, &b.ServiceID, &b.UnitID, &specJSON, &b.Digest, &b.CreatedBy, &b.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(specJSON), &b.Spec)
		out = append(out, b)
	}
	return out, rows.Err()
}
