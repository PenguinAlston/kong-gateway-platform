package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	subscriptionActive  = "active"
	subscriptionRevoked = "revoked"
	enforcementACL      = "kong_acl"
)

// SubscriptionStore persists App-to-API grants.
type SubscriptionStore interface {
	Create(ctx context.Context, item *model.APISubscription) error
	Update(ctx context.Context, item *model.APISubscription) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.APISubscription, error)
	GetByAppCatalog(ctx context.Context, appID, catalogID string) (*model.APISubscription, error)
	List(ctx context.Context, tenantID string) ([]model.APISubscription, error)
	ListAll(ctx context.Context) ([]model.APISubscription, error)
	ListByCatalog(ctx context.Context, catalogID string) ([]model.APISubscription, error)
	ListByApp(ctx context.Context, appID string) ([]model.APISubscription, error)
}

// SubscriptionCatalog reads catalog entries and mappings used to compute route ACL.
type SubscriptionCatalog interface {
	GetCatalog(ctx context.Context, id string) (*model.APICatalog, error)
	ListCatalog(ctx context.Context, tenantID, env string) ([]model.APICatalog, error)
	ListMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error)
}

// SubscriptionACLKong manages Kong OSS consumer ACL groups.
type SubscriptionACLKong interface {
	ListConsumerACLs(ctx context.Context, consumer string) ([]kong.ACLGroup, error)
	CreateConsumerACL(ctx context.Context, consumer, group string) (*kong.ACLGroup, error)
	DeleteConsumerACL(ctx context.Context, consumer, idOrGroup string) error
}

// RouteACLSync writes or removes the system ACL plugin on a route.
type RouteACLSync interface {
	SyncRouteACL(ctx context.Context, tenantID, routeID string, groups []string) error
	ListPlugins(ctx context.Context, tenantID, env string) ([]model.Plugin, error)
}

// SubscriptionService grants Apps access to API route sets and applies Kong OSS ACL.
type SubscriptionService struct {
	store   SubscriptionStore
	apps    AppStore
	appSvc  *AppService
	catalog SubscriptionCatalog
	routes  RouteStore
	aclKong SubscriptionACLKong
	gateway RouteACLSync
	auditor Auditor
}

func NewSubscriptionService(store SubscriptionStore, apps AppStore, appSvc *AppService, catalog SubscriptionCatalog, routes RouteStore, aclKong SubscriptionACLKong, gateway RouteACLSync) *SubscriptionService {
	return &SubscriptionService{store: store, apps: apps, appSvc: appSvc, catalog: catalog, routes: routes, aclKong: aclKong, gateway: gateway}
}

