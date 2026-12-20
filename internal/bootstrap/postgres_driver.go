//go:build !opsdock_minimal

package bootstrap

import (
	"context"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

func init() {
	StoreOpeners["postgres"] = func(ctx context.Context, cfg kernel.Config, sec ports.SecretStore) (ports.Store, error) {
		dsn, err := sec.Resolve(ctx, cfg.Storage.DSNRef)
		if err != nil {
			return nil, err
		}
		return postgres.Open(ctx, dsn)
	}
}
