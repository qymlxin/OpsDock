-- +goose Up
CREATE TABLE IF NOT EXISTS edition_state (
    id TEXT PRIMARY KEY,
    active_edition TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS edition_feature_catalog (
    feature_key TEXT PRIMARY KEY,
    plugin_id TEXT NOT NULL DEFAULT '',
    category TEXT NOT NULL DEFAULT 'core',
    min_edition TEXT NOT NULL DEFAULT 'personal',
    default_enabled INTEGER NOT NULL DEFAULT 1,
    title_zh TEXT NOT NULL,
    title_en TEXT NOT NULL,
    description_zh TEXT NOT NULL DEFAULT '',
    description_en TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS edition_feature_overrides (
    feature_key TEXT PRIMARY KEY,
    state TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS edition_feature_overrides;
DROP TABLE IF EXISTS edition_feature_catalog;
DROP TABLE IF EXISTS edition_state;
