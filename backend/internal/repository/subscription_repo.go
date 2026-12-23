package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// SubscriptionRepo persists App-to-API subscription records.
type SubscriptionRepo struct {
	db *DB
}

func NewSubscriptionRepo(db *DB) *SubscriptionRepo {
	return &SubscriptionRepo{db: db}
}

func (r *SubscriptionRepo) Create(ctx context.Context, item *model.APISubscription) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		INSERT INTO api_subscriptions (id, tenant_id, app_id, catalog_id, status, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		item.ID, item.TenantID, item.AppID, item.CatalogID, item.Status, item.CreatedBy, item.CreatedAt, item.UpdatedAt); err != nil {
		return err
	}
	if err := replaceSubscriptionRoutes(ctx, tx, item); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *SubscriptionRepo) Update(ctx context.Context, item *model.APISubscription) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE api_subscriptions SET status=$2 WHERE id=$1`, item.ID, item.Status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := replaceSubscriptionRoutes(ctx, tx, item); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *SubscriptionRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM api_subscriptions WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *SubscriptionRepo) GetByID(ctx context.Context, id string) (*model.APISubscription, error) {
	row := r.db.Pool.QueryRow(ctx, subscriptionSelect+` WHERE s.id = $1`, id)
	item, err := scanSubscription(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := r.loadRoutes(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *SubscriptionRepo) GetByAppCatalog(ctx context.Context, appID, catalogID string) (*model.APISubscription, error) {
	row := r.db.Pool.QueryRow(ctx, subscriptionSelect+` WHERE s.app_id = $1 AND s.catalog_id = $2`, appID, catalogID)
	item, err := scanSubscription(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if err := r.loadRoutes(ctx, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *SubscriptionRepo) List(ctx context.Context, tenantID string) ([]model.APISubscription, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, "", "", false)
}

func (r *SubscriptionRepo) ListAll(ctx context.Context) ([]model.APISubscription, error) {
	return r.list(ctx, "", "", "", true)
}

func (r *SubscriptionRepo) ListByCatalog(ctx context.Context, catalogID string) ([]model.APISubscription, error) {
	return r.list(ctx, "", catalogID, "", true)
}

func (r *SubscriptionRepo) ListByApp(ctx context.Context, appID string) ([]model.APISubscription, error) {
	return r.list(ctx, "", "", appID, true)
}

func (r *SubscriptionRepo) list(ctx context.Context, tenantID, catalogID, appID string, skipTenant bool) ([]model.APISubscription, error) {
	rows, err := r.db.Pool.Query(ctx, subscriptionSelect+`
		WHERE ($4 OR s.tenant_id = $1)
		  AND ($2 = '' OR s.catalog_id = $2)
		  AND ($3 = '' OR s.app_id = $3)
		ORDER BY s.created_at DESC`, tenantID, catalogID, appID, skipTenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.APISubscription, 0)
	for rows.Next() {
		item, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		if err := r.loadRoutes(ctx, &list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (r *SubscriptionRepo) loadRoutes(ctx context.Context, item *model.APISubscription) error {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT route_id FROM api_subscription_routes WHERE subscription_id = $1 ORDER BY route_id`, item.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	item.RouteIDs = ids
	return nil
}

func replaceSubscriptionRoutes(ctx context.Context, tx pgx.Tx, item *model.APISubscription) error {
	if _, err := tx.Exec(ctx, `DELETE FROM api_subscription_routes WHERE subscription_id = $1`, item.ID); err != nil {
		return err
	}
	for _, routeID := range item.RouteIDs {
		if routeID == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO api_subscription_routes (subscription_id, tenant_id, route_id)
			VALUES ($1,$2,$3)`, item.ID, item.TenantID, routeID); err != nil {
			return err
		}
	}
	return nil
}

const subscriptionSelect = `
	SELECT s.id, s.tenant_id, s.app_id, COALESCE(a.name, ''), s.catalog_id, COALESCE(c.name, ''), COALESCE(c.environment, ''),
	       s.status, s.created_by, s.created_at, s.updated_at
	FROM api_subscriptions s
	LEFT JOIN consumer_apps a ON a.id = s.app_id
	LEFT JOIN api_catalog c ON c.id = s.catalog_id`

func scanSubscription(row rowScanner) (*model.APISubscription, error) {
	var item model.APISubscription
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.AppID, &item.AppName, &item.CatalogID, &item.CatalogName, &item.Environment,
		&item.Status, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if item.RouteIDs == nil {
		item.RouteIDs = []string{}
	}
	return &item, nil
}
