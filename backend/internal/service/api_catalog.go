package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	apiCatalogStatusActive   = "active"
	apiCatalogStatusDisabled = "disabled"
	apiAccessTenantOpen      = "tenant_open"
	apiAccessSubscription    = "subscription_required"
	apiAccessDenyAll         = "deny_all"
	apiDenyAllACLGroup       = "platform-deny-all"
	apiDefinitionDraft       = "draft"
	apiDefinitionPublished   = "published"
	apiDefinitionDeprecated  = "deprecated"
	defaultAPIVersion        = "v1"
	maxOpenAPIDocumentBytes  = 1 << 20
)

var (
	apiSlugPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	apiVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// APICatalogStore persists catalog entries, definitions, and mappings.
type APICatalogStore interface {
	CreateCatalog(ctx context.Context, item *model.APICatalog) error
	UpdateCatalog(ctx context.Context, item *model.APICatalog) error
	DeleteCatalog(ctx context.Context, id string) error
	GetCatalog(ctx context.Context, id string) (*model.APICatalog, error)
	ListCatalog(ctx context.Context, tenantID, env string) ([]model.APICatalog, error)
	ListAllCatalog(ctx context.Context, env string) ([]model.APICatalog, error)
	CreateDefinition(ctx context.Context, item *model.APIDefinition) error
	UpdateDefinition(ctx context.Context, item *model.APIDefinition) error
	DeleteDefinition(ctx context.Context, id string) error
	GetDefinition(ctx context.Context, id string) (*model.APIDefinition, error)
	ListDefinitions(ctx context.Context, catalogID string) ([]model.APIDefinition, error)
	CreateMapping(ctx context.Context, item *model.APIGatewayMapping) error
	DeleteMapping(ctx context.Context, id string) error
	GetMapping(ctx context.Context, id string) (*model.APIGatewayMapping, error)
	ListMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error)
}

// UsageBreakdownReader reads the same dashboard usage breakdown the console already uses.
type UsageBreakdownReader interface {
	Breakdown(ctx context.Context, tenantID string, days int) (routes []model.UsageBreakdown, services []model.UsageBreakdown, err error)
	BreakdownAll(ctx context.Context, days int) ([]model.UsageBreakdown, []model.UsageBreakdown, error)
}

// APICatalogService manages business API catalog entries mapped onto services and routes.
type APICatalogService struct {
	store       APICatalogStore
	services    ServiceStore
	routes      RouteStore
	configs     ConfigStore
	deployments DeploymentStore
	usage       UsageBreakdownReader
	plugins     PluginStore
	auditor     Auditor
	syncer      CatalogACLSync
	proxyURL    string
}

// CatalogACLSync reapplies subscription ACL after API mappings change.
type CatalogACLSync interface {
	SyncCatalog(ctx context.Context, catalogID, tenantID string) error
	SyncTenantEnv(ctx context.Context, tenantID, env string) error
}

func NewAPICatalogService(store APICatalogStore, services ServiceStore, routes RouteStore) *APICatalogService {
	return &APICatalogService{store: store, services: services, routes: routes}
}

func (s *APICatalogService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *APICatalogService) SetRelease(configs ConfigStore, deployments DeploymentStore) {
	s.configs = configs
	s.deployments = deployments
}

func (s *APICatalogService) SetUsage(usage UsageBreakdownReader) {
	s.usage = usage
}

func (s *APICatalogService) SetACLSync(syncer CatalogACLSync) {
	s.syncer = syncer
}

func (s *APICatalogService) SetProxyURL(proxyURL string) {
	s.proxyURL = strings.TrimRight(strings.TrimSpace(proxyURL), "/")
}

func (s *APICatalogService) syncACL(ctx context.Context, catalogID, tenantID string) error {
	if s.syncer == nil {
		return nil
	}
	return s.syncer.SyncCatalog(ctx, catalogID, tenantID)
}

