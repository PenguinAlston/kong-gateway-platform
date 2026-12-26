package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/llm"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const assistantHistoryLimit = 24
const assistantMaxToolRounds = 6

// AssistantLLM is the chat model used by the console assistant.
type AssistantLLM interface {
	Enabled() bool
	Chat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (llm.ChatResponse, error)
}

// AssistantService orchestrates chat, tool calls, confirmation, and memory.
type AssistantService struct {
	store   AssistantStore
	llm     AssistantLLM
	runtime *AssistantRuntime
}

type AssistantChatRequest struct {
	ConversationID string `json:"conversation_id"`
	Message        string `json:"message"`
	Environment    string `json:"environment"`
	Path           string `json:"path"`
}

type AssistantChatResponse struct {
	Conversation model.AssistantConversation `json:"conversation"`
	Messages     []model.AssistantMessage    `json:"messages"`
	Pending      []model.AssistantAction     `json:"pending"`
	Configured   bool                        `json:"configured"`
}

type AssistantConfirmResponse struct {
	Action     model.AssistantAction   `json:"action"`
	Message    model.AssistantMessage  `json:"message"`
	SecretOnce string                  `json:"secret_once,omitempty"`
	Pending    []model.AssistantAction `json:"pending"`
}

func NewAssistantService(store AssistantStore, client AssistantLLM, runtime *AssistantRuntime) *AssistantService {
	if runtime != nil {
		runtime.Store = store
	}
	return &AssistantService{store: store, llm: client, runtime: runtime}
}

func (s *AssistantService) Status() map[string]any {
	configured := s.llm != nil && s.llm.Enabled()
	return map[string]any{"configured": configured}
}

func (s *AssistantService) ListConversations(ctx context.Context, session AssistantSession) ([]model.AssistantConversation, error) {
	if strings.TrimSpace(session.TenantID) == "" {
		return nil, fmt.Errorf("%w: select a tenant", ErrInvalid)
	}
	return s.store.ListConversations(ctx, session.UserID, session.TenantID)
}

func (s *AssistantService) GetConversation(ctx context.Context, session AssistantSession, id string) (AssistantChatResponse, error) {
	if strings.TrimSpace(session.TenantID) == "" {
		return AssistantChatResponse{}, fmt.Errorf("%w: select a tenant", ErrInvalid)
	}
	conv, err := s.store.GetConversation(ctx, id, session.UserID, session.TenantID)
	if err != nil {
		return AssistantChatResponse{}, err
	}
	messages, err := s.store.ListMessages(ctx, conv.ID, assistantHistoryLimit)
	if err != nil {
		return AssistantChatResponse{}, err
	}
	pending, err := s.store.ListPendingActions(ctx, conv.ID, session.UserID)
	if err != nil {
		return AssistantChatResponse{}, err
	}
	return AssistantChatResponse{Conversation: *conv, Messages: messages, Pending: pending, Configured: s.llm != nil && s.llm.Enabled()}, nil
}

func (s *AssistantService) ListMemories(ctx context.Context, session AssistantSession) ([]model.AssistantMemory, error) {
	if strings.TrimSpace(session.TenantID) == "" {
		return nil, fmt.Errorf("%w: select a tenant", ErrInvalid)
	}
	return s.store.ListMemories(ctx, session.UserID, session.TenantID)
}

func (s *AssistantService) CreateMemory(ctx context.Context, session AssistantSession, content, kind string) (*model.AssistantMemory, error) {
	outcome, err := s.runtime.remember(ctx, session, content, kind)
	if err != nil {
		return nil, err
	}
	item, _ := outcome.Result.(*model.AssistantMemory)
	return item, nil
}

func (s *AssistantService) DeleteMemory(ctx context.Context, session AssistantSession, id string) error {
	if strings.TrimSpace(session.TenantID) == "" {
		return fmt.Errorf("%w: select a tenant", ErrInvalid)
	}
	return s.store.DeleteMemory(ctx, id, session.UserID, session.TenantID)
}

