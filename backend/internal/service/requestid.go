package service

import (
	"context"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const maxRequestIDLen = 128

type requestIDKey struct{}

// SanitizeRequestID keeps a short, safe correlation id. Unsafe values are dropped.
func SanitizeRequestID(raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > maxRequestIDLen {
		return ""
	}
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			continue
		}
		return ""
	}
	return id
}

// WithRequestID stores a validated correlation id on the context.
func WithRequestID(ctx context.Context, id string) context.Context {
	id = SanitizeRequestID(id)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFrom returns the correlation id already stored on the context.
func RequestIDFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return SanitizeRequestID(id)
}

// EnsureRequestID returns the context id, or a new UUID when none is present.
func EnsureRequestID(ctx context.Context) (context.Context, string) {
	if id := RequestIDFrom(ctx); id != "" {
		return ctx, id
	}
	id := uuid.NewString()
	return WithRequestID(ctx, id), id
}

// ResolveRequestID prefers a caller-supplied header, then the context id, then a UUID.
func ResolveRequestID(ctx context.Context, supplied string) (context.Context, string) {
	if id := SanitizeRequestID(supplied); id != "" {
		return WithRequestID(ctx, id), id
	}
	return EnsureRequestID(ctx)
}

func headerValueFold(headers map[string]string, names ...string) string {
	if len(headers) == 0 {
		return ""
	}
	want := make(map[string]struct{}, len(names))
	for _, name := range names {
		want[strings.ToLower(name)] = struct{}{}
	}
	for key, value := range headers {
		if _, ok := want[strings.ToLower(strings.TrimSpace(key))]; ok {
			if id := SanitizeRequestID(value); id != "" {
				return id
			}
		}
	}
	return ""
}

// RequestIDFromHeaders reads X-Request-ID, then Kong's X-Kong-Request-Id.
func RequestIDFromHeaders(headers map[string]string) string {
	if id := headerValueFold(headers, "X-Request-ID"); id != "" {
		return id
	}
	return headerValueFold(headers, "X-Kong-Request-Id")
}
