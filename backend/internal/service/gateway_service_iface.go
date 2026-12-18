package service

import (
	"context"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type GatewayService struct {
	serviceRepo *repository.ServiceRepo
	routeRepo   *repository.RouteRepo
	kong       *kongClient
}

type kongClient interface {
	CreateService(s interface{ Name, Protocol, Host, Path string; Port int }) (interface{}, error)
	DeleteService(id string) error
	CreateRoute(r interface{ Name, Service string; Paths, Methods []string }) (interface{}, error)
	DeleteRoute(id string) error
}