func (s *AssistantService) Chat(ctx context.Context, session AssistantSession, req AssistantChatRequest) (AssistantChatResponse, error) {
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		return AssistantChatResponse{}, fmt.Errorf("%w: message is required", ErrInvalid)
	}
	if ContainsSecret(req.Message) {
		return AssistantChatResponse{}, fmt.Errorf("%w: do not paste secrets into the assistant", ErrInvalid)
	}
	if s.llm == nil || !s.llm.Enabled() {
		return AssistantChatResponse{}, fmt.Errorf("%w: assistant model is not configured", ErrInvalid)
	}
	conv, err := s.ensureConversation(ctx, session, req)
	if err != nil {
		return AssistantChatResponse{}, err
	}
	if err := s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "user", Content: req.Message}); err != nil {
		return AssistantChatResponse{}, err
	}

	messages, err := s.buildPrompt(ctx, session, conv)
	if err != nil {
		return AssistantChatResponse{}, err
	}
	tools := s.runtime.Specs()
	var pending []model.AssistantAction
	for round := 0; round < assistantMaxToolRounds; round++ {
		resp, err := s.llm.Chat(ctx, messages, tools)
		if err != nil {
			return AssistantChatResponse{}, err
		}
		if len(resp.ToolCalls) == 0 {
			content := strings.TrimSpace(resp.Content)
			if content == "" {
				content = "我已经查看了当前配置。"
			}
			if err := s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "assistant", Content: content}); err != nil {
				return AssistantChatResponse{}, err
			}
			break
		}
		assistantMsg := llm.Message{Role: "assistant", Content: resp.Content, ToolCalls: resp.ToolCalls}
		messages = append(messages, assistantMsg)
		stopped := false
		for _, call := range resp.ToolCalls {
			name := call.Function.Name
			args := call.Function.Arguments
			if s.runtime.IsWrite(name) {
				if !session.CanWrite {
					toolResult := `{"error":"当前账号不能执行写操作"}`
					messages = append(messages, llm.Message{Role: "tool", ToolCallID: call.ID, Name: name, Content: toolResult})
					_ = s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "tool", Content: toolResult, ToolName: name, ToolCallID: call.ID})
					continue
				}
				preview, err := s.runtime.Preview(ctx, session, name, args)
				if err != nil {
					return AssistantChatResponse{}, err
				}
				previewRaw, _ := json.Marshal(preview)
				action := &model.AssistantAction{
					ConversationID: conv.ID, UserID: session.UserID, TenantID: session.TenantID,
					Environment: session.Environment, ToolName: name, Arguments: json.RawMessage(defaultJSON(args)),
					Preview: previewRaw, Status: "pending",
				}
				if err := s.store.CreateAction(ctx, action); err != nil {
					return AssistantChatResponse{}, err
				}
				pending = append(pending, *action)
				note := fmt.Sprintf("写操作 %s 已生成预览，等待用户确认后才会执行。", name)
				messages = append(messages, llm.Message{Role: "tool", ToolCallID: call.ID, Name: name, Content: note})
				_ = s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "tool", Content: note, ToolName: name, ToolCallID: call.ID})
				stopped = true
				continue
			}
			outcome, err := s.runtime.Execute(ctx, session, name, args)
			payload := encodeToolResult(outcome.Result, err)
			messages = append(messages, llm.Message{Role: "tool", ToolCallID: call.ID, Name: name, Content: payload})
			_ = s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "tool", Content: payload, ToolName: name, ToolCallID: call.ID})
		}
		if stopped {
			summary := "已准备好变更预览。请确认后才会写入。"
			if strings.TrimSpace(resp.Content) != "" {
				summary = strings.TrimSpace(resp.Content) + "\n\n" + summary
			}
			if err := s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "assistant", Content: summary}); err != nil {
				return AssistantChatResponse{}, err
			}
			break
		}
		if round == assistantMaxToolRounds-1 {
			if err := s.store.AddMessage(ctx, &model.AssistantMessage{ConversationID: conv.ID, Role: "assistant", Content: "已完成配置查询。"}); err != nil {
				return AssistantChatResponse{}, err
			}
		}
	}
	_ = s.store.TouchConversation(ctx, conv.ID, conv.Title, "")
	return s.GetConversation(ctx, session, conv.ID)
}