func (s *SubscriptionService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func SubscriptionEnforcementInfo() model.SubscriptionEnforcement {
	return model.SubscriptionEnforcement{
		Mode:        enforcementACL,
		Plugin:      "acl",
		TenantWide:  true,
		ProdPending: true,
		Summary:     "API access follows the catalog access_policy. tenant_open keeps key-auth and jwt tenant-wide even after subscriptions are recorded. subscription_required applies the Kong OSS ACL plugin on mapped routes and allows only subscribed App consumers. deny_all applies ACL with no subscribed groups. Creating a subscription does not change access_policy. Consumer ACL group membership is written immediately. In prod, a route ACL plugin on an undeployed route is stored as desired state and applied on Deploy.",
	}
}

func (s *SubscriptionService) Enforcement() model.SubscriptionEnforcement {
	return SubscriptionEnforcementInfo()
}

func decorateSubscription(item model.APISubscription) model.APISubscription {
	if item.RouteIDs == nil {
		item.RouteIDs = []string{}
	}
	item.Enforcement = enforcementACL
	return item
}

func (s *SubscriptionService) List(ctx context.Context, tenantID string) ([]model.APISubscription, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	list, err := s.store.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return decorateSubscriptions(list), nil
}

func (s *SubscriptionService) ListAll(ctx context.Context) ([]model.APISubscription, error) {
	list, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return decorateSubscriptions(list), nil
}

func (s *SubscriptionService) ListByCatalog(ctx context.Context, catalogID, callerTenant string) ([]model.APISubscription, error) {
	item, err := s.catalog.GetCatalog(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	list, err := s.store.ListByCatalog(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	return decorateSubscriptions(list), nil
}

func (s *SubscriptionService) ListByApp(ctx context.Context, appID, callerTenant string) ([]model.APISubscription, error) {
	app, err := s.apps.GetByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, app.TenantID, callerTenant); err != nil {
		return nil, err
	}
	list, err := s.store.ListByApp(ctx, appID)
	if err != nil {
		return nil, err
	}
	return decorateSubscriptions(list), nil
}

func decorateSubscriptions(list []model.APISubscription) []model.APISubscription {
	out := make([]model.APISubscription, 0, len(list))
	for i := range list {
		out = append(out, decorateSubscription(list[i]))
	}
	return out
}

func (s *SubscriptionService) Get(ctx context.Context, id, callerTenant string) (*model.APISubscription, error) {
	item, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	decorated := decorateSubscription(*item)
	return &decorated, nil
}

func (s *SubscriptionService) Create(ctx context.Context, tenantID, appID, catalogID, createdBy string, routeIDs []string) (*model.APISubscription, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	app, err := s.apps.GetByID(ctx, appID)
	if err != nil {
		return nil, err
	}
	if app.TenantID != tenantID {
		return nil, ErrForbidden
	}
	if app.Status != appStatusActive {
		return nil, fmt.Errorf("%w: app is not active", ErrInvalid)
	}
	catalog, err := s.catalog.GetCatalog(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	if catalog.TenantID != tenantID {
		return nil, ErrForbidden
	}
	normalized, err := s.normalizeRoutes(ctx, catalog, routeIDs)
	if err != nil {
		return nil, err
	}
	if existing, err := s.store.GetByAppCatalog(ctx, app.ID, catalog.ID); err == nil {
		if existing.Status == subscriptionActive {
			return nil, fmt.Errorf("%w: app is already subscribed to this API", ErrConflict)
		}
		existing.Status = subscriptionActive
		existing.RouteIDs = normalized
		if err := s.store.Update(ctx, existing); err != nil {
			return nil, err
		}
		if err := s.applyAppACL(ctx, app); err != nil {
			return nil, err
		}
		if err := s.SyncTenantEnv(ctx, tenantID, catalog.Environment); err != nil {
			return nil, err
		}
		return s.Get(ctx, existing.ID, tenantID)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	item := &model.APISubscription{
		ID:        uuid.NewString(),
		TenantID:  tenantID,
		AppID:     app.ID,
		CatalogID: catalog.ID,
		RouteIDs:  normalized,
		Status:    subscriptionActive,
		CreatedBy: createdBy,
	}
	if err := s.store.Create(ctx, item); err != nil {
		return nil, err
	}
	if err := s.applyAppACL(ctx, app); err != nil {
		_ = s.store.Delete(ctx, item.ID)
		return nil, err
	}
	if err := s.SyncTenantEnv(ctx, tenantID, catalog.Environment); err != nil {
		_ = s.store.Delete(ctx, item.ID)
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "subscription.create", "subscription", item.ID, tenantID, nil, item); err != nil {
		return nil, err
	}
	return s.Get(ctx, item.ID, tenantID)
}

func (s *SubscriptionService) Update(ctx context.Context, id, callerTenant string, routeIDs []string, status string) (*model.APISubscription, error) {
	prev, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return nil, err
	}
	catalog, err := s.catalog.GetCatalog(ctx, prev.CatalogID)
	if err != nil {
		return nil, err
	}
	next := *prev
	if status != "" {
		if status != subscriptionActive && status != subscriptionRevoked {
			return nil, fmt.Errorf("%w: status must be active or revoked", ErrInvalid)
		}
		next.Status = status
	}
	if routeIDs != nil {
		normalized, err := s.normalizeRoutes(ctx, catalog, routeIDs)
		if err != nil {
			return nil, err
		}
		next.RouteIDs = normalized
	}
	if err := s.store.Update(ctx, &next); err != nil {
		return nil, err
	}
	app, err := s.apps.GetByID(ctx, next.AppID)
	if err != nil {
		return nil, err
	}
	if next.Status == subscriptionActive {
		if err := s.applyAppACL(ctx, app); err != nil {
			return nil, err
		}
	} else if err := s.releaseAppACL(ctx, app); err != nil {
		return nil, err
	}
	if err := s.SyncTenantEnv(ctx, next.TenantID, catalog.Environment); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "subscription.update", "subscription", next.ID, next.TenantID, prev, next); err != nil {
		return nil, err
	}
	return s.Get(ctx, next.ID, callerTenant)
}

func (s *SubscriptionService) Delete(ctx context.Context, id, callerTenant string) error {
	prev, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	catalog, err := s.catalog.GetCatalog(ctx, prev.CatalogID)
	if err != nil {
		return err
	}
	if err := s.store.Delete(ctx, prev.ID); err != nil {
		return err
	}
	app, err := s.apps.GetByID(ctx, prev.AppID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if app != nil {
		if err := s.releaseAppACL(ctx, app); err != nil {
			return err
		}
	}
	if err := s.SyncTenantEnv(ctx, prev.TenantID, catalog.Environment); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "subscription.delete", "subscription", prev.ID, prev.TenantID, prev, nil)
}

func (s *SubscriptionService) SyncCatalog(ctx context.Context, catalogID, tenantID string) error {
	item, err := s.catalog.GetCatalog(ctx, catalogID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}
	if tenantID != "" && item.TenantID != tenantID {
		return ErrForbidden
	}
	return s.SyncTenantEnv(ctx, item.TenantID, item.Environment)
}

func (s *SubscriptionService) SyncTenantEnv(ctx context.Context, tenantID, env string) error {
	if s.gateway == nil {
		return nil
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return err
	}
	catalogs, err := s.catalog.ListCatalog(ctx, tenantID, env)
	if err != nil {
		return err
	}
	routeGroups := map[string]map[string]bool{}
	for i := range catalogs {
		policy := strings.TrimSpace(catalogs[i].AccessPolicy)
		if policy == "" {
			policy = apiAccessTenantOpen
		}
		mapped, err := s.mappedRoutes(ctx, &catalogs[i])
		if err != nil {
			return err
		}
		if policy == apiAccessTenantOpen {
			continue
		}
		if policy == apiAccessDenyAll {
			for routeID := range mapped {
				if routeGroups[routeID] == nil {
					routeGroups[routeID] = map[string]bool{}
				}
				routeGroups[routeID][apiDenyAllACLGroup] = true
			}
			continue
		}
		subs, err := s.store.ListByCatalog(ctx, catalogs[i].ID)
		if err != nil {
			return err
		}
		for _, sub := range subs {
			if sub.Status != subscriptionActive {
				continue
			}
			app, err := s.apps.GetByID(ctx, sub.AppID)
			if err != nil {
				return err
			}
			group := AppACLGroup(app.TenantID, app.Slug)
			allowed := mapped
			if len(sub.RouteIDs) > 0 {
				allowed = map[string]bool{}
				for _, routeID := range sub.RouteIDs {
					if mapped[routeID] {
						allowed[routeID] = true
					}
				}
			}
			for routeID := range allowed {
				if routeGroups[routeID] == nil {
					routeGroups[routeID] = map[string]bool{}
				}
				routeGroups[routeID][group] = true
			}
		}
		if policy == apiAccessSubscription {
			for routeID := range mapped {
				if routeGroups[routeID] == nil {
					routeGroups[routeID] = map[string]bool{apiDenyAllACLGroup: true}
				}
			}
		}
	}
	seen := map[string]bool{}
	for routeID, groups := range routeGroups {
		seen[routeID] = true
		if err := s.gateway.SyncRouteACL(ctx, tenantID, routeID, sortedKeys(groups)); err != nil {
			return err
		}
	}
	plugins, err := s.gateway.ListPlugins(ctx, tenantID, env)
	if err != nil {
		return err
	}
	for _, plugin := range plugins {
		if plugin.PluginName != systemACLPluginName || plugin.Source != "system" || plugin.RouteID == "" {
			continue
		}
		if seen[plugin.RouteID] {
			continue
		}
		if err := s.gateway.SyncRouteACL(ctx, tenantID, plugin.RouteID, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *SubscriptionService) mappedRoutes(ctx context.Context, catalog *model.APICatalog) (map[string]bool, error) {
	mappings, err := s.catalog.ListMappings(ctx, catalog.ID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, mapping := range mappings {
		if mapping.RouteID != "" {
			out[mapping.RouteID] = true
			continue
		}
		if mapping.ServiceID == "" {
			continue
		}
		routes, err := s.routes.ListByService(ctx, mapping.ServiceID)
		if err != nil {
			return nil, err
		}
		for _, rt := range routes {
			if rt.TenantID == catalog.TenantID && rt.Environment == catalog.Environment {
				out[rt.ID] = true
			}
		}
	}
	return out, nil
}

func (s *SubscriptionService) normalizeRoutes(ctx context.Context, catalog *model.APICatalog, routeIDs []string) ([]string, error) {
	if len(routeIDs) == 0 {
		return []string{}, nil
	}
	mapped, err := s.mappedRoutes(ctx, catalog)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(routeIDs))
	seen := map[string]bool{}
	for _, routeID := range routeIDs {
		routeID = strings.TrimSpace(routeID)
		if routeID == "" || seen[routeID] {
			continue
		}
		if !mapped[routeID] {
			return nil, fmt.Errorf("%w: route %s is not mapped to this API", ErrInvalid, routeID)
		}
		seen[routeID] = true
		out = append(out, routeID)
	}
	return out, nil
}

func (s *SubscriptionService) applyAppACL(ctx context.Context, app *model.ConsumerApp) error {
	if s.appSvc == nil || s.aclKong == nil {
		return nil
	}
	consumer, _, err := s.appSvc.EnsureKongConsumer(ctx, app)
	if err != nil {
		return err
	}
	group := AppACLGroup(app.TenantID, app.Slug)
	existing, err := s.aclKong.ListConsumerACLs(ctx, consumer.ID)
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.Group == group {
			return nil
		}
	}
	_, err = s.aclKong.CreateConsumerACL(ctx, consumer.ID, group)
	return err
}

func (s *SubscriptionService) releaseAppACL(ctx context.Context, app *model.ConsumerApp) error {
	if s.aclKong == nil {
		return nil
	}
	subs, err := s.store.ListByApp(ctx, app.ID)
	if err != nil {
		return err
	}
	for _, sub := range subs {
		if sub.Status == subscriptionActive {
			return nil
		}
	}
	consumerID := app.KongConsumerID
	if consumerID == "" {
		consumerID = app.KongUsername
	}
	if consumerID == "" {
		return nil
	}
	group := AppACLGroup(app.TenantID, app.Slug)
	if err := s.aclKong.DeleteConsumerACL(ctx, consumerID, group); err != nil && !kong.NotFound(err) {
		return err
	}
	return nil
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
