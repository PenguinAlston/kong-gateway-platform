package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

const revokedTokenPrefix = "jwt:revoked:"

// TokenRevocation stores revoked JWT IDs in Redis until the token expires.
type TokenRevocation struct {
	client *redis.Client
}

func NewTokenRevocation(client *redis.Client) *TokenRevocation {
	return &TokenRevocation{client: client}
}

func (t *TokenRevocation) Revoke(ctx context.Context, jti string, ttl time.Duration) error {
	if t == nil || t.client == nil {
		return fmt.Errorf("token revocation store is not configured")
	}
	if jti == "" {
		return fmt.Errorf("jti is required")
	}
	if ttl <= 0 {
		ttl = time.Minute
	}
	if err := t.client.Set(ctx, revokedTokenPrefix+jti, "1", ttl).Err(); err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	return nil
}

func (t *TokenRevocation) Revoked(ctx context.Context, jti string) (bool, error) {
	if t == nil || t.client == nil || jti == "" {
		return false, nil
	}
	n, err := t.client.Exists(ctx, revokedTokenPrefix+jti).Result()
	if err != nil {
		return false, fmt.Errorf("check revoked token: %w", err)
	}
	return n > 0, nil
}
