package service

import (
	"context"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/llm"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type fakeLLM struct {
	enabled bool
	replies []llm.ChatResponse
	calls   int
}

func (f *fakeLLM) Enabled() bool { return f.enabled }

func (f *fakeLLM) Chat(_ context.Context, _ []llm.Message, _ []llm.Tool) (llm.ChatResponse, error) {
	if f.calls >= len(f.replies) {
		return llm.ChatResponse{Content: "done"}, nil
	}
	resp := f.replies[f.calls]
	f.calls++
	return resp, nil
}

func TestAssistantChatRequiresConfiguredModel(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{}, &AssistantRuntime{Store: store})
	_, err := svc.Chat(context.Background(), AssistantSession{UserID: "u1", Role: "tenant_admin", TenantID: "t1", CanWrite: true}, AssistantChatRequest{Message: "列出服务"})
	if err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("err = %v", err)
	}
}

func TestAssistantWriteCreatesPendingAction(t *testing.T) {
	store := NewMemoryAssistantStore()
	client := &fakeLLM{enabled: true, replies: []llm.ChatResponse{{
		ToolCalls: []llm.ToolCall{{
			ID: "call_1", Type: "function",
			Function: llm.FunctionCall{Name: "create_service", Arguments: `{"name":"billing","host":"billing.internal"}`},
		}},
	}}}
	svc := NewAssistantService(store, client, &AssistantRuntime{Store: store})
	session := AssistantSession{UserID: "u1", Role: "tenant_admin", TenantID: "t1", Environment: "dev", CanWrite: true}
	got, err := svc.Chat(context.Background(), session, AssistantChatRequest{Message: "创建一个 billing 服务", Environment: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pending) != 1 || got.Pending[0].ToolName != "create_service" {
		t.Fatalf("pending = %#v", got.Pending)
	}
	if got.Pending[0].Status != "pending" {
		t.Fatalf("status = %s", got.Pending[0].Status)
	}
}

func TestAssistantRejectsSecretMemory(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{enabled: true}, &AssistantRuntime{Store: store})
	_, err := svc.CreateMemory(context.Background(), AssistantSession{UserID: "u1", TenantID: "t1"}, "api_key=abcd", "preference")
	if err == nil {
		t.Fatal("expected secret memory to be rejected")
	}
}

func TestAssistantReadOnlyCannotConfirm(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{enabled: true}, &AssistantRuntime{Store: store})
	action := &model.AssistantAction{ID: "a1", ConversationID: "c1", UserID: "u1", TenantID: "t1", ToolName: "create_service", Status: "pending"}
	if err := store.CreateAction(context.Background(), action); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Confirm(context.Background(), AssistantSession{UserID: "u1", Role: "tenant_user", TenantID: "t1", CanWrite: false}, "a1")
	if err != ErrForbidden {
		t.Fatalf("err = %v", err)
	}
}

func TestAssistantConfirmRequiresPreviewEnvironment(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{enabled: true}, &AssistantRuntime{Store: store})
	action := &model.AssistantAction{ID: "a1", ConversationID: "c1", UserID: "u1", TenantID: "t1", Environment: "prod", ToolName: "create_service", Status: "pending"}
	if err := store.CreateAction(context.Background(), action); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Confirm(context.Background(), AssistantSession{UserID: "u1", Role: "tenant_admin", TenantID: "t1", Environment: "dev", CanWrite: true}, "a1")
	if err == nil || !strings.Contains(err.Error(), "prod") {
		t.Fatalf("err = %v", err)
	}
}

func TestAssistantQueriesRequireCurrentTenant(t *testing.T) {
	runtime := &AssistantRuntime{}
	_, err := runtime.Execute(context.Background(), AssistantSession{UserID: "u1", Role: "platform_admin", Environment: "dev"}, "list_services", "{}")
	if err == nil || !strings.Contains(err.Error(), "select a tenant") {
		t.Fatalf("err = %v", err)
	}
	_, err = runtime.Execute(context.Background(), AssistantSession{UserID: "u1", Role: "platform_admin", Environment: "dev"}, "get_service", `{"id":"svc-1"}`)
	if err == nil || !strings.Contains(err.Error(), "select a tenant") {
		t.Fatalf("get err = %v", err)
	}
	if runtime.IsWrite("list_services") || runtime.IsWrite("search_config") {
		t.Fatal("query tools should stay read-only")
	}
}

func TestAssistantConversationStaysInCurrentTenant(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{enabled: true}, &AssistantRuntime{Store: store})
	conv := &model.AssistantConversation{ID: "c1", UserID: "u1", TenantID: "t1", Title: "billing"}
	if err := store.CreateConversation(context.Background(), conv); err != nil {
		t.Fatal(err)
	}
	_, err := svc.GetConversation(context.Background(), AssistantSession{UserID: "u1", TenantID: "t2"}, "c1")
	if err == nil {
		t.Fatal("expected other tenant conversation to be hidden")
	}
	list, err := svc.ListConversations(context.Background(), AssistantSession{UserID: "u1", TenantID: "t2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("list = %#v", list)
	}
}

func TestAssistantConfirmClaimsPendingActionOnce(t *testing.T) {
	store := NewMemoryAssistantStore()
	svc := NewAssistantService(store, &fakeLLM{enabled: true}, &AssistantRuntime{Store: store})
	action := &model.AssistantAction{ID: "a1", ConversationID: "c1", UserID: "u1", TenantID: "t1", Environment: "dev", ToolName: "create_service", Status: "pending"}
	if err := store.CreateAction(context.Background(), action); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimAction(context.Background(), "a1", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != "executing" {
		t.Fatalf("status = %s", claimed.Status)
	}
	if _, err := store.ClaimAction(context.Background(), "a1", "u1"); err == nil {
		t.Fatal("expected second claim to fail")
	}
	session := AssistantSession{UserID: "u1", Role: "tenant_admin", TenantID: "t1", Environment: "dev", CanWrite: true}
	_, err = svc.Confirm(context.Background(), session, "a1")
	if err == nil || !strings.Contains(err.Error(), "not pending") {
		t.Fatalf("second confirm err = %v", err)
	}
}

func TestContainsSecret(t *testing.T) {
	if !ContainsSecret("token: abc") {
		t.Fatal("expected secret detection")
	}
	if ContainsSecret("billing service on port 8080") {
		t.Fatal("plain config should not look like a secret")
	}
}
