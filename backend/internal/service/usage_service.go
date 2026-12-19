package service

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

type UsageService struct {
	redis *redis.Client
}

func NewUsageService(r *redis.Client) *UsageService {
	return &UsageService{redis: r}
}

func (s *UsageService) Incr(ctx context.Context, tenantID, routeID string) error {
	key := fmt.Sprint("usage:", tenantID, ":", time.Now().Format("2006-01-02"))
	pipe := s.redis.Pipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 48*time.Hour)
	if routeID != "" {
		rk := fmt.Sprint(key, ":", routeID)
		pipe.Incr(ctx, rk)
		pipe.Expire(ctx, rk, 48*time.Hour)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (s *UsageService) Daily(ctx context.Context, tenantID string, days int) (map[string]int64, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	result := make(map[string]int64)
	for i := 0; i < days; i++ {
		d := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		key := fmt.Sprint("usage:", tenantID, ":", d)
		v, err := s.redis.Get(ctx, key).Int64()
		if err == redis.Nil {
			result[d] = 0
			continue
		}
		if err != nil {
			return nil, err
		}
		result[d] = v
	}
	return result, nil
}
