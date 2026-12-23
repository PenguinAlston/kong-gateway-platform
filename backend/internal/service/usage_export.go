package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// UsageExportStore reads persisted usage_stats and mcp_usage_stats rows.
type UsageExportStore interface {
	ExportREST(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error)
	ExportMCP(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error)
}

// UsageExport is a downloadable usage document.
type UsageExport struct {
	Filename string `json:"filename"`
	Format   string `json:"format"`
	Content  string `json:"content"`
}

// UsageExportService builds tenant usage CSV files for billing.
type UsageExportService struct {
	store UsageExportStore
}

func NewUsageExportService(store UsageExportStore) *UsageExportService {
	return &UsageExportService{store: store}
}

func (s *UsageExportService) ExportCSV(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) (*UsageExport, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("%w: usage store is required", ErrInvalid)
	}
	if !allTenants {
		if err := requireTenantID(tenantID); err != nil {
			return nil, err
		}
	}
	if from.IsZero() || to.IsZero() {
		return nil, fmt.Errorf("%w: from and to dates are required", ErrInvalid)
	}
	if to.Before(from) {
		return nil, fmt.Errorf("%w: to must be on or after from", ErrInvalid)
	}
	rest, err := s.store.ExportREST(ctx, tenantID, allTenants, from, to)
	if err != nil {
		return nil, err
	}
	mcp, err := s.store.ExportMCP(ctx, tenantID, allTenants, from, to)
	if err != nil {
		return nil, err
	}
	rows := append(rest, mcp...)
	content, err := formatUsageCSV(rows)
	if err != nil {
		return nil, err
	}
	name := "usage"
	if tenantID != "" {
		name = "usage-" + tenantID
	}
	return &UsageExport{
		Filename: fmt.Sprintf("%s-%s-%s.csv", name, from.Format("2006-01-02"), to.Format("2006-01-02")),
		Format:   "csv",
		Content:  content,
	}, nil
}

func formatUsageCSV(rows []model.UsageExportRow) (string, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{
		"kind", "tenant_id", "date", "resource_id", "resource_name",
		"request_count", "error_count", "total_latency_ms", "avg_latency_ms",
	}); err != nil {
		return "", err
	}
	for _, row := range rows {
		avg := int64(0)
		if row.RequestCount > 0 {
			avg = row.TotalLatencyMs / row.RequestCount
		}
		if err := writer.Write([]string{
			row.Kind,
			row.TenantID,
			row.Date,
			row.ResourceID,
			row.ResourceName,
			strconv.FormatInt(row.RequestCount, 10),
			strconv.FormatInt(row.ErrorCount, 10),
			strconv.FormatInt(row.TotalLatencyMs, 10),
			strconv.FormatInt(avg, 10),
		}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// ParseUsageDate accepts YYYY-MM-DD.
func ParseUsageDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("%w: date is required", ErrInvalid)
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: date must be YYYY-MM-DD", ErrInvalid)
	}
	return parsed, nil
}
