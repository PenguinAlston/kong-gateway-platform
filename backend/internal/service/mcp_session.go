package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const (
	mcpSessionHeader     = "Mcp-Session-Id"
	mcpSessionQuery      = "sessionId"
	mcpSSEHeartbeatEvery = 15 * time.Second
	mcpSessionIdleTTL    = 30 * time.Minute
)

// MCPSessionHeader is the Streamable HTTP session header name.
func MCPSessionHeader() string {
	return mcpSessionHeader
}

// MCPSessionQuery is the legacy SSE session query parameter.
func MCPSessionQuery() string {
	return mcpSessionQuery
}

type mcpSession struct {
	ID        string
	ServerID  string
	CreatedAt time.Time
	LastSeen  time.Time
	closed    chan struct{}
	closeOnce sync.Once
}

func (s *mcpSession) close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		close(s.closed)
	})
}

type mcpSessionStore struct {
	mu       sync.Mutex
	sessions map[string]*mcpSession
	redis    *redis.Client
}

func newMCPSessionStore() *mcpSessionStore {
	return &mcpSessionStore{sessions: map[string]*mcpSession{}}
}

func mcpSessionKey(sessionID string) string {
	return "mcp:session:" + sessionID
}

func (s *mcpSessionStore) create(serverID string) *mcpSession {
	now := time.Now()
	session := &mcpSession{
		ID:        uuid.NewString(),
		ServerID:  serverID,
		CreatedAt: now,
		LastSeen:  now,
		closed:    make(chan struct{}),
	}
	s.mu.Lock()
	s.expireLocked(now)
	s.sessions[session.ID] = session
	s.mu.Unlock()
	if s.redis != nil {
		_ = s.redis.Set(context.Background(), mcpSessionKey(session.ID), serverID, mcpSessionIdleTTL).Err()
	}
	return session
}

func (s *mcpSessionStore) get(serverID, sessionID string) (*mcpSession, bool) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, false
	}
	if s.redis != nil {
		stored, err := s.redis.Get(context.Background(), mcpSessionKey(sessionID)).Result()
		if err != nil || stored != serverID {
			s.mu.Lock()
			if session, ok := s.sessions[sessionID]; ok {
				delete(s.sessions, sessionID)
				session.close()
			}
			s.mu.Unlock()
			return nil, false
		}
		_ = s.redis.Expire(context.Background(), mcpSessionKey(sessionID), mcpSessionIdleTTL).Err()
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(now)
	session, ok := s.sessions[sessionID]
	if !ok || session.ServerID != serverID {
		if s.redis == nil {
			return nil, false
		}
		session = &mcpSession{
			ID:        sessionID,
			ServerID:  serverID,
			CreatedAt: now,
			LastSeen:  now,
			closed:    make(chan struct{}),
		}
		s.sessions[sessionID] = session
	}
	session.LastSeen = now
	return session, true
}

func (s *mcpSessionStore) alive(serverID, sessionID string) bool {
	_, ok := s.get(serverID, sessionID)
	return ok
}

func (s *mcpSessionStore) delete(serverID, sessionID string) bool {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return false
	}
	if s.redis != nil {
		stored, err := s.redis.Get(context.Background(), mcpSessionKey(sessionID)).Result()
		if err != nil || stored != serverID {
			return false
		}
		_ = s.redis.Del(context.Background(), mcpSessionKey(sessionID)).Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok || session.ServerID != serverID {
		return s.redis != nil
	}
	delete(s.sessions, sessionID)
	session.close()
	return true
}

func (s *mcpSessionStore) expireLocked(now time.Time) {
	for id, session := range s.sessions {
		if now.Sub(session.LastSeen) <= mcpSessionIdleTTL {
			continue
		}
		delete(s.sessions, id)
		session.close()
	}
}

func (r *MCPRuntime) sessionsOrInit() *mcpSessionStore {
	if r.sessions == nil {
		r.sessions = newMCPSessionStore()
	}
	return r.sessions
}

// UseRedisSessions stores MCP SSE sessions in Redis so replicas share them.
func (r *MCPRuntime) UseRedisSessions(client *redis.Client) {
	store := r.sessionsOrInit()
	store.redis = client
}

func (r *MCPRuntime) lookupRuntimeServer(ctx context.Context, serverID string) (*model.MCPServer, int, any) {
	server, err := r.mcp.store.GetServer(ctx, serverID)
	if err != nil {
		return nil, http.StatusNotFound, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32004, Message: "mcp server not found"}}
	}
	runtime, err := r.mcp.usesRuntime(ctx, server)
	if err != nil {
		return nil, http.StatusInternalServerError, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32603, Message: "failed to resolve runtime"}}
	}
	if !runtime {
		return nil, http.StatusBadRequest, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32000, Message: "mcp server is not a rest_adapter runtime"}}
	}
	if server.Status != "active" {
		return nil, http.StatusConflict, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32000, Message: "mcp server is not active"}}
	}
	return server, http.StatusOK, nil
}

