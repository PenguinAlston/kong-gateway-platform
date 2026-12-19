package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func NormalizeEnv(env string) (string, error) {
	if env == "" {
		return "dev", nil
	}
	switch env {
	case "dev", "staging", "prod":
		return env, nil
	default:
		return "", fmt.Errorf("%w: environment must be dev, staging, or prod", ErrInvalid)
	}
}

func KongObjectName(tenantID, env, name string) string {
	var b strings.Builder
	for _, r := range tenantID + "--" + env + "--" + name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.', r == '~':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

func encodeList(items []string) (string, error) {
	if items == nil {
		items = []string{}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func decodeList(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}, nil
	}
	var items []string
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("%w: expected a JSON string array", ErrInvalid)
	}
	if items == nil {
		items = []string{}
	}
	return items, nil
}

func parseConfig(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]any{}, nil
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("%w: config must be a JSON object", ErrInvalid)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	return cfg, nil
}

func boolPtr(v bool) *bool {
	return &v
}

func rolledBack(pushErr, rollbackErr error) error {
	if rollbackErr != nil {
		return fmt.Errorf("%w; platform rollback failed: %v", pushErr, rollbackErr)
	}
	return fmt.Errorf("%w; platform state rolled back", pushErr)
}

func authorize(resourceTenant, callerTenant string) error {
	if callerTenant != "" && resourceTenant == callerTenant {
		return nil
	}
	return ErrForbidden
}

func authorizeRead(ctx context.Context, resourceTenant, callerTenant string) error {
	if err := authorize(resourceTenant, callerTenant); err == nil {
		return nil
	}
	if callerTenant == "" && ActorFrom(ctx).Role == "platform_admin" {
		return nil
	}
	return ErrForbidden
}

func requireTenantID(tenantID string) error {
	if tenantID == "" {
		return fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	return nil
}
