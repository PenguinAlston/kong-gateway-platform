package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// AppRepo persists consumer application identities.
type AppRepo struct {
	db *DB
}

func NewAppRepo(db *DB) *AppRepo {
	return &AppRepo{db: db}
}

func (r *AppRepo) Create(ctx context.Context, item *model.ConsumerApp) error {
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
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO consumer_apps (
			id, tenant_id, name, slug, description, status, is_default, kong_consumer_id, kong_username, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		item.ID, item.TenantID, item.Name, item.Slug, item.Description, item.Status, item.IsDefault,
		item.KongConsumerID, item.KongUsername, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *AppRepo) Update(ctx context.Context, item *model.ConsumerApp) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE consumer_apps
		SET name=$2, slug=$3, description=$4, status=$5, kong_consumer_id=$6, kong_username=$7
		WHERE id=$1`,
		item.ID, item.Name, item.Slug, item.Description, item.Status, item.KongConsumerID, item.KongUsername)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AppRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM consumer_apps WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AppRepo) GetByID(ctx context.Context, id string) (*model.ConsumerApp, error) {
	row := r.db.Pool.QueryRow(ctx, appSelect+` WHERE id = $1`, id)
	item, err := scanApp(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *AppRepo) GetByKongUsername(ctx context.Context, username string) (*model.ConsumerApp, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, ErrNotFound
	}
	row := r.db.Pool.QueryRow(ctx, appSelect+` WHERE kong_username = $1`, username)
	item, err := scanApp(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *AppRepo) GetByKongConsumerID(ctx context.Context, consumerID string) (*model.ConsumerApp, error) {
	consumerID = strings.TrimSpace(consumerID)
	if consumerID == "" {
		return nil, ErrNotFound
	}
	row := r.db.Pool.QueryRow(ctx, appSelect+` WHERE kong_consumer_id = $1`, consumerID)
	item, err := scanApp(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *AppRepo) GetDefault(ctx context.Context, tenantID string) (*model.ConsumerApp, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	row := r.db.Pool.QueryRow(ctx, appSelect+` WHERE tenant_id = $1 AND is_default`, tenantID)
	item, err := scanApp(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *AppRepo) List(ctx context.Context, tenantID string) ([]model.ConsumerApp, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, false)
}

func (r *AppRepo) ListAll(ctx context.Context) ([]model.ConsumerApp, error) {
	return r.list(ctx, "", true)
}

func (r *AppRepo) list(ctx context.Context, tenantID string, allTenants bool) ([]model.ConsumerApp, error) {
	rows, err := r.db.Pool.Query(ctx, appSelect+`
		WHERE ($2 OR tenant_id = $1)
		ORDER BY is_default DESC, created_at DESC`, tenantID, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.ConsumerApp, 0)
	for rows.Next() {
		item, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

const appSelect = `
	SELECT id, tenant_id, name, slug, description, status, is_default, kong_consumer_id, kong_username, created_at, updated_at
	FROM consumer_apps`

func scanApp(row rowScanner) (*model.ConsumerApp, error) {
	var item model.ConsumerApp
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.Name, &item.Slug, &item.Description, &item.Status, &item.IsDefault,
		&item.KongConsumerID, &item.KongUsername, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &item, nil
}
