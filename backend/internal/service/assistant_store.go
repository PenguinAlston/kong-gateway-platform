package service

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

// AssistantStore persists conversations, pending writes, and scoped memories.
type AssistantStore interface {
	CreateConversation(ctx context.Context, item *model.AssistantConversation) error
	GetConversation(ctx context.Context, id, userID, tenantID string) (*model.AssistantConversation, error)
	ListConversations(ctx context.Context, userID, tenantID string) ([]model.AssistantConversation, error)
	TouchConversation(ctx context.Context, id, title, summary string) error
	AddMessage(ctx context.Context, item *model.AssistantMessage) error
	ListMessages(ctx context.Context, conversationID string, limit int) ([]model.AssistantMessage, error)
	CreateAction(ctx context.Context, item *model.AssistantAction) error
	GetAction(ctx context.Context, id, userID string) (*model.AssistantAction, error)
	ClaimAction(ctx context.Context, id, userID string) (*model.AssistantAction, error)
	ListPendingActions(ctx context.Context, conversationID, userID string) ([]model.AssistantAction, error)
	UpdateAction(ctx context.Context, item *model.AssistantAction) error
	ListMemories(ctx context.Context, userID, tenantID string) ([]model.AssistantMemory, error)
	CreateMemory(ctx context.Context, item *model.AssistantMemory) error
	DeleteMemory(ctx context.Context, id, userID, tenantID string) error
}

// MemoryAssistantStore is an in-memory store for tests.
type MemoryAssistantStore struct {
	mu            sync.Mutex
	conversations map[string]model.AssistantConversation
	messages      map[string][]model.AssistantMessage
	actions       map[string]model.AssistantAction
	memories      map[string]model.AssistantMemory
}

func NewMemoryAssistantStore() *MemoryAssistantStore {
	return &MemoryAssistantStore{
		conversations: map[string]model.AssistantConversation{},
		messages:      map[string][]model.AssistantMessage{},
		actions:       map[string]model.AssistantAction{},
		memories:      map[string]model.AssistantMemory{},
	}
}

func (s *MemoryAssistantStore) CreateConversation(_ context.Context, item *model.AssistantConversation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	s.conversations[item.ID] = *item
	return nil
}

func (s *MemoryAssistantStore) GetConversation(_ context.Context, id, userID, tenantID string) (*model.AssistantConversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.conversations[id]
	if !ok || item.UserID != userID || item.TenantID != tenantID {
		return nil, repository.ErrNotFound
	}
	copy := item
	return &copy, nil
}

func (s *MemoryAssistantStore) ListConversations(_ context.Context, userID, tenantID string) ([]model.AssistantConversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.AssistantConversation, 0)
	for _, item := range s.conversations {
		if item.UserID != userID || item.TenantID != tenantID {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *MemoryAssistantStore) TouchConversation(_ context.Context, id, title, summary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.conversations[id]
	if !ok {
		return repository.ErrNotFound
	}
	if title != "" {
		item.Title = title
	}
	if summary != "" {
		item.Summary = summary
	}
	item.UpdatedAt = time.Now().UTC()
	s.conversations[id] = item
	return nil
}

func (s *MemoryAssistantStore) AddMessage(_ context.Context, item *model.AssistantMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	s.messages[item.ConversationID] = append(s.messages[item.ConversationID], *item)
	return nil
}

func (s *MemoryAssistantStore) ListMessages(_ context.Context, conversationID string, limit int) ([]model.AssistantMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.messages[conversationID]
	if limit > 0 && len(items) > limit {
		items = items[len(items)-limit:]
	}
	out := make([]model.AssistantMessage, len(items))
	copy(out, items)
	return out, nil
}

func (s *MemoryAssistantStore) CreateAction(_ context.Context, item *model.AssistantAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	if item.Status == "" {
		item.Status = "pending"
	}
	s.actions[item.ID] = *item
	return nil
}

func (s *MemoryAssistantStore) GetAction(_ context.Context, id, userID string) (*model.AssistantAction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.actions[id]
	if !ok || item.UserID != userID {
		return nil, repository.ErrNotFound
	}
	copy := item
	return &copy, nil
}

func (s *MemoryAssistantStore) ClaimAction(_ context.Context, id, userID string) (*model.AssistantAction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.actions[id]
	if !ok || item.UserID != userID || item.Status != "pending" {
		return nil, repository.ErrNotFound
	}
	item.Status = "executing"
	item.UpdatedAt = time.Now().UTC()
	s.actions[id] = item
	copy := item
	return &copy, nil
}

func (s *MemoryAssistantStore) ListPendingActions(_ context.Context, conversationID, userID string) ([]model.AssistantAction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.AssistantAction, 0)
	for _, item := range s.actions {
		if item.ConversationID == conversationID && item.UserID == userID && item.Status == "pending" {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *MemoryAssistantStore) UpdateAction(_ context.Context, item *model.AssistantAction) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.actions[item.ID]; !ok {
		return repository.ErrNotFound
	}
	item.UpdatedAt = time.Now().UTC()
	s.actions[item.ID] = *item
	return nil
}

func (s *MemoryAssistantStore) ListMemories(_ context.Context, userID, tenantID string) ([]model.AssistantMemory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]model.AssistantMemory, 0)
	for _, item := range s.memories {
		if item.UserID != userID {
			continue
		}
		if item.TenantID != tenantID {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *MemoryAssistantStore) CreateMemory(_ context.Context, item *model.AssistantMemory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	s.memories[item.ID] = *item
	return nil
}

func (s *MemoryAssistantStore) DeleteMemory(_ context.Context, id, userID, tenantID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.memories[id]
	if !ok || item.UserID != userID || item.TenantID != tenantID {
		return repository.ErrNotFound
	}
	delete(s.memories, id)
	return nil
}
