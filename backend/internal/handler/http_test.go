package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestWriteErrorMapsStatuses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "not found", err: repository.ErrNotFound, status: http.StatusNotFound, code: "not_found"},
		{name: "forbidden", err: service.ErrForbidden, status: http.StatusForbidden, code: "forbidden"},
		{name: "invalid", err: service.ErrInvalid, status: http.StatusBadRequest, code: "invalid"},
		{name: "kong", err: &kong.APIError{Status: 500, Body: "secret-token"}, status: http.StatusBadGateway, code: "kong_error"},
		{name: "internal", err: errors.New("database exploded"), status: http.StatusInternalServerError, code: "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			writeError(c, tt.err)
			if rec.Code != tt.status {
				t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["code"] != tt.code || body["error"] == "" {
				t.Fatalf("body = %#v", body)
			}
			if tt.code == "internal" && body["error"] != "internal error" {
				t.Fatalf("internal leak: %s", body["error"])
			}
			if tt.code == "kong_error" && body["error"] == "secret-token" {
				t.Fatal("kong body leaked")
			}
		})
	}
}
