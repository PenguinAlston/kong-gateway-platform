package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestChatParsesToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("authorization = %s", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{
					"role":    "assistant",
					"content": "",
					"tool_calls": []map[string]any{{
						"id":   "call_1",
						"type": "function",
						"function": map[string]any{
							"name":      "list_services",
							"arguments": `{"environment":"dev"}`,
						},
					}},
				},
			}},
		})
	}))
	defer server.Close()

	client := NewClient(server.URL, "test-key", "demo-model", 5*time.Second)
	got, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "list"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != "list_services" {
		t.Fatalf("tool calls = %#v", got.ToolCalls)
	}
}

func TestEnabledRequiresKeyAndModel(t *testing.T) {
	if NewClient("https://example", "", "m", time.Second).Enabled() {
		t.Fatal("empty key should disable client")
	}
	if !NewClient("https://example", "k", "m", time.Second).Enabled() {
		t.Fatal("configured client should be enabled")
	}
}