func (s *AssistantService) Confirm(ctx context.Context, session AssistantSession, actionID string) (AssistantConfirmResponse, error) {
	if !session.CanWrite {
		return AssistantConfirmResponse{}, ErrForbidden
	}
	action, err := s.store.GetAction(ctx, actionID, session.UserID)
	if err != nil {
		return AssistantConfirmResponse{}, err
	}
	if action.Status != "pending" {
		return AssistantConfirmResponse{}, fmt.Errorf("%w: action is not pending", ErrInvalid)
	}
	if action.TenantID == "" || session.TenantID == "" || action.TenantID != session.TenantID {
		return AssistantConfirmResponse{}, ErrForbidden
	}
	if action.Environment != "" && session.Environment != "" && action.Environment != session.Environment {
		return AssistantConfirmResponse{}, fmt.Errorf("%w: switch back to %s before confirming this change", ErrInvalid, action.Environment)
	}
	claimed, err := s.store.ClaimAction(ctx, actionID, session.UserID)
	if err != nil {
		return AssistantConfirmResponse{}, fmt.Errorf("%w: action is not pending", ErrInvalid)
	}
	action = claimed
	session.Environment = defaultString(action.Environment, session.Environment)
	outcome, execErr := s.runtime.Execute(ctx, session, action.ToolName, string(action.Arguments))
	if execErr != nil {
		action.Status = "failed"
		action.ErrorText = execErr.Error()
		_ = s.store.UpdateAction(ctx, action)
		return AssistantConfirmResponse{}, execErr
	}
	resultRaw, _ := json.Marshal(redactValue(outcome.Result))
	action.Status = "executed"
	action.Result = resultRaw
	if err := s.store.UpdateAction(ctx, action); err != nil {
		return AssistantConfirmResponse{}, err
	}
	content := fmt.Sprintf("已执行 %s。", action.ToolName)
	msg := model.AssistantMessage{ConversationID: action.ConversationID, Role: "assistant", Content: content, ToolName: action.ToolName}
	if err := s.store.AddMessage(ctx, &msg); err != nil {
		return AssistantConfirmResponse{}, err
	}
	pending, err := s.store.ListPendingActions(ctx, action.ConversationID, session.UserID)
	if err != nil {
		return AssistantConfirmResponse{}, err
	}
	return AssistantConfirmResponse{Action: *action, Message: msg, SecretOnce: outcome.SecretOnce, Pending: pending}, nil
}

func (s *AssistantService) Reject(ctx context.Context, session AssistantSession, actionID string) (AssistantConfirmResponse, error) {
	action, err := s.store.GetAction(ctx, actionID, session.UserID)
	if err != nil {
		return AssistantConfirmResponse{}, err
	}
	if action.TenantID == "" || session.TenantID == "" || action.TenantID != session.TenantID {
		return AssistantConfirmResponse{}, ErrForbidden
	}
	if action.Status != "pending" {
		return AssistantConfirmResponse{}, fmt.Errorf("%w: action is not pending", ErrInvalid)
	}
	action.Status = "rejected"
	if err := s.store.UpdateAction(ctx, action); err != nil {
		return AssistantConfirmResponse{}, err
	}
	msg := model.AssistantMessage{ConversationID: action.ConversationID, Role: "assistant", Content: "已取消这项变更。", ToolName: action.ToolName}
	if err := s.store.AddMessage(ctx, &msg); err != nil {
		return AssistantConfirmResponse{}, err
	}
	pending, err := s.store.ListPendingActions(ctx, action.ConversationID, session.UserID)
	if err != nil {
		return AssistantConfirmResponse{}, err
	}
	return AssistantConfirmResponse{Action: *action, Message: msg, Pending: pending}, nil
}

