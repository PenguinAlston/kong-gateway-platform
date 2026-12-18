package service

import (
	"context"
	"fmt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type TenantService struct {
	repo    *repository.TenantRepo
	auditor Auditor
}

func NewTenantService(repo *repository.TenantRepo) *TenantService {
	return &TenantService{repo: repo}
}

func (s *TenantService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *TenantService) Create(ctx context.Context, t *model.Tenant) error {
	if err := s.repo.Create(ctx, t); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "tenant.create", "tenant", t.ID, t.ID, nil, t)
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
	prev, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateQuota(ctx, id, routes, qps); err != nil {
		return nil, err
	}
	next, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "tenant.quota", "tenant", id, id, prev, next); err != nil {
		return nil, err
	}
	return next, nil
}