func (s *APICatalogService) List(ctx context.Context, tenantID, env string) ([]model.APICatalog, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListCatalog(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	return s.decorateCatalogs(ctx, list)
}

func (s *APICatalogService) ListAll(ctx context.Context, env string) ([]model.APICatalog, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListAllCatalog(ctx, env)
	if err != nil {
		return nil, err
	}
	return s.decorateCatalogs(ctx, list)
}

func (s *APICatalogService) Get(ctx context.Context, id, callerTenant string) (*model.APICatalogDetail, error) {
	item, err := s.store.GetCatalog(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	decorated, err := s.decorateCatalogs(ctx, []model.APICatalog{*item})
	if err != nil {
		return nil, err
	}
	definitions, err := s.store.ListDefinitions(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	if definitions == nil {
		definitions = []model.APIDefinition{}
	}
	for i := range definitions {
		definitions[i] = publicDefinition(definitions[i])
	}
	mappings, err := s.decorateMappings(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	return &model.APICatalogDetail{
		APICatalog:  decorated[0],
		Definitions: definitions,
		Mappings:    mappings,
	}, nil
}

func (s *APICatalogService) Create(ctx context.Context, item *model.APICatalog, definition *model.APIDefinition) (*model.APICatalogDetail, error) {
	if err := s.prepareCatalog(item, true); err != nil {
		return nil, err
	}
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if err := s.store.CreateCatalog(ctx, item); err != nil {
		return nil, err
	}
	def := model.APIDefinition{
		TenantID:    item.TenantID,
		CatalogID:   item.ID,
		Version:     defaultAPIVersion,
		Title:       item.Name,
		Description: item.Description,
		Status:      apiDefinitionDraft,
	}
	if definition != nil {
		if strings.TrimSpace(definition.Version) != "" {
			def.Version = definition.Version
		}
		if strings.TrimSpace(definition.Title) != "" {
			def.Title = definition.Title
		}
		if definition.Description != "" {
			def.Description = definition.Description
		}
		if definition.Status != "" {
			def.Status = definition.Status
		}
		if definition.OpenAPIDocument != "" {
			def.OpenAPIDocument = definition.OpenAPIDocument
		}
	}
	if err := s.prepareDefinition(&def, true); err != nil {
		_ = s.store.DeleteCatalog(ctx, item.ID)
		return nil, err
	}
	if def.OpenAPIDocument != "" {
		if err := applyOpenAPI(&def, def.OpenAPIDocument); err != nil {
			_ = s.store.DeleteCatalog(ctx, item.ID)
			return nil, err
		}
	}
	if err := s.store.CreateDefinition(ctx, &def); err != nil {
		_ = s.store.DeleteCatalog(ctx, item.ID)
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "api_catalog.create", "api_catalog", item.ID, item.TenantID, nil, item); err != nil {
		return nil, err
	}
	return s.Get(ctx, item.ID, item.TenantID)
}

func (s *APICatalogService) Update(ctx context.Context, incoming *model.APICatalog, callerTenant string) (*model.APICatalog, error) {
	prev, err := s.store.GetCatalog(ctx, incoming.ID)
	if err != nil {
		return nil, err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return nil, err
	}
	next := *prev
	if strings.TrimSpace(incoming.Name) != "" {
		next.Name = incoming.Name
	}
	if incoming.Slug != "" {
		next.Slug = incoming.Slug
	}
	next.Description = incoming.Description
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Environment != "" {
		next.Environment = incoming.Environment
	}
	if strings.TrimSpace(incoming.AccessPolicy) != "" {
		next.AccessPolicy = incoming.AccessPolicy
	}
	if err := s.prepareCatalog(&next, false); err != nil {
		return nil, err
	}
	if err := s.store.UpdateCatalog(ctx, &next); err != nil {
		return nil, err
	}
	if prev.AccessPolicy != next.AccessPolicy {
		if err := s.syncACL(ctx, next.ID, next.TenantID); err != nil {
			return nil, err
		}
	}
	if err := recordChange(ctx, s.auditor, "api_catalog.update", "api_catalog", next.ID, next.TenantID, prev, next); err != nil {
		return nil, err
	}
	decorated, err := s.decorateCatalogs(ctx, []model.APICatalog{next})
	if err != nil {
		return nil, err
	}
	return &decorated[0], nil
}

func (s *APICatalogService) Delete(ctx context.Context, id, callerTenant string) error {
	prev, err := s.store.GetCatalog(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.store.DeleteCatalog(ctx, id); err != nil {
		return err
	}
	if s.syncer != nil {
		if err := s.syncer.SyncTenantEnv(ctx, prev.TenantID, prev.Environment); err != nil {
			return err
		}
	}
	return recordChange(ctx, s.auditor, "api_catalog.delete", "api_catalog", prev.ID, prev.TenantID, prev, nil)
}

func (s *APICatalogService) ListDefinitions(ctx context.Context, catalogID, callerTenant string) ([]model.APIDefinition, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListDefinitions(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	out := make([]model.APIDefinition, 0, len(list))
	for i := range list {
		out = append(out, publicDefinition(list[i]))
	}
	return out, nil
}

func (s *APICatalogService) GetDefinition(ctx context.Context, catalogID, definitionID, callerTenant string) (*model.APIDefinition, error) {
	def, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	pub := publicDefinition(*def)
	return &pub, nil
}

func (s *APICatalogService) CreateDefinition(ctx context.Context, catalogID, callerTenant string, incoming *model.APIDefinition) (*model.APIDefinition, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, true)
	if err != nil {
		return nil, err
	}
	def := model.APIDefinition{
		TenantID:    item.TenantID,
		CatalogID:   item.ID,
		Version:     incoming.Version,
		Title:       incoming.Title,
		Description: incoming.Description,
		Status:      incoming.Status,
	}
	if def.Title == "" {
		def.Title = item.Name
	}
	if err := s.prepareDefinition(&def, true); err != nil {
		return nil, err
	}
	if incoming.OpenAPIDocument != "" {
		if err := applyOpenAPI(&def, incoming.OpenAPIDocument); err != nil {
			return nil, err
		}
	}
	if err := s.store.CreateDefinition(ctx, &def); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "api_definition.create", "api_definition", def.ID, def.TenantID, nil, publicDefinition(def)); err != nil {
		return nil, err
	}
	pub := publicDefinition(def)
	return &pub, nil
}

func (s *APICatalogService) UpdateDefinition(ctx context.Context, catalogID, definitionID, callerTenant string, incoming *model.APIDefinition) (*model.APIDefinition, error) {
	prev, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, true)
	if err != nil {
		return nil, err
	}
	next := *prev
	if strings.TrimSpace(incoming.Version) != "" {
		next.Version = incoming.Version
	}
	if incoming.Title != "" {
		next.Title = incoming.Title
	}
	next.Description = incoming.Description
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if err := s.prepareDefinition(&next, false); err != nil {
		return nil, err
	}
	if err := s.store.UpdateDefinition(ctx, &next); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "api_definition.update", "api_definition", next.ID, next.TenantID, publicDefinition(*prev), publicDefinition(next)); err != nil {
		return nil, err
	}
	pub := publicDefinition(next)
	return &pub, nil
}

func (s *APICatalogService) DeleteDefinition(ctx context.Context, catalogID, definitionID, callerTenant string) error {
	prev, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, true)
	if err != nil {
		return err
	}
	list, err := s.store.ListDefinitions(ctx, catalogID)
	if err != nil {
		return err
	}
	if len(list) <= 1 {
		return fmt.Errorf("%w: catalog must keep at least one definition", ErrInvalid)
	}
	if err := s.store.DeleteDefinition(ctx, prev.ID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "api_definition.delete", "api_definition", prev.ID, prev.TenantID, publicDefinition(*prev), nil)
}

func (s *APICatalogService) PutOpenAPI(ctx context.Context, catalogID, definitionID, callerTenant, document string) (*model.APIOpenAPIDocument, error) {
	def, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, true)
	if err != nil {
		return nil, err
	}
	if err := applyOpenAPI(def, document); err != nil {
		return nil, err
	}
	if err := s.store.UpdateDefinition(ctx, def); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "api_definition.openapi", "api_definition", def.ID, def.TenantID, nil, map[string]any{
		"spec_type": def.OpenAPISpecType, "title": def.OpenAPITitle, "version": def.OpenAPIVersion,
	}); err != nil {
		return nil, err
	}
	return openAPIPayload(def), nil
}