// PrepareGET validates a Streamable HTTP GET and returns the session that owns the stream.
func (r *MCPRuntime) PrepareGET(ctx context.Context, serverID, sessionID, accept string) (*model.MCPServer, string, int, any) {
	if !MCPSSEEnabled() {
		return nil, "", http.StatusMethodNotAllowed, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32000, Message: mcpRuntimeGETSSEDisabledMessage}}
	}
	if !sseAcceptable(accept) {
		return nil, "", http.StatusNotAcceptable, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32000, Message: "GET requires Accept: text/event-stream"}}
	}
	server, status, payload := r.lookupRuntimeServer(ctx, serverID)
	if server == nil {
		return nil, "", status, payload
	}
	store := r.sessionsOrInit()
	if strings.TrimSpace(sessionID) != "" {
		session, ok := store.get(server.ID, sessionID)
		if !ok {
			return nil, "", http.StatusNotFound, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32004, Message: "mcp session not found"}}
		}
		return server, session.ID, http.StatusOK, nil
	}
	session := store.create(server.ID)
	return server, session.ID, http.StatusOK, nil
}

// StreamGET writes a text/event-stream until the client disconnects or the session ends.
func (r *MCPRuntime) StreamGET(ctx context.Context, w io.Writer, flush func(), server *model.MCPServer, sessionID string) error {
	if w == nil {
		return fmt.Errorf("sse writer is required")
	}
	session, ok := r.sessionsOrInit().get(server.ID, sessionID)
	if !ok {
		return fmt.Errorf("mcp session not found")
	}
	if _, err := io.WriteString(w, "retry: 3000\n: connected\n\n"); err != nil {
		return err
	}
	if server.Transport == mcpTransportSSE {
		endpoint := strings.TrimSpace(server.GatewayPath)
		if endpoint == "" {
			endpoint = "/"
		}
		if _, err := fmt.Fprintf(w, "event: endpoint\ndata: %s?%s=%s\n\n", endpoint, mcpSessionQuery, session.ID); err != nil {
			return err
		}
	}
	if flush != nil {
		flush()
	}
	ticker := time.NewTicker(mcpSSEHeartbeatEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-session.closed:
			return nil
		case <-ticker.C:
			if !r.sessionsOrInit().alive(server.ID, session.ID) {
				return nil
			}
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return err
			}
			if flush != nil {
				flush()
			}
		}
	}
}

// DeleteSession ends a Streamable HTTP session.
func (r *MCPRuntime) DeleteSession(ctx context.Context, serverID, sessionID string) (int, any) {
	if !MCPSSEEnabled() {
		return http.StatusMethodNotAllowed, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32000, Message: "DELETE session teardown is not enabled on this runtime"}}
	}
	server, status, payload := r.lookupRuntimeServer(ctx, serverID)
	if server == nil {
		return status, payload
	}
	if strings.TrimSpace(sessionID) == "" {
		return http.StatusBadRequest, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32600, Message: "Mcp-Session-Id is required"}}
	}
	if !r.sessionsOrInit().delete(server.ID, sessionID) {
		return http.StatusNotFound, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32004, Message: "mcp session not found"}}
	}
	return http.StatusNoContent, nil
}

func (r *MCPRuntime) bindPOSTSession(server *model.MCPServer, method, sessionID string) (string, int, any) {
	if !MCPSSEEnabled() || server == nil {
		return "", 0, nil
	}
	store := r.sessionsOrInit()
	sessionID = strings.TrimSpace(sessionID)
	if sessionID != "" {
		if _, ok := store.get(server.ID, sessionID); !ok {
			return "", http.StatusNotFound, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32004, Message: "mcp session not found"}}
		}
	}
	if method == "initialize" {
		session := store.create(server.ID)
		return session.ID, 0, nil
	}
	return sessionID, 0, nil
}

func sseAcceptable(accept string) bool {
	accept = strings.ToLower(strings.TrimSpace(accept))
	if accept == "" || accept == "*/*" {
		return true
	}
	for _, part := range strings.Split(accept, ",") {
		media := strings.TrimSpace(strings.Split(part, ";")[0])
		if media == "text/event-stream" || media == "*/*" || media == "text/*" {
			return true
		}
	}
	return false
}
