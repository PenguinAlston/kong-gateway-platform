package service

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func (s *GatewayService) applyGatewayUpstreamSync(ctx context.Context, tenantID, from, to string, serviceIDs map[string]string) error {
	if s.upstreams == nil {
		return nil
	}
	sourceServices, err := s.services.List(ctx, tenantID, from)
	if err != nil {
		return err
	}
	sourceUpstreams, err := s.upstreams.ListUpstreams(ctx, tenantID, from)
	if err != nil {
		return err
	}
	byID := map[string]model.GatewayUpstream{}
	for _, item := range sourceUpstreams {
		byID[item.ID] = item
	}
	targetUpstreams, err := s.upstreams.ListUpstreams(ctx, tenantID, to)
	if err != nil {
		return err
	}
	targetByName := map[string]model.GatewayUpstream{}
	for _, item := range targetUpstreams {
		targetByName[item.Name] = item
	}
	for _, src := range sourceServices {
		if strings.TrimSpace(src.UpstreamID) == "" {
			continue
		}
		upstream, ok := byID[src.UpstreamID]
		if !ok {
			continue
		}
		destID := serviceIDs[src.Name]
		if destID == "" {
			continue
		}
		destUpstream, exists := targetByName[upstream.Name]
		if !exists {
			created := upstream
			created.ID = ""
			created.KongID = ""
			created.Environment = to
			if err := s.CreateGatewayUpstream(ctx, &created); err != nil {
				return err
			}
			destUpstream = created
			targetByName[created.Name] = created
			targets, err := s.upstreams.ListTargetsByUpstream(ctx, upstream.ID)
			if err != nil {
				return err
			}
			for _, target := range targets {
				copyTarget := target
				copyTarget.ID = ""
				copyTarget.KongID = ""
				copyTarget.UpstreamID = destUpstream.ID
				copyTarget.Environment = to
				if err := s.CreateGatewayTarget(ctx, &copyTarget, tenantID); err != nil {
					return err
				}
			}
		}
		if _, err := s.AttachServiceUpstream(ctx, destID, destUpstream.ID, tenantID); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) requireUpstreams() error {
	if s == nil || s.upstreams == nil {
		return fmt.Errorf("%w: gateway upstreams are not configured", ErrInvalid)
	}
	return nil
}

func (s *GatewayService) ListGatewayUpstreams(ctx context.Context, tenantID, env string) ([]model.GatewayUpstream, error) {
	if err := s.requireUpstreams(); err != nil {
		return nil, err
	}
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.upstreams.ListUpstreams(ctx, tenantID, env)
}

func (s *GatewayService) ListAllGatewayUpstreams(ctx context.Context, env string) ([]model.GatewayUpstream, error) {
	if err := s.requireUpstreams(); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.upstreams.ListAllUpstreams(ctx, env)
}

func (s *GatewayService) GetGatewayUpstream(ctx context.Context, id, callerTenant string) (*model.GatewayUpstream, error) {
	if err := s.requireUpstreams(); err != nil {
		return nil, err
	}
	item, err := s.upstreams.GetUpstream(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *GatewayService) CreateGatewayUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	if err := prepareGatewayUpstream(item); err != nil {
		return err
	}
	if err := s.upstreams.CreateUpstream(ctx, item); err != nil {
		return err
	}
	if LiveSync(item.Environment) {
		if err := s.pushGatewayUpstream(ctx, item); err != nil {
			return rolledBack(err, s.upstreams.DeleteUpstream(ctx, item.ID))
		}
	}
	return recordChange(ctx, s.auditor, "upstream.create", "gateway_upstream", item.ID, item.TenantID, nil, item)
}

func (s *GatewayService) UpdateGatewayUpstream(ctx context.Context, incoming *model.GatewayUpstream, callerTenant string) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	prev, err := s.upstreams.GetUpstream(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	next := mergeGatewayUpstream(prev, incoming)
	if err := prepareGatewayUpstream(next); err != nil {
		return err
	}
	if err := s.upstreams.UpdateUpstream(ctx, next); err != nil {
		return err
	}
	if LiveSync(next.Environment) {
		if err := s.pushGatewayUpstream(ctx, next); err != nil {
			return rolledBack(err, s.upstreams.UpdateUpstream(ctx, prev))
		}
		if err := s.repushServicesForUpstream(ctx, next); err != nil {
			return err
		}
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "upstream.update", "gateway_upstream", next.ID, next.TenantID, prev, next)
}

func (s *GatewayService) DeleteGatewayUpstream(ctx context.Context, id, callerTenant string) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	prev, err := s.upstreams.GetUpstream(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	count, err := s.upstreams.CountServicesByUpstream(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("%w: upstream is still attached to a service", ErrInvalid)
	}
	targets, err := s.upstreams.ListTargetsByUpstream(ctx, id)
	if err != nil {
		return err
	}
	if LiveSync(prev.Environment) {
		if err := s.deleteGatewayUpstreamFromKong(ctx, prev, targets); err != nil {
			return err
		}
	}
	if err := s.upstreams.DeleteUpstream(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "upstream.delete", "gateway_upstream", prev.ID, prev.TenantID, prev, nil)
}

func (s *GatewayService) ListGatewayTargets(ctx context.Context, upstreamID, callerTenant string) ([]model.GatewayTarget, error) {
	upstream, err := s.GetGatewayUpstream(ctx, upstreamID, callerTenant)
	if err != nil {
		return nil, err
	}
	return s.upstreams.ListTargetsByUpstream(ctx, upstream.ID)
}

func (s *GatewayService) CreateGatewayTarget(ctx context.Context, item *model.GatewayTarget, callerTenant string) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	upstream, err := s.upstreams.GetUpstream(ctx, item.UpstreamID)
	if err != nil {
		return err
	}
	if err := authorize(upstream.TenantID, callerTenant); err != nil {
		return err
	}
	item.TenantID = upstream.TenantID
	item.Environment = upstream.Environment
	if err := prepareGatewayTarget(item); err != nil {
		return err
	}
	if err := s.upstreams.CreateTarget(ctx, item); err != nil {
		return err
	}
	if LiveSync(item.Environment) {
		if err := s.pushGatewayUpstream(ctx, upstream); err != nil {
			return rolledBack(err, s.upstreams.DeleteTarget(ctx, item.ID))
		}
		if err := s.pushGatewayTarget(ctx, upstream, item); err != nil {
			return rolledBack(err, s.upstreams.DeleteTarget(ctx, item.ID))
		}
	}
	return recordChange(ctx, s.auditor, "target.create", "gateway_target", item.ID, item.TenantID, nil, item)
}