func (s *APICatalogService) GetOpenAPI(ctx context.Context, catalogID, definitionID, callerTenant string) (*model.APIOpenAPIDocument, error) {
	def, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	if def.OpenAPIDocument == "" {
		return nil, repository.ErrNotFound
	}
	return openAPIPayload(def), nil
}

func (s *APICatalogService) DeleteOpenAPI(ctx context.Context, catalogID, definitionID, callerTenant string) error {
	def, err := s.requireDefinition(ctx, catalogID, definitionID, callerTenant, true)
	if err != nil {
		return err
	}
	def.OpenAPIDocument = ""
	def.OpenAPISpecType = ""
	def.OpenAPITitle = ""
	def.OpenAPIVersion = ""
	def.HasOpenAPI = false
	if err := s.store.UpdateDefinition(ctx, def); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "api_definition.openapi_delete", "api_definition", def.ID, def.TenantID, nil, publicDefinition(*def))
}

func (s *APICatalogService) ListMappings(ctx context.Context, catalogID, callerTenant string) ([]model.APIGatewayMapping, error) {
	if _, err := s.requireCatalog(ctx, catalogID, callerTenant, false); err != nil {
		return nil, err
	}
	return s.decorateMappings(ctx, catalogID)
}

func (s *APICatalogService) CreateMapping(ctx context.Context, catalogID, callerTenant string, incoming *model.APIGatewayMapping) (*model.APIGatewayMapping, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, true)
	if err != nil {
		return nil, err
	}
	mapping := model.APIGatewayMapping{
		TenantID:     item.TenantID,
		CatalogID:    item.ID,
		DefinitionID: strings.TrimSpace(incoming.DefinitionID),
		ServiceID:    strings.TrimSpace(incoming.ServiceID),
		RouteID:      strings.TrimSpace(incoming.RouteID),
	}
	if err := s.prepareMapping(ctx, item, &mapping); err != nil {
		return nil, err
	}
	if err := s.store.CreateMapping(ctx, &mapping); err != nil {
		return nil, err
	}
	if err := s.syncACL(ctx, catalogID, item.TenantID); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "api_mapping.create", "api_mapping", mapping.ID, mapping.TenantID, nil, mapping); err != nil {
		return nil, err
	}
	decorated, err := s.decorateMappings(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	for i := range decorated {
		if decorated[i].ID == mapping.ID {
			return &decorated[i], nil
		}
	}
	return &mapping, nil
}

