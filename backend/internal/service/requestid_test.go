package service

import (
	"context"
	"testing"
)

func TestSanitizeRequestID(t *testing.T) {
	if SanitizeRequestID("req_123.ok") != "req_123.ok" {
		t.Fatal("expected valid id to pass")
	}
	if SanitizeRequestID("bad id") != "" {
		t.Fatal("expected unsafe id to be dropped")
	}
}

func TestRequestIDFromHeadersPrefersValidatedRequestID(t *testing.T) {
	got := RequestIDFromHeaders(map[string]string{
		"x-kong-request-id": "kong-1",
		"X-Request-ID":      "trace-9",
	})
	if got != "trace-9" {
		t.Fatalf("request id = %q", got)
	}
	got = RequestIDFromHeaders(map[string]string{"X-Kong-Request-Id": "kong-2"})
	if got != "kong-2" {
		t.Fatalf("kong fallback = %q", got)
	}
	got = RequestIDFromHeaders(map[string]string{"X-Request-ID": "bad id"})
	if got != "" {
		t.Fatalf("unsafe header kept: %q", got)
	}
}

func TestResolveRequestIDUsesContextWhenHeaderInvalid(t *testing.T) {
	ctx := WithRequestID(context.Background(), "console-1")
	_, id := ResolveRequestID(ctx, "bad id")
	if id != "console-1" {
		t.Fatalf("id = %q", id)
	}
}