func (s *GatewayService) UpdateGatewayTarget(ctx context.Context, incoming *model.GatewayTarget, callerTenant string) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	prev, err := s.upstreams.GetTarget(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	next := mergeGatewayTarget(prev, incoming)
	if err := prepareGatewayTarget(next); err != nil {
		return err
	}
	upstream, err := s.upstreams.GetUpstream(ctx, next.UpstreamID)
	if err != nil {
		return err
	}
	if err := s.upstreams.UpdateTarget(ctx, next); err != nil {
		return err
	}
	if LiveSync(next.Environment) {
		if err := s.replaceGatewayTargetOnKong(ctx, upstream, prev, next); err != nil {
			return rolledBack(err, s.upstreams.UpdateTarget(ctx, prev))
		}
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "target.update", "gateway_target", next.ID, next.TenantID, prev, next)
}

func (s *GatewayService) DeleteGatewayTarget(ctx context.Context, id, callerTenant string) error {
	if err := s.requireUpstreams(); err != nil {
		return err
	}
	prev, err := s.upstreams.GetTarget(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	upstream, err := s.upstreams.GetUpstream(ctx, prev.UpstreamID)
	if err != nil {
		return err
	}
	if LiveSync(prev.Environment) && prev.KongID != "" && upstream.KongID != "" {
		if err := s.ensureKongTargetOwned(ctx, prev, upstream); err != nil {
			return err
		}
		if err := s.kong.DeleteTarget(ctx, upstream.KongID, prev.KongID); err != nil {
			return err
		}
	}
	if err := s.upstreams.DeleteTarget(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "target.delete", "gateway_target", prev.ID, prev.TenantID, prev, nil)
}

func (s *GatewayService) AttachServiceUpstream(ctx context.Context, serviceID, upstreamID, callerTenant string) (*model.Service, error) {
	if err := s.requireUpstreams(); err != nil {
		return nil, err
	}
	svc, err := s.services.GetByID(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	if err := authorize(svc.TenantID, callerTenant); err != nil {
		return nil, err
	}
	upstream, err := s.upstreams.GetUpstream(ctx, upstreamID)
	if err != nil {
		return nil, err
	}
	if upstream.TenantID != svc.TenantID || upstream.Environment != svc.Environment {
		return nil, fmt.Errorf("%w: upstream must belong to the same tenant and environment", ErrInvalid)
	}
	prev := *svc
	svc.UpstreamID = upstream.ID
	svc.ConnectTimeout = upstream.ConnectTimeout
	svc.WriteTimeout = upstream.WriteTimeout
	svc.ReadTimeout = upstream.ReadTimeout
	svc.Retries = upstream.Retries
	if err := s.services.Update(ctx, svc); err != nil {
		return nil, err
	}
	if LiveSync(svc.Environment) {
		if err := s.pushGatewayUpstreamTree(ctx, upstream); err != nil {
			return nil, rolledBack(err, s.services.Update(ctx, &prev))
		}
		if err := s.pushService(ctx, svc); err != nil {
			return nil, rolledBack(err, s.services.Update(ctx, &prev))
		}
	}
	if err := recordChange(ctx, s.auditor, "service.attach_upstream", "service", svc.ID, svc.TenantID, prev, svc); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *GatewayService) DetachServiceUpstream(ctx context.Context, serviceID, callerTenant string) (*model.Service, error) {
	svc, err := s.services.GetByID(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	if err := authorize(svc.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if strings.TrimSpace(svc.UpstreamID) == "" {
		return svc, nil
	}
	prev := *svc
	svc.UpstreamID = ""
	if err := s.services.Update(ctx, svc); err != nil {
		return nil, err
	}
	if LiveSync(svc.Environment) {
		if err := s.pushService(ctx, svc); err != nil {
			return nil, rolledBack(err, s.services.Update(ctx, &prev))
		}
	}
	if err := recordChange(ctx, s.auditor, "service.detach_upstream", "service", svc.ID, svc.TenantID, prev, svc); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *GatewayService) EnableServiceLoadBalance(ctx context.Context, serviceID, callerTenant string) (*model.GatewayUpstream, error) {
	if err := s.requireUpstreams(); err != nil {
		return nil, err
	}
	svc, err := s.services.GetByID(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	if err := authorize(svc.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if strings.TrimSpace(svc.UpstreamID) != "" {
		return s.GetGatewayUpstream(ctx, svc.UpstreamID, callerTenant)
	}
	upstream := &model.GatewayUpstream{
		TenantID:    svc.TenantID,
		Name:        svc.Name,
		Environment: svc.Environment,
	}
	if err := s.CreateGatewayUpstream(ctx, upstream); err != nil {
		return nil, err
	}
	target := &model.GatewayTarget{
		UpstreamID: upstream.ID,
		Target:     net.JoinHostPort(svc.Host, strconv.Itoa(svc.Port)),
		Weight:     100,
	}
	if err := s.CreateGatewayTarget(ctx, target, callerTenant); err != nil {
		return nil, err
	}
	if _, err := s.AttachServiceUpstream(ctx, svc.ID, upstream.ID, callerTenant); err != nil {
		return nil, err
	}
	return upstream, nil
}

func (s *GatewayService) kongServiceHost(ctx context.Context, svc *model.Service) (string, error) {
	if svc == nil || strings.TrimSpace(svc.UpstreamID) == "" || s.upstreams == nil {
		if svc == nil {
			return "", nil
		}
		return svc.Host, nil
	}
	upstream, err := s.upstreams.GetUpstream(ctx, svc.UpstreamID)
	if err != nil {
		return "", err
	}
	if err := s.pushGatewayUpstreamTree(ctx, upstream); err != nil {
		return "", err
	}
	return KongObjectName(upstream.TenantID, upstream.Environment, upstream.Name), nil
}

func (s *GatewayService) expectedKongServiceHost(ctx context.Context, svc model.Service) string {
	if strings.TrimSpace(svc.UpstreamID) == "" || s.upstreams == nil {
		return svc.Host
	}
	upstream, err := s.upstreams.GetUpstream(ctx, svc.UpstreamID)
	if err != nil {
		return svc.Host
	}
	return KongObjectName(upstream.TenantID, upstream.Environment, upstream.Name)
}

func (s *GatewayService) reconcileGatewayUpstreams(ctx context.Context, snap model.Snapshot) error {
	for i := range snap.GatewayUpstreams {
		if err := s.pushGatewayUpstream(ctx, &snap.GatewayUpstreams[i]); err != nil {
			return err
		}
	}
	byID := map[string]model.GatewayUpstream{}
	for _, item := range snap.GatewayUpstreams {
		byID[item.ID] = item
	}
	for i := range snap.GatewayTargets {
		upstream, ok := byID[snap.GatewayTargets[i].UpstreamID]
		if !ok {
			return fmt.Errorf("%w: target upstream is missing", ErrInvalid)
		}
		if err := s.pushGatewayTarget(ctx, &upstream, &snap.GatewayTargets[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) deleteGatewayUpstreamExtras(ctx context.Context, previous, desired model.Snapshot) error {
	keepTargets := idsOf(len(desired.GatewayTargets), func(i int) string { return desired.GatewayTargets[i].KongID })
	keepUpstreams := idsOf(len(desired.GatewayUpstreams), func(i int) string { return desired.GatewayUpstreams[i].KongID })
	upstreamKong := map[string]string{}
	for _, item := range previous.GatewayUpstreams {
		upstreamKong[item.ID] = item.KongID
	}
	for _, target := range previous.GatewayTargets {
		if target.KongID == "" || keepTargets[target.KongID] {
			continue
		}
		kongUpstreamID := upstreamKong[target.UpstreamID]
		if kongUpstreamID == "" {
			continue
		}
		if err := s.kong.DeleteTarget(ctx, kongUpstreamID, target.KongID); err != nil {
			return err
		}
	}
	for _, upstream := range previous.GatewayUpstreams {
		if upstream.KongID == "" || keepUpstreams[upstream.KongID] {
			continue
		}
		if err := s.ensureKongUpstreamOwned(ctx, upstream.ID, upstream.TenantID, upstream.KongID); err != nil {
			return err
		}
		if err := s.kong.DeleteUpstream(ctx, upstream.KongID); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) pushGatewayUpstreamTree(ctx context.Context, upstream *model.GatewayUpstream) error {
	if err := s.pushGatewayUpstream(ctx, upstream); err != nil {
		return err
	}
	targets, err := s.upstreams.ListTargetsByUpstream(ctx, upstream.ID)
	if err != nil {
		return err
	}
	for i := range targets {
		if err := s.pushGatewayTarget(ctx, upstream, &targets[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) pushGatewayUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	if s.kong == nil {
		return fmt.Errorf("%w: kong client is required", ErrInvalid)
	}
	body := kongUpstreamBody(item)
	if item.KongID == "" {
		created, err := s.kong.CreateUpstream(ctx, body)
		if err != nil {
			return err
		}
		item.KongID = created.ID
		if err := s.upstreams.UpdateUpstream(ctx, item); err != nil {
			if delErr := s.kong.DeleteUpstream(ctx, created.ID); delErr != nil {
				return fmt.Errorf("save upstream kong id: %w; kong cleanup: %v", err, delErr)
			}
			item.KongID = ""
			return err
		}
		return nil
	}
	if err := s.ensureKongUpstreamOwned(ctx, item.ID, item.TenantID, item.KongID); err != nil {
		return err
	}
	if _, err := s.kong.UpdateUpstream(ctx, item.KongID, body); err != nil {
		if kong.NotFound(err) {
			item.KongID = ""
			if saveErr := s.upstreams.UpdateUpstream(ctx, item); saveErr != nil {
				return saveErr
			}
			return s.pushGatewayUpstream(ctx, item)
		}
		return err
	}
	return nil
}

func (s *GatewayService) pushGatewayTarget(ctx context.Context, upstream *model.GatewayUpstream, item *model.GatewayTarget) error {
	if upstream.KongID == "" {
		if err := s.pushGatewayUpstream(ctx, upstream); err != nil {
			return err
		}
	}
	body := kong.Target{
		Target: item.Target,
		Weight: kongTargetWeight(item),
		Tags:   ownershipTags(item.TenantID, item.Environment, item.ID, item.UpdatedAt),
	}
	var previousLive *kong.Target
	if item.KongID != "" {
		live, err := s.kong.GetTarget(ctx, upstream.KongID, item.KongID)
		if err != nil && !kong.NotFound(err) {
			return err
		}
		if err == nil && live.Target == item.Target && live.Weight == kongTargetWeight(item) {
			return nil
		}
		if err == nil {
			previousLive = live
			if delErr := s.kong.DeleteTarget(ctx, upstream.KongID, item.KongID); delErr != nil {
				return delErr
			}
		}
		item.KongID = ""
	}
	created, err := s.kong.CreateTarget(ctx, upstream.KongID, body)
	if err != nil {
		if previousLive != nil {
			if restored, restoreErr := s.kong.CreateTarget(ctx, upstream.KongID, kong.Target{
				Target: previousLive.Target,
				Weight: previousLive.Weight,
				Tags:   previousLive.Tags,
			}); restoreErr != nil {
				return fmt.Errorf("%w; restore previous kong target: %v", err, restoreErr)
			} else {
				item.KongID = restored.ID
				_ = s.upstreams.UpdateTarget(ctx, item)
			}
		}
		return err
	}
	item.KongID = created.ID
	if err := s.upstreams.UpdateTarget(ctx, item); err != nil {
		if delErr := s.kong.DeleteTarget(ctx, upstream.KongID, created.ID); delErr != nil {
			return fmt.Errorf("save target kong id: %w; kong cleanup: %v", err, delErr)
		}
		item.KongID = ""
		return err
	}
	return nil
}

func (s *GatewayService) replaceGatewayTargetOnKong(ctx context.Context, upstream *model.GatewayUpstream, prev, next *model.GatewayTarget) error {
	if prev.KongID != "" && upstream.KongID != "" {
		if err := s.kong.DeleteTarget(ctx, upstream.KongID, prev.KongID); err != nil {
			return err
		}
		next.KongID = ""
	}
	if err := s.pushGatewayTarget(ctx, upstream, next); err != nil {
		if prev.KongID != "" && upstream.KongID != "" {
			restored, restoreErr := s.kong.CreateTarget(ctx, upstream.KongID, kong.Target{
				Target: prev.Target,
				Weight: kongTargetWeight(prev),
				Tags:   ownershipTags(prev.TenantID, prev.Environment, prev.ID, prev.UpdatedAt),
			})
			if restoreErr != nil {
				return fmt.Errorf("%w; restore previous kong target: %v", err, restoreErr)
			}
			prev.KongID = restored.ID
			if saveErr := s.upstreams.UpdateTarget(ctx, prev); saveErr != nil {
				return fmt.Errorf("%w; save restored kong target id: %v", err, saveErr)
			}
		}
		return err
	}
	return nil
}

func (s *GatewayService) deleteGatewayUpstreamFromKong(ctx context.Context, upstream *model.GatewayUpstream, targets []model.GatewayTarget) error {
	if upstream.KongID == "" {
		return nil
	}
	if err := s.ensureKongUpstreamOwned(ctx, upstream.ID, upstream.TenantID, upstream.KongID); err != nil {
		return err
	}
	for _, target := range targets {
		if target.KongID == "" {
			continue
		}
		if err := s.kong.DeleteTarget(ctx, upstream.KongID, target.KongID); err != nil {
			return err
		}
	}
	return s.kong.DeleteUpstream(ctx, upstream.KongID)
}

func (s *GatewayService) repushServicesForUpstream(ctx context.Context, upstream *model.GatewayUpstream) error {
	services, err := s.services.List(ctx, upstream.TenantID, upstream.Environment)
	if err != nil {
		return err
	}
	for i := range services {
		if services[i].UpstreamID != upstream.ID {
			continue
		}
		if err := s.pushService(ctx, &services[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) ensureKongUpstreamOwned(ctx context.Context, id, tenantID, kongID string) error {
	if kongID == "" || s.kong == nil {
		return nil
	}
	current, err := s.kong.GetUpstream(ctx, kongID)
	if err != nil {
		if kong.NotFound(err) {
			return nil
		}
		return err
	}
	return kongOwned(current.Tags, tenantID, id)
}

func (s *GatewayService) ensureKongTargetOwned(ctx context.Context, target *model.GatewayTarget, upstream *model.GatewayUpstream) error {
	if target.KongID == "" || upstream.KongID == "" || s.kong == nil {
		return nil
	}
	current, err := s.kong.GetTarget(ctx, upstream.KongID, target.KongID)
	if err != nil {
		if kong.NotFound(err) {
			return nil
		}
		return err
	}
	return kongOwned(current.Tags, target.TenantID, target.ID)
}

func prepareGatewayUpstream(item *model.GatewayUpstream) error {
	item.Name = strings.TrimSpace(item.Name)
	item.DisplayName = strings.TrimSpace(item.DisplayName)
	item.Description = strings.TrimSpace(item.Description)
	item.HashOnHeader = strings.TrimSpace(item.HashOnHeader)
	item.HashOnCookie = strings.TrimSpace(item.HashOnCookie)
	item.HostHeader = strings.TrimSpace(item.HostHeader)
	if item.Name == "" || item.TenantID == "" {
		return fmt.Errorf("%w: name and tenant_id are required", ErrInvalid)
	}
	env, err := NormalizeEnv(item.Environment)
	if err != nil {
		return err
	}
	item.Environment = env
	if item.Algorithm == "" {
		item.Algorithm = "round-robin"
	}
	if !kongAlgorithmSupported(item.Algorithm) {
		return fmt.Errorf("%w: algorithm %s is not supported by Kong 3.9.5 OSS", ErrInvalid, item.Algorithm)
	}
	if item.Slots == 0 {
		item.Slots = 10000
	}
	if item.Slots < 10 || item.Slots > 65536 {
		return fmt.Errorf("%w: slots must be between 10 and 65536", ErrInvalid)
	}
	if item.HashOn == "" {
		item.HashOn = "none"
	}
	if item.HashFallback == "" {
		item.HashFallback = "none"
	}
	if err := validateHashField(item.HashOn, "hash_on"); err != nil {
		return err
	}
	if err := validateHashField(item.HashFallback, "hash_fallback"); err != nil {
		return err
	}
	if item.HashOn == "header" && item.HashOnHeader == "" {
		return fmt.Errorf("%w: hash_on_header is required when hash_on is header", ErrInvalid)
	}
	if item.HashOn == "cookie" && item.HashOnCookie == "" {
		return fmt.Errorf("%w: hash_on_cookie is required when hash_on is cookie", ErrInvalid)
	}
	if item.HashOnCookiePath == "" {
		item.HashOnCookiePath = "/"
	}
	if item.Algorithm != "consistent-hashing" {
		item.HashOn = "none"
		item.HashFallback = "none"
	}
	if err := prepareHealthCheck(&item.HealthCheck); err != nil {
		return err
	}
	if err := prepareFailoverTimeouts(&item.ConnectTimeout, &item.WriteTimeout, &item.ReadTimeout, &item.Retries); err != nil {
		return err
	}
	if item.Status == "" || item.Status == "active" {
		item.Status = "enabled"
	}
	if item.Status != "enabled" && item.Status != "disabled" {
		return fmt.Errorf("%w: status must be enabled or disabled", ErrInvalid)
	}
	if item.DisplayName == "" {
		item.DisplayName = item.Name
	}
	return nil
}

func prepareGatewayTarget(item *model.GatewayTarget) error {
	item.Target = strings.TrimSpace(item.Target)
	item.Name = strings.TrimSpace(item.Name)
	if item.Target == "" || item.UpstreamID == "" || item.TenantID == "" {
		return fmt.Errorf("%w: target, upstream_id, and tenant_id are required", ErrInvalid)
	}
	host, port, err := net.SplitHostPort(item.Target)
	if err != nil || strings.TrimSpace(host) == "" {
		return fmt.Errorf("%w: target must be host:port", ErrInvalid)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("%w: target port must be between 1 and 65535", ErrInvalid)
	}
	if item.Weight == 0 {
		item.Weight = 100
	}
	if item.Weight < 1 || item.Weight > 65535 {
		return fmt.Errorf("%w: weight must be between 1 and 65535", ErrInvalid)
	}
	if item.Status == "" || item.Status == "active" {
		item.Status = "enabled"
		item.Enabled = true
	}
	switch item.Status {
	case "enabled":
		item.Enabled = true
	case "disabled":
		item.Enabled = false
	default:
		return fmt.Errorf("%w: target status must be enabled or disabled", ErrInvalid)
	}
	if item.LastHealthStatus == "" {
		item.LastHealthStatus = "unknown"
	}
	if item.Name == "" {
		item.Name = item.Target
	}
	env, err := NormalizeEnv(item.Environment)
	if err != nil {
		return err
	}
	item.Environment = env
	return nil
}

func mergeGatewayUpstream(prev, incoming *model.GatewayUpstream) *model.GatewayUpstream {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.DisplayName != "" {
		next.DisplayName = incoming.DisplayName
	}
	if incoming.Description != "" {
		next.Description = incoming.Description
	}
	if incoming.Algorithm != "" {
		next.Algorithm = incoming.Algorithm
	}
	if incoming.Slots != 0 {
		next.Slots = incoming.Slots
	}
	if incoming.HashOn != "" {
		next.HashOn = incoming.HashOn
	}
	if incoming.HashOnHeader != "" {
		next.HashOnHeader = incoming.HashOnHeader
	}
	if incoming.HashFallback != "" {
		next.HashFallback = incoming.HashFallback
	}
	if incoming.HashOnCookie != "" {
		next.HashOnCookie = incoming.HashOnCookie
	}
	if incoming.HashOnCookiePath != "" {
		next.HashOnCookiePath = incoming.HashOnCookiePath
	}
	if incoming.HostHeader != "" {
		next.HostHeader = incoming.HostHeader
	}
	if incoming.ConnectTimeout != 0 {
		next.ConnectTimeout = incoming.ConnectTimeout
	}
	if incoming.WriteTimeout != 0 {
		next.WriteTimeout = incoming.WriteTimeout
	}
	if incoming.ReadTimeout != 0 {
		next.ReadTimeout = incoming.ReadTimeout
	}
	if incoming.Retries != 0 {
		next.Retries = incoming.Retries
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Environment != "" {
		next.Environment = incoming.Environment
	}
	return &next
}

func mergeGatewayTarget(prev, incoming *model.GatewayTarget) *model.GatewayTarget {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.Target != "" {
		next.Target = incoming.Target
	}
	if incoming.Weight != 0 {
		next.Weight = incoming.Weight
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	return &next
}