func (s *APICatalogService) DeleteMapping(ctx context.Context, catalogID, mappingID, callerTenant string) error {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, true)
	if err != nil {
		return err
	}
	prev, err := s.store.GetMapping(ctx, mappingID)
	if err != nil {
		return err
	}
	if prev.CatalogID != item.ID || prev.TenantID != item.TenantID {
		return repository.ErrNotFound
	}
	if err := s.store.DeleteMapping(ctx, mappingID); err != nil {
		return err
	}
	if err := s.syncACL(ctx, catalogID, item.TenantID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "api_mapping.delete", "api_mapping", prev.ID, prev.TenantID, prev, nil)
}

// AttachImport stores the imported document on a definition and maps the service and named routes.
func (s *APICatalogService) AttachImport(ctx context.Context, tenantID, definitionID, serviceID, document string, routeNames []string) error {
	if err := requireTenantID(tenantID); err != nil {
		return err
	}
	def, err := s.store.GetDefinition(ctx, definitionID)
	if err != nil {
		return err
	}
	if err := authorize(def.TenantID, tenantID); err != nil {
		return err
	}
	item, err := s.store.GetCatalog(ctx, def.CatalogID)
	if err != nil {
		return err
	}
	if document != "" {
		if err := applyOpenAPI(def, document); err != nil {
			return err
		}
		if err := s.store.UpdateDefinition(ctx, def); err != nil {
			return err
		}
	}
	if serviceID != "" {
		if err := s.ensureMapping(ctx, item, def.ID, serviceID, ""); err != nil {
			return err
		}
	}
	if serviceID == "" || len(routeNames) == 0 {
		return recordChange(ctx, s.auditor, "api_definition.attach_import", "api_definition", def.ID, def.TenantID, nil, map[string]any{
			"service_id": serviceID, "routes": routeNames,
		})
	}
	routes, err := s.routes.ListByService(ctx, serviceID)
	if err != nil {
		return err
	}
	wanted := make(map[string]bool, len(routeNames))
	for _, name := range routeNames {
		wanted[name] = true
	}
	for i := range routes {
		if !wanted[routes[i].Name] {
			continue
		}
		if err := s.ensureMapping(ctx, item, def.ID, routes[i].ServiceID, routes[i].ID); err != nil {
			return err
		}
	}
	return recordChange(ctx, s.auditor, "api_definition.attach_import", "api_definition", def.ID, def.TenantID, nil, map[string]any{
		"service_id": serviceID, "routes": routeNames,
	})
}

