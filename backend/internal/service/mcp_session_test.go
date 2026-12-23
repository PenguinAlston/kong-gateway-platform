package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestMCPRuntimeGETDisabledAndEnabled(t *testing.T) {
	SetMCPSSEEnabled(false)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })

	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}

	_, _, status, payload := runtime.PrepareGET(context.Background(), server.ID, "", "text/event-stream")
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("disabled GET status = %d payload %#v", status, payload)
	}
	delStatus, _ := runtime.DeleteSession(context.Background(), server.ID, "missing")
	if delStatus != http.StatusMethodNotAllowed {
		t.Fatalf("disabled DELETE status = %d", delStatus)
	}

	SetMCPSSEEnabled(true)
	gotServer, sessionID, status, payload := runtime.PrepareGET(context.Background(), server.ID, "", "text/event-stream")
	if status != http.StatusOK || sessionID == "" || gotServer == nil {
		t.Fatalf("enabled GET status = %d session %s payload %#v", status, sessionID, payload)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader, writer := io.Pipe()
	var streamErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer writer.Close()
		streamErr = runtime.StreamGET(ctx, writer, nil, gotServer, sessionID)
	}()

	buf := make([]byte, 128)
	n, err := reader.Read(buf)
	if err != nil && err != io.EOF {
		t.Fatalf("read stream: %v", err)
	}
	if !strings.Contains(string(buf[:n]), ": connected") {
		t.Fatalf("stream body = %q", buf[:n])
	}
	cancel()
	_ = reader.Close()
	wg.Wait()
	if streamErr != nil {
		t.Fatalf("stream err = %v", streamErr)
	}

	delStatus, payload = runtime.DeleteSession(context.Background(), server.ID, sessionID)
	if delStatus != http.StatusNoContent {
		t.Fatalf("DELETE status = %d payload %#v", delStatus, payload)
	}
	delStatus, _ = runtime.DeleteSession(context.Background(), server.ID, sessionID)
	if delStatus != http.StatusNotFound {
		t.Fatalf("second DELETE status = %d", delStatus)
	}
}

func TestMCPRuntimeInitializeIssuesSessionWhenSSEEnabled(t *testing.T) {
	SetMCPSSEEnabled(true)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })

	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders-sse", Mode: "rest_adapter", Transport: "sse"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}

	status, _, sessionID := runtime.HandleRPC(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`), MCPCallCredentials{}, "")
	if status != http.StatusOK || sessionID == "" {
		t.Fatalf("initialize status = %d session %s", status, sessionID)
	}
	status, _, reused := runtime.HandleRPC(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":2,"method":"ping"}`), MCPCallCredentials{}, sessionID)
	if status != http.StatusOK || reused != sessionID {
		t.Fatalf("ping status = %d session %s", status, reused)
	}
	status, payload, _ := runtime.HandleRPC(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":3,"method":"ping"}`), MCPCallCredentials{}, "missing-session")
	if status != http.StatusNotFound {
		t.Fatalf("unknown session status = %d payload %#v", status, payload)
	}

	gotServer, gotSession, status, _ := runtime.PrepareGET(context.Background(), server.ID, sessionID, "text/event-stream")
	if status != http.StatusOK || gotSession != sessionID {
		t.Fatalf("prepare GET status = %d session %s", status, gotSession)
	}
	var body bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := runtime.StreamGET(ctx, &body, nil, gotServer, gotSession); err != nil {
		t.Fatalf("stream: %v", err)
	}
	if !strings.Contains(body.String(), "event: endpoint") || !strings.Contains(body.String(), server.GatewayPath) {
		t.Fatalf("sse transport stream = %q", body.String())
	}
}

func TestMCPRuntimeGETRejectsUnsupportedAccept(t *testing.T) {
	SetMCPSSEEnabled(true)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders-accept", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}
	_, _, status, _ := runtime.PrepareGET(context.Background(), server.ID, "", "application/json")
	if status != http.StatusNotAcceptable {
		t.Fatalf("status = %d", status)
	}
}
