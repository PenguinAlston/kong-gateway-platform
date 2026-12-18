package service

import (
	"context"
	"fmt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type GatewayService struct {
	serviceRepo *repository.ServiceRepo
	routeRepo   *repository.RouteRepo
	kong       *kong.Client
}

func NewGatewayService(sr *repository.ServiceRepo, rr *repository.RouteRepo, k *kong.Client) *GatewayService {
	return &GatewayService{serviceRepo: sr, routeRepo: rr, kong: k}
}

func (s *GatewayService) CreateService(ctx context.Context, svc *model.Service) error {
	if err := s.serviceRepo.Create(ctx, svc); err != nil {
		return err
	}
	_, err := s.kong.CreateService(kong.KongService{
		Name: fmt.Sprint(svc.TenantID, "-", svc.Name), Protocol: svc.Protocol, Host: svc.Host, Port: svc.Port, Path: svc.Path,
	})
	return err
}

func (s *GatewayService) ListServices(ctx context.Context, tenantID string) ([]model.Service, error) {
	return s.serviceRepo.ListByTenant(ctx, tenantID)
}

func (s *GatewayService) UpdateService(ctx context.Context, svc *model.Service) error {
	return s.serviceRepo.Update(ctx, svc)
}

func (s *GatewayService) DeleteService(ctx context.Context, id string) error {
	svc, err := s.serviceRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.serviceRepo.Delete(ctx, id); err != nil {
		return err
	}
	return s.kong.DeleteService(fmt.Sprint(svc.TenantID, "-", svc.Name))
}

func (s *GatewayService) CreateRoute(ctx context.Context, rt *model.Route, paths, methods []string) error {
	if err := s.routeRepo.Create(ctx, rt); err != nil {
		return err
	}
	svc, err := s.serviceRepo.GetByID(ctx, rt.ServiceID)
	if err != nil {
		return err
	}
	_, err = s.kong.CreateRoute(kong.KongRoute{
		Name: fmt.Sprint(rt.TenantID, "-", rt.Name), Service: fmt.Sprint(rt.TenantID, "-", svc.Name), Paths: paths, Methods: methods,
	})
	return err
}

func (s *GatewayService) ListRoutes(ctx context.Context, tenantID string) ([]model.Route, error) {
	return s.routeRepo.ListByTenant(ctx, tenantID)
}

func (s *GatewayService) UpdateRoute(ctx context.Context, rt *model.Route) error {
	return s.routeRepo.Update(ctx, rt)
}

func (s *GatewayService) DeleteRoute(ctx context.Context, id string) error {
	rt, err := s.routeRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.routeRepo.Delete(ctx, id); err != nil {
		return err
	}
	return s.kong.DeleteRoute(fmt.Sprint(rt.TenantID, "-", rt.Name))
}
