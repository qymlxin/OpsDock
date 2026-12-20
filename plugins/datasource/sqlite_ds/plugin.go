package sqlite_ds

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"

	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

const PluginID = "datasource.sqlite"

type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) Descriptor() kernel.PluginDescriptor {
	return kernel.PluginDescriptor{
		ID:           PluginID,
		Version:      "1.0.0",
		Contract:     kernel.PluginContractV1,
		Kind:         kernel.KindDataSource,
		Requires:     []string{"database"},
		Roles:        []string{"api", "worker"},
		Capabilities: []string{"db.sqlite.query", "db.sqlite.change"},
		Permissions:  []string{"db.query.read", "db.ticket.execute"},
	}
}

func (f *Factory) ValidateConfig(map[string]any) error       { return nil }
func (f *Factory) New(map[string]any) (kernel.Plugin, error) { return &plugin{}, nil }

type SQLDriverRegistrar interface {
	RegisterDriver(d ports.SQLDriverExecutor)
}

type plugin struct{}

func (p *plugin) Register(_ context.Context, host kernel.PluginHost) error {
	raw, ok := host.LookupService("database.service")
	if !ok {
		return nil
	}
	if reg, ok := raw.(SQLDriverRegistrar); ok {
		reg.RegisterDriver(NewExecutor())
	}
	return nil
}
func (p *plugin) Start(context.Context) error  { return nil }
func (p *plugin) Health(context.Context) error { return nil }
func (p *plugin) Drain(context.Context) error  { return nil }
func (p *plugin) Stop(context.Context) error   { return nil }

// Executor runs real SQLite read-only queries (via PRAGMA query_only=ON) and approved SQL change tickets.
type Executor struct{}

func NewExecutor() *Executor  { return &Executor{} }
func (e *Executor) Engine() string { return "sqlite" }

func (e *Executor) QueryReadOnly(ctx context.Context, dsn, query string, maxRows int) ([]string, []map[string]any, bool, error) {
	if maxRows <= 0 {
		maxRows = 100
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, nil, false, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
		return nil, nil, false, err
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, nil, false, err
	}
	defer rows.Close()
	return scanRows(rows, maxRows)
}

func (e *Executor) ExecChange(ctx context.Context, dsn, sqlText string) (int64, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, strings.TrimSpace(sqlText))
	if err != nil {
		_ = tx.Rollback()
		return 0, err
	}
	affected, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return affected, nil
}

func scanRows(rows *sql.Rows, maxRows int) ([]string, []map[string]any, bool, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, false, err
	}
	out := make([]map[string]any, 0)
	truncated := false
	for rows.Next() {
		if len(out) >= maxRows {
			truncated = true
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, nil, false, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			switch v := vals[i].(type) {
			case []byte:
				row[c] = string(v)
			case nil:
				row[c] = nil
			default:
				row[c] = fmt.Sprint(v)
			}
		}
		out = append(out, row)
	}
	return cols, out, truncated, rows.Err()
}
