package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
)

const (
	tagPlatform     = "kgp"
	tagTenantPrefix = "tenant:"
	tagEnvPrefix    = "env:"
	tagIDPrefix     = "rid:"
	tagRevPrefix    = "rev:"
)

func ownershipTags(tenantID, env, resourceID string, rev time.Time) []string {
	if rev.IsZero() {
		rev = time.Now().UTC()
	}
	return []string{
		tagPlatform,
		tagTenantPrefix + tenantID,
		tagEnvPrefix + env,
		tagIDPrefix + resourceID,
		tagRevPrefix + strconv.FormatInt(rev.Unix(), 10),
	}
}

// kongOwned reports whether the platform may mutate a Kong object.
// Untagged objects stay mutable so resources created before tagging keep working.
// Objects tagged by this platform must match tenant and platform resource id.
func kongOwned(tags []string, tenantID, resourceID string) error {
	if len(tags) == 0 {
		return nil
	}
	platform := false
	tenant := ""
	rid := ""
	for _, tag := range tags {
		switch {
		case tag == tagPlatform:
			platform = true
		case strings.HasPrefix(tag, tagTenantPrefix):
			tenant = strings.TrimPrefix(tag, tagTenantPrefix)
		case strings.HasPrefix(tag, tagIDPrefix):
			rid = strings.TrimPrefix(tag, tagIDPrefix)
		}
	}
	if !platform && tenant == "" && rid == "" {
		return fmt.Errorf("%w: kong resource is not owned by this platform", ErrForbidden)
	}
	if tenant != "" && tenant != tenantID {
		return fmt.Errorf("%w: kong resource belongs to another tenant", ErrForbidden)
	}
	if rid != "" && resourceID != "" && rid != resourceID {
		return fmt.Errorf("%w: kong resource belongs to another platform object", ErrForbidden)
	}
	return nil
}

func (s *GatewayService) ensureKongServiceOwned(ctx context.Context, id, tenantID, kongID string) error {
	if kongID == "" || s.kong == nil {
		return nil
	}
	current, err := s.kong.GetService(ctx, kongID)
	if err != nil {
		if kong.NotFound(err) {
			return nil
		}
		return err
	}
	return kongOwned(current.Tags, tenantID, id)
}

func (s *GatewayService) ensureKongRouteOwned(ctx context.Context, id, tenantID, kongID string) error {
	if kongID == "" || s.kong == nil {
		return nil
	}
	current, err := s.kong.GetRoute(ctx, kongID)
	if err != nil {
		if kong.NotFound(err) {
			return nil
		}
		return err
	}
	return kongOwned(current.Tags, tenantID, id)
}

func (s *GatewayService) ensureKongPluginOwned(ctx context.Context, id, tenantID, kongID string) error {
	if kongID == "" || s.kong == nil {
		return nil
	}
	current, err := s.kong.GetPlugin(ctx, kongID)
	if err != nil {
		if kong.NotFound(err) {
			return nil
		}
		return err
	}
	return kongOwned(current.Tags, tenantID, id)
}
