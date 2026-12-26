package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const deployLockTTL = 10 * time.Minute

// DeployLocker serializes publish, rollback, and reconcile for one tenant environment.
type DeployLocker interface {
	Lock(ctx context.Context, tenantID, env string) (func(), error)
}

type memoryDeployLocker struct {
	mu    sync.Mutex
	locks map[string]chan struct{}
}

func newMemoryDeployLocker() *memoryDeployLocker {
	return &memoryDeployLocker{locks: map[string]chan struct{}{}}
}

func (l *memoryDeployLocker) Lock(_ context.Context, tenantID, env string) (func(), error) {
	key := tenantID + "/" + env
	l.mu.Lock()
	if _, held := l.locks[key]; held {
		l.mu.Unlock()
		return nil, fmt.Errorf("%w: a deployment is already running for this environment", ErrConflict)
	}
	done := make(chan struct{})
	l.locks[key] = done
	l.mu.Unlock()
	return func() {
		l.mu.Lock()
		delete(l.locks, key)
		close(done)
		l.mu.Unlock()
	}, nil
}

type redisDeployLocker struct {
	client *redis.Client
	local  *memoryDeployLocker
}

// NewRedisDeployLocker serializes deployments across processes with Redis.
func NewRedisDeployLocker(client *redis.Client) DeployLocker {
	return &redisDeployLocker{client: client, local: newMemoryDeployLocker()}
}

func (l *redisDeployLocker) Lock(ctx context.Context, tenantID, env string) (func(), error) {
	unlockLocal, err := l.local.Lock(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	if l.client == nil {
		return unlockLocal, nil
	}
	key := "deploy-lock:" + tenantID + ":" + env
	token := uuid.NewString()
	ok, err := l.client.SetNX(ctx, key, token, deployLockTTL).Result()
	if err != nil {
		unlockLocal()
		return nil, err
	}
	if !ok {
		unlockLocal()
		return nil, fmt.Errorf("%w: a deployment is already running for this environment", ErrConflict)
	}
	return func() {
		current, getErr := l.client.Get(context.Background(), key).Result()
		if getErr == nil && current == token {
			_ = l.client.Del(context.Background(), key).Err()
		}
		unlockLocal()
	}, nil
}

func (s *ConfigService) SetDeployLocker(locker DeployLocker) {
	s.locker = locker
}

func (s *ConfigService) deployLocker() DeployLocker {
	if s.locker == nil {
		s.locker = newMemoryDeployLocker()
	}
	return s.locker
}

func (s *ConfigService) lockDeploy(ctx context.Context, tenantID, env string) (func(), error) {
	if s.deployments == nil {
		return func() {}, nil
	}
	unlock, err := s.deployLocker().Lock(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	if err := s.failInterruptedDeployments(ctx, tenantID, env); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

// RecoverInterruptedDeployments marks running jobs failed when no process holds the environment lock.
func (s *ConfigService) RecoverInterruptedDeployments(ctx context.Context) error {
	if s.deployments == nil {
		return nil
	}
	list, err := s.deployments.ListAll(ctx, "")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, job := range list {
		if job.Status != model.DeploymentStatusRunning {
			continue
		}
		key := job.TenantID + "/" + job.Environment
		if seen[key] {
			continue
		}
		seen[key] = true
		unlock, err := s.deployLocker().Lock(ctx, job.TenantID, job.Environment)
		if err != nil {
			continue
		}
		if err := s.failInterruptedDeployments(ctx, job.TenantID, job.Environment); err != nil {
			unlock()
			return err
		}
		unlock()
	}
	return nil
}

func (s *ConfigService) failInterruptedDeployments(ctx context.Context, tenantID, env string) error {
	list, err := s.deployments.List(ctx, tenantID, env)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range list {
		job := list[i]
		if job.Status != model.DeploymentStatusRunning {
			continue
		}
		job.Status = model.DeploymentStatusFailed
		job.FailureReason = "deployment interrupted"
		job.FinishedAt = &now
		job.Logs += now.Format(time.RFC3339) + " interrupted\n"
		if err := s.deployments.Update(ctx, &job); err != nil {
			return err
		}
	}
	return nil
}
