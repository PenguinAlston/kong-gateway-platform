package kong

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientCapsResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true},"pad":"` + strings.Repeat("a", maxKongResponseBytes) + `"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	if _, err := client.Status(context.Background()); err == nil {
		t.Fatal("expected oversized body to fail")
	}
}
