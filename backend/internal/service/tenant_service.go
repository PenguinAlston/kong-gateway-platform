package service

import (
	"context"
	"fmt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type TenantService struct {
	repo *repository.TenantRepo
}

func NewTenantService(repo *repository.TenantRepo) *TenantService {
	return &TenantService{repo: repo}
}

func (s *TenantService) Create(ctx context.Context, t *model.Tenant) error {
	return s.repo.Create(ctx, t)
}

func (s *TenantService) List(ctx context.Context) ([]model.Tenant, error) {
	return s.repo.List(ctx)
}

func (s *TenantService) Get(ctx context.Context, id string) (*model.Tenant, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *TenantService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

func (s *TenantService) UpdateQuota(ctx context.Context, id string, routes, qps int) (*model.Tenant, error) {
	if routes < 0 || qps < 0 {
		return nil, fmt.Errorf("%w: quotas must be zero or positive", ErrInvalid)
	}
	if err := s.repo.UpdateQuota(ctx, id, routes, qps); err != nil {
		return nil, err
	}
	return s.repo.GetByID(ctx, id)
}
