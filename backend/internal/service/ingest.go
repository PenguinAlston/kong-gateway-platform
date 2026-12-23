package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const redactedHeaderValue = "[redacted]"

// RequestLogRetention is the stated retention window for API/MCP request logs.
const RequestLogRetention = "7 days"

var secretHeaderNames = map[string]struct{}{
	"authorization":        {},
	"proxy-authorization":  {},
	"cookie":               {},
	"set-cookie":           {},
	"apikey":               {},
	"x-api-key":            {},
	"x-auth-token":         {},
	"x-mcp-runtime-secret": {},
}

// KongLogEvent is the subset of a Kong http-log payload the platform stores.
type KongLogEvent struct {
	Latencies struct {
		Request int `json:"request"`
	} `json:"latencies"`
	Response struct {
		Status int `json:"status"`
	} `json:"response"`
	Route struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"route"`
	Request struct {
		Method  string          `json:"method"`
		URI     string          `json:"uri"`
		URL     string          `json:"url"`
		Headers json.RawMessage `json:"headers"`
	} `json:"request"`
	ClientIP  string `json:"client_ip"`
	StartedAt int64  `json:"started_at"`
}

type routeLookup interface {
	GetByKongID(ctx context.Context, kongID string) (*model.Route, error)
}

type mcpRouteLookup interface {
	GetServerByKongRouteID(ctx context.Context, kongRouteID string) (*model.MCPServer, error)
}

type restUsageWriter interface {
	Increment(ctx context.Context, tenantID, routeID string, failed bool, latencyMs int64) error
}

type mcpUsageWriter interface {
	IncrementMCP(ctx context.Context, tenantID, serverID string, failed bool, latencyMs int64) error
}

type redisUsageWriter interface {
	Incr(ctx context.Context, tenantID, routeID string) error
}

type requestLogWriter interface {
	Insert(ctx context.Context, entry *model.RequestLog) error
	Page(ctx context.Context, filter model.RequestLogFilter) ([]model.RequestLog, int, error)
	PurgeExpired(ctx context.Context) (int64, error)
}

// IngestService attributes Kong http-log events to REST routes or MCP servers.
type IngestService struct {
	routes routeLookup
	mcp    mcpRouteLookup
	rest   restUsageWriter
	mcpUse mcpUsageWriter
	redis  redisUsageWriter
	logs   requestLogWriter
}

func NewIngestService(routes routeLookup, mcp mcpRouteLookup, rest restUsageWriter, mcpUse mcpUsageWriter, redis redisUsageWriter, logs requestLogWriter) *IngestService {
	return &IngestService{routes: routes, mcp: mcp, rest: rest, mcpUse: mcpUse, redis: redis, logs: logs}
}

// Ingest records usage and a redacted request log for one Kong route event.
// Unknown Kong routes are ignored so foreign traffic does not fail ingest.
func (s *IngestService) Ingest(ctx context.Context, event KongLogEvent) error {
	if strings.TrimSpace(event.Route.ID) == "" {
		return nil
	}
	failed := event.Response.Status >= 500
	latency := int64(event.Latencies.Request)
	rawHeaders := decodeHeaderMap(event.Request.Headers)
	requestID := RequestIDFromHeaders(rawHeaders)
	headers := RedactHeaders(rawHeaders)
	path := event.Request.URI
	if path == "" {
		path = event.Request.URL
	}

	if s.routes != nil {
		route, err := s.routes.GetByKongID(ctx, event.Route.ID)
		if err == nil {
			if err := s.rest.Increment(ctx, route.TenantID, route.ID, failed, latency); err != nil {
				return err
			}
			if s.redis != nil {
				if err := s.redis.Incr(ctx, route.TenantID, route.ID); err != nil {
					return err
				}
			}
			return s.writeLog(ctx, model.RequestLog{
				TenantID:       route.TenantID,
				Kind:           "api",
				RouteID:        route.ID,
				RouteName:      route.Name,
				Method:         event.Request.Method,
				Path:           path,
				Status:         event.Response.Status,
				LatencyMs:      latency,
				ClientIP:       event.ClientIP,
				RequestID:      requestID,
				RequestHeaders: headers,
				CreatedAt:      eventTime(event.StartedAt),
			})
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return err
		}
	}

	if s.mcp == nil {
		return nil
	}
	server, err := s.mcp.GetServerByKongRouteID(ctx, event.Route.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}
	if err := s.mcpUse.IncrementMCP(ctx, server.TenantID, server.ID, failed, latency); err != nil {
		return err
	}
	if s.redis != nil {
		if err := s.redis.Incr(ctx, server.TenantID, server.ID); err != nil {
			return err
		}
	}
	name := server.Name
	if name == "" {
		name = event.Route.Name
	}
	return s.writeLog(ctx, model.RequestLog{
		TenantID:       server.TenantID,
		Kind:           "mcp",
		MCPServerID:    server.ID,
		MCPServerName:  name,
		RouteName:      event.Route.Name,
		Method:         event.Request.Method,
		Path:           path,
		Status:         event.Response.Status,
		LatencyMs:      latency,
		ClientIP:       event.ClientIP,
		RequestID:      requestID,
		RequestHeaders: headers,
		CreatedAt:      eventTime(event.StartedAt),
	})
}

func (s *IngestService) writeLog(ctx context.Context, entry model.RequestLog) error {
	if s.logs == nil {
		return nil
	}
	if err := s.logs.Insert(ctx, &entry); err != nil {
		return err
	}
	if _, err := s.logs.PurgeExpired(ctx); err != nil {
		return err
	}
	return nil
}

// RequestLogService queries retained request logs.
type RequestLogService struct {
	store requestLogWriter
}

func NewRequestLogService(store requestLogWriter) *RequestLogService {
	return &RequestLogService{store: store}
}

func (s *RequestLogService) Page(ctx context.Context, filter model.RequestLogFilter) (model.RequestLogPage, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Kind != "" && filter.Kind != "api" && filter.Kind != "mcp" {
		return model.RequestLogPage{}, fmt.Errorf("%w: kind must be api or mcp", ErrInvalid)
	}
	if filter.RequestID != "" {
		id := SanitizeRequestID(filter.RequestID)
		if id == "" {
			return model.RequestLogPage{}, fmt.Errorf("%w: request_id is invalid", ErrInvalid)
		}
		filter.RequestID = id
	}
	items, total, err := s.store.Page(ctx, filter)
	if err != nil {
		return model.RequestLogPage{}, err
	}
	if items == nil {
		items = []model.RequestLog{}
	}
	return model.RequestLogPage{
		Items:         items,
		Total:         total,
		Limit:         filter.Limit,
		Offset:        filter.Offset,
		RetentionDays: model.RequestLogRetentionDays,
		Retention:     RequestLogRetention,
	}, nil
}

func (s *RequestLogService) PurgeExpired(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	_, err := s.store.PurgeExpired(ctx)
	return err
}

// RedactHeaders copies headers and replaces secret values. Stored logs never
// keep Authorization, API keys, cookies, or runtime secrets.
func RedactHeaders(headers map[string]string) map[string]string {
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		if isSecretHeader(name) {
			out[name] = redactedHeaderValue
			continue
		}
		out[name] = value
	}
	return out
}

func isSecretHeader(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	if _, ok := secretHeaderNames[key]; ok {
		return true
	}
	return strings.Contains(key, "secret") ||
		strings.Contains(key, "token") ||
		strings.Contains(key, "password") ||
		strings.Contains(key, "api-key") ||
		strings.Contains(key, "apikey") ||
		strings.Contains(key, "authorization")
}

func decodeHeaderMap(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	var asString map[string]string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return asString
	}
	var asAny map[string]any
	if err := json.Unmarshal(raw, &asAny); err != nil {
		return out
	}
	for name, value := range asAny {
		switch typed := value.(type) {
		case string:
			out[name] = typed
		case []any:
			parts := make([]string, 0, len(typed))
			for _, item := range typed {
				parts = append(parts, fmt.Sprint(item))
			}
			out[name] = strings.Join(parts, ",")
		default:
			out[name] = fmt.Sprint(typed)
		}
	}
	return out
}

func eventTime(startedAt int64) time.Time {
	if startedAt <= 0 {
		return time.Now().UTC()
	}
	// Kong started_at is milliseconds since epoch.
	if startedAt > 1e12 {
		return time.UnixMilli(startedAt).UTC()
	}
	return time.Unix(startedAt, 0).UTC()
}
