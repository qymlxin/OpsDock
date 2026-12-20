package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func (s *Store) GetEditionState(ctx context.Context) (ports.EditionState, error) {
	var st ports.EditionState
	var ts string
	err := s.db.QueryRowContext(ctx, `SELECT id,active_edition,revision,updated_by,updated_at FROM edition_state WHERE id='default'`).
		Scan(&st.ID, &st.ActiveEdition, &st.Revision, &st.UpdatedBy, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return st, kernel.NewError(kernel.ErrCodeNotFound, "edition state not initialized")
	}
	if err != nil {
		return st, err
	}
	st.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
	return st, nil
}

func (s *Store) SetEditionState(ctx context.Context, st ports.EditionState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st.ID == "" {
		st.ID = "default"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_state(id,active_edition,revision,updated_by,updated_at)
		 VALUES(?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET active_edition=excluded.active_edition,revision=excluded.revision,updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		st.ID, st.ActiveEdition, st.Revision, st.UpdatedBy, st.UpdatedAt.UTC().Format(time.RFC3339Nano),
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
		var def int
		var ts string
		if err := rows.Scan(&x.Key, &x.PluginID, &x.Category, &x.MinEdition, &def, &x.TitleZh, &x.TitleEn, &x.DescriptionZh, &x.DescriptionEn, &ts); err != nil {
			return nil, err
		}
		x.DefaultEnabled = def != 0
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureCatalogItem(ctx context.Context, item ports.FeatureCatalogItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	def := 0
	if item.DefaultEnabled {
		def = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_feature_catalog(feature_key,plugin_id,category,min_edition,default_enabled,title_zh,title_en,description_zh,description_en,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(feature_key) DO UPDATE SET plugin_id=excluded.plugin_id,category=excluded.category,min_edition=excluded.min_edition,default_enabled=excluded.default_enabled,title_zh=excluded.title_zh,title_en=excluded.title_en,description_zh=excluded.description_zh,description_en=excluded.description_en,updated_at=excluded.updated_at`,
		item.Key, item.PluginID, item.Category, item.MinEdition, def, item.TitleZh, item.TitleEn, item.DescriptionZh, item.DescriptionEn, item.UpdatedAt.UTC().Format(time.RFC3339Nano),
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
		var ts string
		if err := rows.Scan(&x.FeatureKey, &x.State, &x.Reason, &x.UpdatedBy, &ts); err != nil {
			return nil, err
		}
		x.UpdatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) UpsertFeatureOverride(ctx context.Context, ov ports.FeatureOverride) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO edition_feature_overrides(feature_key,state,reason,updated_by,updated_at)
		 VALUES(?,?,?,?,?)
		 ON CONFLICT(feature_key) DO UPDATE SET state=excluded.state,reason=excluded.reason,updated_by=excluded.updated_by,updated_at=excluded.updated_at`,
		ov.FeatureKey, ov.State, ov.Reason, ov.UpdatedBy, ov.UpdatedAt.UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) DeleteFeatureOverride(ctx context.Context, featureKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM edition_feature_overrides WHERE feature_key=?`, featureKey)
	return err
}
