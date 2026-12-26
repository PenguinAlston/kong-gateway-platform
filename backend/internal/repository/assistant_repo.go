package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type AssistantRepo struct {
	db *DB
}

func NewAssistantRepo(db *DB) *AssistantRepo {
	return &AssistantRepo{db: db}
}

func (r *AssistantRepo) CreateConversation(ctx context.Context, item *model.AssistantConversation) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO assistant_conversations (id, user_id, tenant_id, title, summary, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		item.ID, item.UserID, nullable(item.TenantID), item.Title, item.Summary, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *AssistantRepo) GetConversation(ctx context.Context, id, userID, tenantID string) (*model.AssistantConversation, error) {
	row := r.db.Pool.QueryRow(ctx, `
		SELECT id, user_id, COALESCE(tenant_id::text, ''), title, summary, created_at, updated_at
		FROM assistant_conversations
		WHERE id = $1 AND user_id = $2 AND tenant_id::text = $3`, id, userID, tenantID)
	return scanConversation(row)
}

func (r *AssistantRepo) ListConversations(ctx context.Context, userID, tenantID string) ([]model.AssistantConversation, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, user_id, COALESCE(tenant_id::text, ''), title, summary, created_at, updated_at
		FROM assistant_conversations
		WHERE user_id = $1 AND tenant_id::text = $2
		ORDER BY updated_at DESC
		LIMIT 50`, userID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AssistantConversation, 0)
	for rows.Next() {
		item, err := scanConversation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (r *AssistantRepo) TouchConversation(ctx context.Context, id, title, summary string) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE assistant_conversations
		SET title = CASE WHEN $2 = '' THEN title ELSE $2 END,
		    summary = CASE WHEN $3 = '' THEN summary ELSE $3 END,
		    updated_at = NOW()
		WHERE id = $1`, id, title, summary)
	return err
}

func (r *AssistantRepo) AddMessage(ctx context.Context, item *model.AssistantMessage) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	payload := item.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO assistant_messages (id, conversation_id, role, content, tool_name, tool_call_id, payload, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
		item.ID, item.ConversationID, item.Role, item.Content, item.ToolName, item.ToolCallID, string(payload), item.CreatedAt)
	return err
}

func (r *AssistantRepo) ListMessages(ctx context.Context, conversationID string, limit int) ([]model.AssistantMessage, error) {
	if limit <= 0 {
		limit = 40
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, conversation_id, role, content, tool_name, tool_call_id, payload, created_at
		FROM assistant_messages
		WHERE conversation_id = $1
		ORDER BY created_at DESC
		LIMIT $2`, conversationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rev := make([]model.AssistantMessage, 0)
	for rows.Next() {
		var item model.AssistantMessage
		if err := rows.Scan(&item.ID, &item.ConversationID, &item.Role, &item.Content, &item.ToolName, &item.ToolCallID, &item.Payload, &item.CreatedAt); err != nil {
			return nil, err
		}
		rev = append(rev, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]model.AssistantMessage, 0, len(rev))
	for i := len(rev) - 1; i >= 0; i-- {
		out = append(out, rev[i])
	}
	return out, nil
}

func (r *AssistantRepo) CreateAction(ctx context.Context, item *model.AssistantAction) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	if item.Status == "" {
		item.Status = "pending"
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO assistant_actions (id, conversation_id, user_id, tenant_id, environment, tool_name, arguments, preview, status, result, error_text, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9,$10::jsonb,$11,$12,$13)`,
		item.ID, item.ConversationID, item.UserID, nullable(item.TenantID), item.Environment, item.ToolName,
		string(jsonOrEmpty(item.Arguments, "{}")), string(jsonOrEmpty(item.Preview, "{}")), item.Status, string(jsonOrEmpty(item.Result, "{}")), item.ErrorText, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *AssistantRepo) GetAction(ctx context.Context, id, userID string) (*model.AssistantAction, error) {
	row := r.db.Pool.QueryRow(ctx, `
		SELECT id, conversation_id, user_id, COALESCE(tenant_id::text, ''), environment, tool_name, arguments, preview, status, result, error_text, created_at, updated_at
		FROM assistant_actions WHERE id = $1 AND user_id = $2`, id, userID)
	return scanAction(row)
}

func (r *AssistantRepo) ClaimAction(ctx context.Context, id, userID string) (*model.AssistantAction, error) {
	row := r.db.Pool.QueryRow(ctx, `
		UPDATE assistant_actions
		SET status = 'executing', updated_at = NOW()
		WHERE id = $1 AND user_id = $2 AND status = 'pending'
		RETURNING id, conversation_id, user_id, COALESCE(tenant_id::text, ''), environment, tool_name, arguments, preview, status, result, error_text, created_at, updated_at`, id, userID)
	return scanAction(row)
}

func (r *AssistantRepo) ListPendingActions(ctx context.Context, conversationID, userID string) ([]model.AssistantAction, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, conversation_id, user_id, COALESCE(tenant_id::text, ''), environment, tool_name, arguments, preview, status, result, error_text, created_at, updated_at
		FROM assistant_actions
		WHERE conversation_id = $1 AND user_id = $2 AND status = 'pending'
		ORDER BY created_at`, conversationID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AssistantAction, 0)
	for rows.Next() {
		item, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (r *AssistantRepo) UpdateAction(ctx context.Context, item *model.AssistantAction) error {
	item.UpdatedAt = time.Now().UTC()
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE assistant_actions
		SET status = $2, result = $3::jsonb, error_text = $4, updated_at = $5
		WHERE id = $1`, item.ID, item.Status, string(jsonOrEmpty(item.Result, "{}")), item.ErrorText, item.UpdatedAt)
	return err
}

func (r *AssistantRepo) ListMemories(ctx context.Context, userID, tenantID string) ([]model.AssistantMemory, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, user_id, COALESCE(tenant_id::text, ''), kind, content, created_at, updated_at
		FROM assistant_memories
		WHERE user_id = $1 AND tenant_id::text = $2
		ORDER BY updated_at DESC
		LIMIT 50`, userID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AssistantMemory, 0)
	for rows.Next() {
		var item model.AssistantMemory
		if err := rows.Scan(&item.ID, &item.UserID, &item.TenantID, &item.Kind, &item.Content, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *AssistantRepo) CreateMemory(ctx context.Context, item *model.AssistantMemory) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO assistant_memories (id, user_id, tenant_id, kind, content, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		item.ID, item.UserID, nullable(item.TenantID), item.Kind, item.Content, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *AssistantRepo) DeleteMemory(ctx context.Context, id, userID, tenantID string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM assistant_memories WHERE id = $1 AND user_id = $2 AND tenant_id::text = $3`, id, userID, tenantID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanConversation(row rowScanner) (*model.AssistantConversation, error) {
	var item model.AssistantConversation
	if err := row.Scan(&item.ID, &item.UserID, &item.TenantID, &item.Title, &item.Summary, &item.CreatedAt, &item.UpdatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}

func scanAction(row rowScanner) (*model.AssistantAction, error) {
	var item model.AssistantAction
	if err := row.Scan(&item.ID, &item.ConversationID, &item.UserID, &item.TenantID, &item.Environment, &item.ToolName, &item.Arguments, &item.Preview, &item.Status, &item.Result, &item.ErrorText, &item.CreatedAt, &item.UpdatedAt); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &item, nil
}