func (s *AssistantService) ensureConversation(ctx context.Context, session AssistantSession, req AssistantChatRequest) (*model.AssistantConversation, error) {
	if strings.TrimSpace(session.TenantID) == "" {
		return nil, fmt.Errorf("%w: select a tenant", ErrInvalid)
	}
	if req.ConversationID != "" {
		return s.store.GetConversation(ctx, req.ConversationID, session.UserID, session.TenantID)
	}
	title := req.Message
	if len([]rune(title)) > 40 {
		title = string([]rune(title)[:40])
	}
	conv := &model.AssistantConversation{UserID: session.UserID, TenantID: session.TenantID, Title: title}
	if err := s.store.CreateConversation(ctx, conv); err != nil {
		return nil, err
	}
	return conv, nil
}

func (s *AssistantService) buildPrompt(ctx context.Context, session AssistantSession, conv *model.AssistantConversation) ([]llm.Message, error) {
	memories, err := s.store.ListMemories(ctx, session.UserID, session.TenantID)
	if err != nil {
		return nil, err
	}
	history, err := s.store.ListMessages(ctx, conv.ID, assistantHistoryLimit)
	if err != nil {
		return nil, err
	}
	var memoryLines []string
	for _, item := range memories {
		if ContainsSecret(item.Content) {
			continue
		}
		memoryLines = append(memoryLines, "- "+item.Content)
	}
	system := strings.Join([]string{
		"你是 Kong 网关管理平台的配置助手。用中文回答。",
		"先用工具查看真实配置，再回答。不要编造资源。",
		"写操作只会生成预览，必须等用户确认。",
		"只查询和修改当前租户的配置。服务、路由、插件、Upstream、MCP、API、发布和漂移还要限定当前环境。",
		"未选择租户时，先请用户在顶栏选择租户，不要查询其他租户。只读用户只能查询。",
		"dev/staging 保存后立即生效；prod 保存只写期望配置，发布要用 deploy_config。凭证变更立即生效。",
		"不要索要或复述密钥、密码、Token。",
		fmt.Sprintf("当前角色=%s 租户=%s 环境=%s 页面=%s 可写=%t", session.Role, session.TenantID, session.Environment, session.Path, session.CanWrite),
		"长期记忆：",
		strings.Join(memoryLines, "\n"),
	}, "\n")
	out := []llm.Message{{Role: "system", Content: system}}
	if conv.Summary != "" {
		out = append(out, llm.Message{Role: "system", Content: "此前对话摘要：" + conv.Summary})
	}
	for _, item := range history {
		role := item.Role
		if role == "tool" {
			continue
		}
		out = append(out, llm.Message{Role: role, Content: item.Content})
	}
	if len(history) >= assistantHistoryLimit {
		_ = s.store.TouchConversation(ctx, conv.ID, "", summarizeHistory(history))
	}
	return out, nil
}

func summarizeHistory(messages []model.AssistantMessage) string {
	parts := make([]string, 0, 6)
	for _, item := range messages {
		if item.Role != "user" && item.Role != "assistant" {
			continue
		}
		text := item.Content
		if len([]rune(text)) > 80 {
			text = string([]rune(text)[:80])
		}
		parts = append(parts, item.Role+": "+text)
		if len(parts) == 6 {
			break
		}
	}
	return strings.Join(parts, " | ")
}

func encodeToolResult(result any, err error) string {
	if err != nil {
		raw, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(raw)
	}
	raw, marshalErr := json.Marshal(redactValue(result))
	if marshalErr != nil {
		return `{"error":"encode result"}`
	}
	if len(raw) > 12000 {
		return string(raw[:12000])
	}
	return string(raw)
}

func defaultJSON(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "{}"
	}
	return raw
}
