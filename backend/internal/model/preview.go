package model

// FieldChange is one changed field inside a before/after object.
type FieldChange struct {
	Field  string `json:"field"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

// ResourceChange describes one service, route, plugin, MCP resource, or upstream in a preview.
type ResourceChange struct {
	Kind   string        `json:"kind"`
	Name   string        `json:"name"`
	Action string        `json:"action"`
	Fields []FieldChange `json:"fields,omitempty"`
	Reason string        `json:"reason,omitempty"`
}

// PreviewDiff is a read-only plan for snapshot, rollback, or environment sync.
type PreviewDiff struct {
	Added             []ResourceChange `json:"added"`
	Updated           []ResourceChange `json:"updated"`
	Deleted           []ResourceChange `json:"deleted"`
	Skipped           []ResourceChange `json:"skipped"`
	Plugins           []ResourceChange `json:"plugins"`
	UpstreamOverrides []ResourceChange `json:"upstream_overrides"`
}

// FieldError is one validation problem on a catalog or revision resource.
type FieldError struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidateResult is the read-only check of live config or a stored revision.
type ValidateResult struct {
	Valid       bool         `json:"valid"`
	Environment string       `json:"environment"`
	VersionID   string       `json:"version_id,omitempty"`
	Errors      []FieldError `json:"errors"`
}

// UpstreamOverride replaces the host and/or port copied onto one target service.
type UpstreamOverride struct {
	Service string `json:"service"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
}

// DeckPlan is the result of a decK import dry-run.
type DeckPlan struct {
	Valid     bool             `json:"valid"`
	Creates   []ResourceChange `json:"creates"`
	Updates   []ResourceChange `json:"updates"`
	Conflicts []ResourceChange `json:"conflicts"`
}

// DeleteImpact counts child records removed with a service.
type DeleteImpact struct {
	ServiceID   string `json:"service_id"`
	ServiceName string `json:"service_name"`
	RouteCount  int    `json:"route_count"`
	PluginCount int    `json:"plugin_count"`
}

// AuditPage is a paginated audit query.
type AuditPage struct {
	Items  []AuditLog `json:"items"`
	Total  int        `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
}

// AuditExport is a downloadable audit document returned as JSON.
type AuditExport struct {
	Format   string `json:"format"`
	Filename string `json:"filename"`
	Content  string `json:"content"`
}
