package postgres

import (
	"context"
	"database/sql"
	"errors"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Store) GetEditionState(ctx context.Context) (ports.EditionState, error) {
	var st ports.EditionState
	err := s.db.QueryRowContext(ctx, `SELECT id,active_edition,revision,updated_by,updated_at FROM edition_state WHERE id='default'`).
		Scan(&st.ID, &st.ActiveEdition, &st.Revision, &st.UpdatedBy, &st.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return st, kernel.NewError(kernel.ErrCodeNotFound, "edition state not initialized")
	}
	return st, err
}

func (s *Store) SetEditionState(ctx context.Context, st ports.EditionState) error {
	if st.ID == "" {
		st.ID = "default"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_state(id,active_edition,revision,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5)
		 ON CONFLICT(id) DO UPDATE SET active_edition=EXCLUDED.active_edition,revision=EXCLUDED.revision,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		st.ID, st.ActiveEdition, st.Revision, st.UpdatedBy, st.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListFeatureCatalog(ctx context.Context) ([]ports.FeatureCatalogItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT feature_key,plugin_id,category,min_edition,default_enabled,title_zh,title_en,description_zh,description_en,updated_at FROM edition_feature_catalog ORDER BY category ASC, feature_key ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FeatureCatalogItem{}
	for rows.Next() {
		var x ports.FeatureCatalogItem
		if err := rows.Scan(&x.Key, &x.PluginID, &x.Category, &x.MinEdition, &x.DefaultEnabled, &x.TitleZh, &x.TitleEn, &x.DescriptionZh, &x.DescriptionEn, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureCatalogItem(ctx context.Context, item ports.FeatureCatalogItem) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_feature_catalog(feature_key,plugin_id,category,min_edition,default_enabled,title_zh,title_en,description_zh,description_en,updated_at)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 ON CONFLICT(feature_key) DO UPDATE SET plugin_id=EXCLUDED.plugin_id,category=EXCLUDED.category,min_edition=EXCLUDED.min_edition,default_enabled=EXCLUDED.default_enabled,title_zh=EXCLUDED.title_zh,title_en=EXCLUDED.title_en,description_zh=EXCLUDED.description_zh,description_en=EXCLUDED.description_en,updated_at=EXCLUDED.updated_at`,
		item.Key, item.PluginID, item.Category, item.MinEdition, item.DefaultEnabled, item.TitleZh, item.TitleEn, item.DescriptionZh, item.DescriptionEn, item.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) ListFeatureOverrides(ctx context.Context) ([]ports.FeatureOverride, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT feature_key,state,reason,updated_by,updated_at FROM edition_feature_overrides ORDER BY feature_key ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ports.FeatureOverride{}
	for rows.Next() {
		var x ports.FeatureOverride
		if err := rows.Scan(&x.FeatureKey, &x.State, &x.Reason, &x.UpdatedBy, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureOverride(ctx context.Context, ov ports.FeatureOverride) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_feature_overrides(feature_key,state,reason,updated_by,updated_at)
		 VALUES($1,$2,$3,$4,$5)
		 ON CONFLICT(feature_key) DO UPDATE SET state=EXCLUDED.state,reason=EXCLUDED.reason,updated_by=EXCLUDED.updated_by,updated_at=EXCLUDED.updated_at`,
		ov.FeatureKey, ov.State, ov.Reason, ov.UpdatedBy, ov.UpdatedAt.UTC(),
	)
	return err
}

func (s *Store) DeleteFeatureOverride(ctx context.Context, featureKey string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM edition_feature_overrides WHERE feature_key=$1`, featureKey)
	return err
}
