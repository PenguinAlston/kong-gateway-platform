package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// APICatalogRepo persists API catalog entries, definitions, and gateway mappings.
type APICatalogRepo struct {
	db *DB
}

func NewAPICatalogRepo(db *DB) *APICatalogRepo {
	return &APICatalogRepo{db: db}
}

func (r *APICatalogRepo) CreateCatalog(ctx context.Context, item *model.APICatalog) error {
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
		INSERT INTO api_catalog (id, tenant_id, environment, name, slug, description, status, access_policy, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		item.ID, item.TenantID, item.Environment, item.Name, item.Slug, item.Description, item.Status, item.AccessPolicy, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *APICatalogRepo) UpdateCatalog(ctx context.Context, item *model.APICatalog) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE api_catalog
		SET name = $2, slug = $3, description = $4, status = $5, environment = $6, access_policy = $7
		WHERE id = $1`,
		item.ID, item.Name, item.Slug, item.Description, item.Status, item.Environment, item.AccessPolicy)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APICatalogRepo) DeleteCatalog(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM api_catalog WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APICatalogRepo) GetCatalog(ctx context.Context, id string) (*model.APICatalog, error) {
	row := r.db.Pool.QueryRow(ctx, apiCatalogSelect+` WHERE id = $1`, id)
	item, err := scanAPICatalog(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *APICatalogRepo) ListCatalog(ctx context.Context, tenantID, env string) ([]model.APICatalog, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.listCatalog(ctx, tenantID, env, false)
}

func (r *APICatalogRepo) ListAllCatalog(ctx context.Context, env string) ([]model.APICatalog, error) {
	return r.listCatalog(ctx, "", env, true)
}

func (r *APICatalogRepo) listCatalog(ctx context.Context, tenantID, env string, allTenants bool) ([]model.APICatalog, error) {
	rows, err := r.db.Pool.Query(ctx, apiCatalogSelect+`
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.APICatalog, 0)
	for rows.Next() {
		item, err := scanAPICatalog(rows)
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

func (r *APICatalogRepo) CreateDefinition(ctx context.Context, item *model.APIDefinition) error {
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
		INSERT INTO api_definitions (
			id, tenant_id, catalog_id, version, title, description, status,
			openapi_document, openapi_spec_type, openapi_title, openapi_version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		item.ID, item.TenantID, item.CatalogID, item.Version, item.Title, item.Description, item.Status,
		nullable(item.OpenAPIDocument), item.OpenAPISpecType, item.OpenAPITitle, item.OpenAPIVersion,
		item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *APICatalogRepo) UpdateDefinition(ctx context.Context, item *model.APIDefinition) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE api_definitions
		SET version = $2, title = $3, description = $4, status = $5,
		    openapi_document = $6, openapi_spec_type = $7, openapi_title = $8, openapi_version = $9
		WHERE id = $1`,
		item.ID, item.Version, item.Title, item.Description, item.Status,
		nullable(item.OpenAPIDocument), item.OpenAPISpecType, item.OpenAPITitle, item.OpenAPIVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APICatalogRepo) DeleteDefinition(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM api_definitions WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APICatalogRepo) GetDefinition(ctx context.Context, id string) (*model.APIDefinition, error) {
	row := r.db.Pool.QueryRow(ctx, apiDefinitionSelect+` WHERE id = $1`, id)
	item, err := scanAPIDefinition(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *APICatalogRepo) ListDefinitions(ctx context.Context, catalogID string) ([]model.APIDefinition, error) {
	rows, err := r.db.Pool.Query(ctx, apiDefinitionSelect+` WHERE catalog_id = $1 ORDER BY created_at DESC`, catalogID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.APIDefinition, 0)
	for rows.Next() {
		item, err := scanAPIDefinition(rows)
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

func (r *APICatalogRepo) CreateMapping(ctx context.Context, item *model.APIGatewayMapping) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO api_gateway_mappings (id, tenant_id, catalog_id, definition_id, service_id, route_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		item.ID, item.TenantID, item.CatalogID, nullable(item.DefinitionID), nullable(item.ServiceID), nullable(item.RouteID), item.CreatedAt)
	return err
}

func (r *APICatalogRepo) DeleteMapping(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM api_gateway_mappings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *APICatalogRepo) GetMapping(ctx context.Context, id string) (*model.APIGatewayMapping, error) {
	row := r.db.Pool.QueryRow(ctx, apiMappingSelect+` WHERE id = $1`, id)
	item, err := scanAPIMapping(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *APICatalogRepo) ListMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error) {
	rows, err := r.db.Pool.Query(ctx, apiMappingSelect+` WHERE catalog_id = $1 ORDER BY created_at DESC`, catalogID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.APIGatewayMapping, 0)
	for rows.Next() {
		item, err := scanAPIMapping(rows)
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

const apiCatalogSelect = `
	SELECT id, tenant_id, environment, name, slug, description, status, access_policy, created_at, updated_at
	FROM api_catalog`

const apiDefinitionSelect = `
	SELECT id, tenant_id, catalog_id, version, title, description, status,
	       openapi_document, openapi_spec_type, openapi_title, openapi_version, created_at, updated_at
	FROM api_definitions`

const apiMappingSelect = `
	SELECT id, tenant_id, catalog_id, definition_id, service_id, route_id, created_at
	FROM api_gateway_mappings`

func scanAPICatalog(row rowScanner) (*model.APICatalog, error) {
	var item model.APICatalog
	if err := row.Scan(&item.ID, &item.TenantID, &item.Environment, &item.Name, &item.Slug, &item.Description, &item.Status, &item.AccessPolicy, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return nil, err
	}
	return &item, nil
}

func scanAPIDefinition(row rowScanner) (*model.APIDefinition, error) {
	var item model.APIDefinition
	var document *string
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.CatalogID, &item.Version, &item.Title, &item.Description, &item.Status,
		&document, &item.OpenAPISpecType, &item.OpenAPITitle, &item.OpenAPIVersion, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	item.OpenAPIDocument = deref(document)
	item.HasOpenAPI = item.OpenAPIDocument != ""
	return &item, nil
}

func scanAPIMapping(row rowScanner) (*model.APIGatewayMapping, error) {
	var item model.APIGatewayMapping
	var definitionID, serviceID, routeID *string
	if err := row.Scan(&item.ID, &item.TenantID, &item.CatalogID, &definitionID, &serviceID, &routeID, &item.CreatedAt); err != nil {
		return nil, err
	}
	item.DefinitionID = deref(definitionID)
	item.ServiceID = deref(serviceID)
	item.RouteID = deref(routeID)
	return &item, nil
}
