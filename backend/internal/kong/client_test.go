package kong

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRetriesIdempotentThenSucceeds(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if hits.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"message":"busy"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	client.backoff = 10 * time.Millisecond
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", hits.Load())
	}
}

func TestClientDoesNotRetryPost(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"message":"busy"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	client.backoff = 10 * time.Millisecond
	_, err := client.CreateService(context.Background(), Service{Name: "demo", Host: "example.com"})
	if err == nil {
		t.Fatal("expected create failure")
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}
}

func TestClientDoesNotRetryClientError(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	_, err := client.CreateService(context.Background(), Service{Name: "demo"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want APIError", err)
	}
	if apiErr.Status != http.StatusBadRequest {
		t.Fatalf("status = %d", apiErr.Status)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}
}

func TestClientStatusAndDelete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status":
			_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
		case "/services/svc-1":
			if r.Method != http.MethodDelete {
				t.Errorf("method = %s", r.Method)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("healthy: %v", err)
	}
	if err := client.DeleteService(context.Background(), "svc-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestClientSendsAdminAuthHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("authorization = %q", got)
		}
		if got := r.Header.Get("X-Admin-Key"); got != "secret-key" {
			t.Errorf("api key header = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
	}))
	defer srv.Close()

	client := NewAuthenticatedClient(srv.URL, Auth{
		Token:        "secret-token",
		APIKey:       "secret-key",
		APIKeyHeader: "X-Admin-Key",
	})
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("healthy: %v", err)
	}
}

func TestClientSendsBasicAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "kong" || pass != "admin-pass" {
			t.Errorf("basic auth = %s %s %v", user, pass, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
	}))
	defer srv.Close()

	client := NewAuthenticatedClient(srv.URL, Auth{Username: "kong", Password: "admin-pass"})
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("healthy: %v", err)
	}
}

func TestClientRedactsCredentialsFromErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad token secret-token and key secret-key"}`))
	}))
	defer srv.Close()

	client := NewAuthenticatedClient(srv.URL, Auth{Token: "secret-token", APIKey: "secret-key"})
	_, err := client.Status(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("credential leaked in error: %v", err)
	}
	if !strings.Contains(err.Error(), "[redacted]") {
		t.Fatalf("error = %v, want redacted marker", err)
	}
}

func TestClientConfigureSwitchesAdminURL(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cluster-token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"database":{"reachable":true}}`))
	}))
	defer second.Close()

	client := NewClient(first.URL)
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("first healthy: %v", err)
	}
	client.Configure(second.URL, Auth{Token: "cluster-token"})
	if err := client.Healthy(context.Background()); err != nil {
		t.Fatalf("second healthy: %v", err)
	}
	url, auth := client.Endpoint()
	if url != second.URL || auth.Token != "cluster-token" {
		t.Fatalf("endpoint url=%s auth=%+v", url, auth)
	}
}

func TestClientListServicesFollowsPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/services" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("offset") == "page-2" {
			_, _ = w.Write([]byte(`{"data":[{"id":"svc-2","name":"two"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"svc-1","name":"one"}],"next":"/services?offset=page-2"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	list, err := client.ListServices(context.Background())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].ID != "svc-1" || list[1].ID != "svc-2" {
		t.Fatalf("list = %+v", list)
	}
}

func TestClientCreateConsumerACL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/consumers/consumer-1/acls" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"acl-1","group":"t1--acl--mobile"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	created, err := client.CreateConsumerACL(context.Background(), "consumer-1", "t1--acl--mobile")
	if err != nil {
		t.Fatalf("create acl: %v", err)
	}
	if created.ID != "acl-1" || created.Group != "t1--acl--mobile" {
		t.Fatalf("acl = %+v", created)
	}
}

func TestClientCreatesUpstreamAndTarget(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/upstreams":
			_, _ = w.Write([]byte(`{"id":"up-1","name":"orders"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/upstreams/up-1/targets":
			_, _ = w.Write([]byte(`{"id":"tg-1","target":"10.0.0.8:8080","weight":100}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	upstream, err := client.CreateUpstream(context.Background(), Upstream{Name: "orders"})
	if err != nil {
		t.Fatalf("create upstream: %v", err)
	}
	if upstream.ID != "up-1" {
		t.Fatalf("upstream = %+v", upstream)
	}
	target, err := client.CreateTarget(context.Background(), upstream.ID, Target{Target: "10.0.0.8:8080", Weight: 100})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	if target.ID != "tg-1" || target.Target != "10.0.0.8:8080" {
		t.Fatalf("target = %+v", target)
	}
}

func TestClientDeleteTreatsNotFoundAsSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	if err := client.DeleteService(context.Background(), "missing"); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