func (s *APICatalogService) PublishHistory(ctx context.Context, catalogID, callerTenant string) (*model.APIPublishHistory, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	mappings, err := s.store.ListMappings(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	history := &model.APIPublishHistory{
		Mapped:      len(mappings) > 0,
		Environment: item.Environment,
		Revisions:   []model.ConfigVersion{},
		Deployments: []model.Deployment{},
	}
	if !history.Mapped {
		return history, nil
	}
	if s.configs != nil {
		list, err := s.configs.List(ctx, item.TenantID, item.Environment)
		if err != nil {
			return nil, err
		}
		if list != nil {
			history.Revisions = list
		}
	}
	if s.deployments != nil {
		list, err := s.deployments.List(ctx, item.TenantID, item.Environment)
		if err != nil {
			return nil, err
		}
		if list != nil {
			history.Deployments = list
		}
	}
	return history, nil
}

func (s *APICatalogService) Traffic(ctx context.Context, catalogID, callerTenant string) (*model.APITraffic, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	mappings, err := s.store.ListMappings(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	traffic := &model.APITraffic{
		Mapped:       len(mappings) > 0,
		RouteUsage:   []model.UsageBreakdown{},
		ServiceUsage: []model.UsageBreakdown{},
	}
	if !traffic.Mapped {
		return traffic, nil
	}
	if s.usage == nil {
		return traffic, nil
	}
	routeUsage, serviceUsage, err := s.usage.Breakdown(ctx, item.TenantID, 7)
	if err != nil {
		return nil, err
	}
	routeIDs, serviceIDs := mappedIDs(mappings)
	for i := range routeUsage {
		if routeIDs[routeUsage[i].RouteID] {
			traffic.RouteUsage = append(traffic.RouteUsage, routeUsage[i])
			traffic.RequestCount += routeUsage[i].RequestCount
			traffic.ErrorCount += routeUsage[i].ErrorCount
		}
	}
	for i := range serviceUsage {
		if serviceIDs[serviceUsage[i].ServiceID] {
			traffic.ServiceUsage = append(traffic.ServiceUsage, serviceUsage[i])
		}
	}
	return traffic, nil
}

func (s *APICatalogService) requireCatalog(ctx context.Context, id, callerTenant string, write bool) (*model.APICatalog, error) {
	item, err := s.store.GetCatalog(ctx, id)
	if err != nil {
		return nil, err
	}
	if write {
		if err := authorize(item.TenantID, callerTenant); err != nil {
			return nil, err
		}
		return item, nil
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *APICatalogService) requireDefinition(ctx context.Context, catalogID, definitionID, callerTenant string, write bool) (*model.APIDefinition, error) {
	if _, err := s.requireCatalog(ctx, catalogID, callerTenant, write); err != nil {
		return nil, err
	}
	def, err := s.store.GetDefinition(ctx, definitionID)
	if err != nil {
		return nil, err
	}
	if def.CatalogID != catalogID {
		return nil, repository.ErrNotFound
	}
	return def, nil
}

func (s *APICatalogService) prepareCatalog(item *model.APICatalog, creating bool) error {
	if err := requireTenantID(item.TenantID); err != nil {
		return err
	}
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if len(item.Name) > 128 {
		return fmt.Errorf("%w: name is too long", ErrInvalid)
	}
	env, err := NormalizeEnv(item.Environment)
	if err != nil {
		return err
	}
	item.Environment = env
	item.Slug = strings.TrimSpace(strings.ToLower(item.Slug))
	if item.Slug == "" {
		item.Slug = slugFromName(item.Name)
	}
	if !apiSlugPattern.MatchString(item.Slug) {
		return fmt.Errorf("%w: slug must be lowercase letters, digits, or hyphens", ErrInvalid)
	}
	item.Description = strings.TrimSpace(item.Description)
	if len(item.Description) > 512 {
		return fmt.Errorf("%w: description is too long", ErrInvalid)
	}
	if item.Status == "" {
		item.Status = apiCatalogStatusActive
	}
	if item.Status != apiCatalogStatusActive && item.Status != apiCatalogStatusDisabled {
		return fmt.Errorf("%w: status must be active or disabled", ErrInvalid)
	}
	item.AccessPolicy = strings.TrimSpace(item.AccessPolicy)
	if item.AccessPolicy == "" {
		item.AccessPolicy = apiAccessTenantOpen
	}
	if item.AccessPolicy != apiAccessTenantOpen && item.AccessPolicy != apiAccessSubscription && item.AccessPolicy != apiAccessDenyAll {
		return fmt.Errorf("%w: access_policy must be tenant_open, subscription_required, or deny_all", ErrInvalid)
	}
	_ = creating
	return nil
}

func (s *APICatalogService) prepareDefinition(item *model.APIDefinition, creating bool) error {
	item.Version = strings.TrimSpace(item.Version)
	if item.Version == "" {
		if creating {
			item.Version = defaultAPIVersion
		} else {
			return fmt.Errorf("%w: version is required", ErrInvalid)
		}
	}
	if !apiVersionPattern.MatchString(item.Version) {
		return fmt.Errorf("%w: version must start with a letter or digit", ErrInvalid)
	}
	item.Title = strings.TrimSpace(item.Title)
	if len(item.Title) > 128 {
		return fmt.Errorf("%w: title is too long", ErrInvalid)
	}
	item.Description = strings.TrimSpace(item.Description)
	if len(item.Description) > 1024 {
		return fmt.Errorf("%w: description is too long", ErrInvalid)
	}
	if item.Status == "" {
		item.Status = apiDefinitionDraft
	}
	switch item.Status {
	case apiDefinitionDraft, apiDefinitionPublished, apiDefinitionDeprecated:
	default:
		return fmt.Errorf("%w: status must be draft, published, or deprecated", ErrInvalid)
	}
	return nil
}

func (s *APICatalogService) prepareMapping(ctx context.Context, catalog *model.APICatalog, mapping *model.APIGatewayMapping) error {
	if mapping.ServiceID == "" && mapping.RouteID == "" {
		return fmt.Errorf("%w: service_id or route_id is required", ErrInvalid)
	}
	if mapping.DefinitionID != "" {
		def, err := s.store.GetDefinition(ctx, mapping.DefinitionID)
		if err != nil {
			return err
		}
		if def.CatalogID != catalog.ID || def.TenantID != catalog.TenantID {
			return fmt.Errorf("%w: definition does not belong to this API", ErrInvalid)
		}
	}
	if mapping.RouteID != "" {
		route, err := s.routes.GetByID(ctx, mapping.RouteID)
		if err != nil {
			return err
		}
		if route.TenantID != catalog.TenantID {
			return ErrForbidden
		}
		if route.Environment != catalog.Environment {
			return fmt.Errorf("%w: route environment does not match the API", ErrInvalid)
		}
		if mapping.ServiceID == "" {
			mapping.ServiceID = route.ServiceID
		} else if mapping.ServiceID != route.ServiceID {
			return fmt.Errorf("%w: route does not belong to the selected service", ErrInvalid)
		}
	}
	if mapping.ServiceID != "" {
		svc, err := s.services.GetByID(ctx, mapping.ServiceID)
		if err != nil {
			return err
		}
		if svc.TenantID != catalog.TenantID {
			return ErrForbidden
		}
		if svc.Environment != catalog.Environment {
			return fmt.Errorf("%w: service environment does not match the API", ErrInvalid)
		}
	}
	existing, err := s.store.ListMappings(ctx, catalog.ID)
	if err != nil {
		return err
	}
	for i := range existing {
		if mapping.RouteID != "" && existing[i].RouteID == mapping.RouteID {
			return fmt.Errorf("%w: route is already mapped to this API", ErrConflict)
		}
		if mapping.RouteID == "" && mapping.ServiceID != "" && existing[i].ServiceID == mapping.ServiceID && existing[i].RouteID == "" {
			return fmt.Errorf("%w: service is already mapped to this API", ErrConflict)
		}
	}
	return nil
}

func (s *APICatalogService) ensureMapping(ctx context.Context, catalog *model.APICatalog, definitionID, serviceID, routeID string) error {
	existing, err := s.store.ListMappings(ctx, catalog.ID)
	if err != nil {
		return err
	}
	for i := range existing {
		if routeID != "" && existing[i].RouteID == routeID {
			return nil
		}
		if routeID == "" && serviceID != "" && existing[i].ServiceID == serviceID && existing[i].RouteID == "" {
			return nil
		}
	}
	mapping := &model.APIGatewayMapping{
		DefinitionID: definitionID,
		ServiceID:    serviceID,
		RouteID:      routeID,
	}
	_, err = s.CreateMapping(ctx, catalog.ID, catalog.TenantID, mapping)
	return err
}

func (s *APICatalogService) decorateCatalogs(ctx context.Context, list []model.APICatalog) ([]model.APICatalog, error) {
	out := make([]model.APICatalog, 0, len(list))
	for i := range list {
		item := list[i]
		definitions, err := s.store.ListDefinitions(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		mappings, err := s.store.ListMappings(ctx, item.ID)
		if err != nil {
			return nil, err
		}
		item.MappingCount = len(mappings)
		if len(definitions) > 0 {
			item.CurrentVersion = definitions[0].Version
			for j := range definitions {
				if definitions[j].HasOpenAPI || definitions[j].OpenAPIDocument != "" {
					item.HasOpenAPI = true
				}
				if definitions[j].Status == apiDefinitionPublished {
					item.CurrentVersion = definitions[j].Version
				}
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *APICatalogService) decorateMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error) {
	list, err := s.store.ListMappings(ctx, catalogID)
	if err != nil {
		return nil, err
	}
	out := make([]model.APIGatewayMapping, 0, len(list))
	for i := range list {
		item := list[i]
		if item.ServiceID != "" && s.services != nil {
			svc, err := s.services.GetByID(ctx, item.ServiceID)
			if err == nil {
				item.ServiceName = svc.Name
				item.Environment = svc.Environment
			} else if err != repository.ErrNotFound {
				return nil, err
			}
		}
		if item.RouteID != "" && s.routes != nil {
			route, err := s.routes.GetByID(ctx, item.RouteID)
			if err == nil {
				item.RouteName = route.Name
				if item.Environment == "" {
					item.Environment = route.Environment
				}
				if item.ServiceID == "" {
					item.ServiceID = route.ServiceID
				}
			} else if err != repository.ErrNotFound {
				return nil, err
			}
		}
		out = append(out, item)
	}
	return out, nil
}

func publicDefinition(item model.APIDefinition) model.APIDefinition {
	item.HasOpenAPI = item.OpenAPIDocument != "" || item.HasOpenAPI
	item.OpenAPIDocument = ""
	return item
}

func openAPIPayload(def *model.APIDefinition) *model.APIOpenAPIDocument {
	return &model.APIOpenAPIDocument{
		DefinitionID: def.ID,
		CatalogID:    def.CatalogID,
		Version:      def.Version,
		SpecType:     def.OpenAPISpecType,
		Title:        def.OpenAPITitle,
		SpecVersion:  def.OpenAPIVersion,
		Document:     def.OpenAPIDocument,
	}
}

func applyOpenAPI(def *model.APIDefinition, document string) error {
	document = strings.TrimSpace(document)
	if document == "" {
		return fmt.Errorf("%w: document is required", ErrInvalid)
	}
	if len(document) > maxOpenAPIDocumentBytes {
		return fmt.Errorf("%w: document exceeds 1MB", ErrInvalid)
	}
	doc, err := parseSpecDocument(document)
	if err != nil {
		return err
	}
	def.OpenAPIDocument = document
	def.OpenAPISpecType = doc.specType()
	def.OpenAPITitle = doc.Info.Title
	def.OpenAPIVersion = doc.Info.Version
	def.HasOpenAPI = true
	return nil
}

func mappedIDs(mappings []model.APIGatewayMapping) (map[string]bool, map[string]bool) {
	routes := map[string]bool{}
	services := map[string]bool{}
	for i := range mappings {
		if mappings[i].RouteID != "" {
			routes[mappings[i].RouteID] = true
		}
		if mappings[i].ServiceID != "" {
			services[mappings[i].ServiceID] = true
		}
	}
	return routes, services
}

func slugFromName(name string) string {
	var b strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastHyphen = false
		case unicode.IsSpace(r) || r == '_' || r == '-' || r == '.':
			if b.Len() > 0 && !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "api"
	}
	if len(slug) > 63 {
		slug = strings.Trim(slug[:63], "-")
	}
	if slug[0] >= '0' && slug[0] <= '9' {
		slug = "api-" + slug
		if len(slug) > 63 {
			slug = slug[:63]
		}
	}
	return slug
}
