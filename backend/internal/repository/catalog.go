package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// Catalog replaces one tenant environment inside a single transaction.
type Catalog struct {
	db *DB
}

func NewCatalog(db *DB) *Catalog {
	return &Catalog{db: db}
}

func (c *Catalog) Replace(ctx context.Context, tenantID, env string, services []model.Service, routes []model.Route, plugins []model.Plugin) (err error) {
	tx, err := c.db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) && err != nil {
			err = fmt.Errorf("%w; rollback: %v", err, rbErr)
		}
	}()

	if _, err = tx.Exec(ctx, `DELETE FROM plugins WHERE tenant_id = $1 AND environment = $2`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM routes WHERE tenant_id = $1 AND environment = $2`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM services WHERE tenant_id = $1 AND environment = $2`, tenantID, env); err != nil {
		return err
	}

	now := time.Now().UTC()
	for i := range services {
		svc := services[i]
		if svc.CreatedAt.IsZero() {
			svc.CreatedAt = now
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO services (id, tenant_id, name, protocol, host, port, path, status, kong_id, environment, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			svc.ID, tenantID, svc.Name, svc.Protocol, svc.Host, svc.Port, svc.Path, svc.Status, svc.KongID, env, svc.CreatedAt); err != nil {
			return err
		}
	}
	for i := range routes {
		rt := routes[i]
		if rt.CreatedAt.IsZero() {
			rt.CreatedAt = now
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO routes (id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			rt.ID, tenantID, rt.ServiceID, rt.Name, rt.Paths, rt.Methods, rt.Status, rt.KongID, env, rt.StripPath, rt.CreatedAt); err != nil {
			return err
		}
	}
	for i := range plugins {
		p := plugins[i]
		if p.CreatedAt.IsZero() {
			p.CreatedAt = now
		}
		if p.Config == "" {
			p.Config = "{}"
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO plugins (id, tenant_id, name, plugin_name, service_id, route_id, consumer_id, config, enabled, source, kong_id, environment, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11, $12, $13, $14)`,
			p.ID, tenantID, p.Name, p.PluginName, nullable(p.ServiceID), nullable(p.RouteID), nullable(p.ConsumerID), p.Config, p.Enabled, p.Source, p.KongID, env, p.Status, p.CreatedAt); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}
