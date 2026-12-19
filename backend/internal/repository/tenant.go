package repository

import (
	"errors"
	"strings"
)

// ErrTenantRequired is returned when a tenant-scoped query is called without a tenant.
var ErrTenantRequired = errors.New("tenant_id is required")

func requireTenant(tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return ErrTenantRequired
	}
	return nil
}
