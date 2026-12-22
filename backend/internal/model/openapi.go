package model

// OpenAPIRoutePlan is one path of a Swagger / OpenAPI document mapped onto a route.
type OpenAPIRoutePlan struct {
	Name            string   `json:"name"`
	Methods         []string `json:"methods"`
	SourcePath      string   `json:"source_path"`
	Paths           []string `json:"paths"`
	Regex           bool     `json:"regex"`
	Status          string   `json:"status"` // create | update | unchanged
	ExistingService string   `json:"existing_service,omitempty"`

	// ExistingID identifies the route an update replaces. It is internal to the
	// import and is resolved again from the catalog on every call.
	ExistingID string `json:"-"`
}

// OpenAPIWarning explains a path the import skipped or a path that now overlaps
// another route. The console renders the text from Code.
type OpenAPIWarning struct {
	Code  string `json:"code"` // path_ref | no_operations | path_overlap
	Path  string `json:"path"`
	Route string `json:"route,omitempty"`
}

// OpenAPIImportPlan previews an OpenAPI import without writing anything.
type OpenAPIImportPlan struct {
	Title         string             `json:"title"`
	Version       string             `json:"version"`
	SpecType      string             `json:"spec_type"` // swagger | openapi
	BasePath      string             `json:"base_path"`
	UpstreamHint  string             `json:"upstream_hint,omitempty"`
	ServiceID     string             `json:"service_id"`
	ServiceName   string             `json:"service_name"`
	Environment   string             `json:"environment"`
	Routes        []OpenAPIRoutePlan `json:"routes"`
	Creates       int                `json:"creates"`
	Updates       int                `json:"updates"`
	Unchanged     int                `json:"unchanged"`
	Warnings      []OpenAPIWarning   `json:"warnings"`
	QuotaLimit    int                `json:"quota_limit"`
	QuotaUsed     int                `json:"quota_used"`
	QuotaExceeded bool               `json:"quota_exceeded"`
}

// OpenAPIImportResult summarises an applied OpenAPI import.
type OpenAPIImportResult struct {
	Creates int      `json:"creates"`
	Updates int      `json:"updates"`
	Skipped int      `json:"skipped"`
	Routes  []string `json:"routes"`
}
