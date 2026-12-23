package service

import (
	"fmt"
	"strings"
	"sync/atomic"
)

var mcpSSEEnabled atomic.Bool

// SetMCPSSEEnabled records whether the built-in runtime implements GET SSE and DELETE sessions.
func SetMCPSSEEnabled(enabled bool) {
	mcpSSEEnabled.Store(enabled)
}

// MCPSSEEnabled reports the process-wide optional SSE switch.
func MCPSSEEnabled() bool {
	return mcpSSEEnabled.Load()
}

const (
	mcpTransportStreamableHTTP = "streamable_http"
	mcpTransportSSE            = "sse"

	mcpCapabilitySupported          = "supported"
	mcpCapabilityUnsupported        = "unsupported"
	mcpCapabilityDependsOnUpstream  = "depends_on_upstream"
	mcpRuntimeGETSSEDisabledMessage = "GET SSE stream is not enabled on this runtime; send JSON-RPC with POST"
)

// MCPCapability describes one protocol feature for a given MCP mode.
type MCPCapability struct {
	Status    string `json:"status"`
	Supported bool   `json:"supported"`
	Probed    bool   `json:"probed"`
	Detail    string `json:"detail"`
}

// MCPModeCapabilities is the protocol matrix for proxy or rest_adapter.
type MCPModeCapabilities struct {
	Mode              string        `json:"mode"`
	AllowedTransports []string      `json:"allowed_transports"`
	StreamableHTTP    MCPCapability `json:"streamable_http"`
	SSE               MCPCapability `json:"sse"`
	JSONRPCPost       MCPCapability `json:"jsonrpc_post"`
	Initialize        MCPCapability `json:"initialize"`
	Tools             MCPCapability `json:"tools"`
	Resources         MCPCapability `json:"resources"`
	Prompts           MCPCapability `json:"prompts"`
}

// MCPCapabilityMatrix is the server-side source of truth for MCP protocol claims.
type MCPCapabilityMatrix struct {
	Runtime    string                         `json:"runtime"`
	SSEEnabled bool                           `json:"sse_enabled"`
	Modes      map[string]MCPModeCapabilities `json:"modes"`
}

func supportedCapability(detail string) MCPCapability {
	return MCPCapability{Status: mcpCapabilitySupported, Supported: true, Probed: true, Detail: detail}
}

func unsupportedCapability(detail string) MCPCapability {
	return MCPCapability{Status: mcpCapabilityUnsupported, Supported: false, Probed: true, Detail: detail}
}

func upstreamCapability(detail string) MCPCapability {
	return MCPCapability{Status: mcpCapabilityDependsOnUpstream, Supported: false, Probed: false, Detail: detail}
}

// MCPCapabilities reports what the current runtime actually implements.
// Save validation and the console both read this matrix.
func MCPCapabilities() MCPCapabilityMatrix {
	enabled := MCPSSEEnabled()
	restAdapter := MCPModeCapabilities{
		Mode:              mcpModeRestAdapter,
		AllowedTransports: []string{mcpTransportStreamableHTTP},
		StreamableHTTP: supportedCapability(
			"POST JSON-RPC is supported. GET on the built-in runtime returns 405 because SSE is not enabled. DELETE session teardown is not registered.",
		),
		SSE: unsupportedCapability(mcpRuntimeGETSSEDisabledMessage),
		JSONRPCPost: supportedCapability(
			"Clients send JSON-RPC with POST /mcp/runtime/:server_id through Kong.",
		),
		Initialize: supportedCapability(
			"initialize is implemented and advertises tools, resources, and prompts.",
		),
		Tools: supportedCapability(
			"tools/list and tools/call are implemented by the rest_adapter runtime.",
		),
		Resources: supportedCapability(
			"resources/list, resources/read, and resources/templates/list are implemented by the rest_adapter runtime.",
		),
		Prompts: supportedCapability(
			"prompts/list and prompts/get are implemented by the rest_adapter runtime.",
		),
	}
	proxySSE := upstreamCapability(
		"Kong forwards GET to the upstream MCP URL. The platform runtime does not implement SSE and does not probe the upstream. Saving transport=sse stores a client hint only.",
	)
	if enabled {
		restAdapter.AllowedTransports = []string{mcpTransportStreamableHTTP, mcpTransportSSE}
		restAdapter.StreamableHTTP = supportedCapability(
			"POST JSON-RPC is supported. GET opens an SSE stream and DELETE ends the session. Kong still authenticates the caller and injects the runtime secret.",
		)
		restAdapter.SSE = supportedCapability(
			"GET /mcp/runtime/:server_id opens a text/event-stream. DELETE ends the session. Direct runtime access without the Kong-injected secret is rejected.",
		)
		proxySSE = upstreamCapability(
			"Single-upstream proxy still forwards GET to the upstream. Aggregated proxy servers use the platform runtime GET stream when MCP_SSE_ENABLED is on. The platform does not probe the upstream.",
		)
	}
	return MCPCapabilityMatrix{
		Runtime:    "mcp-gateway",
		SSEEnabled: enabled,
		Modes: map[string]MCPModeCapabilities{
			mcpModeRestAdapter: restAdapter,
			mcpModeProxy: {
				Mode:              mcpModeProxy,
				AllowedTransports: []string{mcpTransportStreamableHTTP, mcpTransportSSE},
				StreamableHTTP: upstreamCapability(
					"Kong forwards GET, POST, and DELETE to the upstream MCP URL. The platform does not implement Streamable HTTP and does not probe the upstream.",
				),
				SSE: proxySSE,
				JSONRPCPost: upstreamCapability(
					"Kong forwards POST to the upstream MCP URL. Protocol success depends on the upstream and is not probed.",
				),
				Initialize: upstreamCapability(
					"initialize is handled by the upstream MCP server. The platform does not probe it.",
				),
				Tools: upstreamCapability(
					"tools/list and tools/call depend on the upstream MCP server. The platform does not probe them.",
				),
				Resources: upstreamCapability(
					"resources/* depend on the upstream MCP server. The platform does not probe them.",
				),
				Prompts: upstreamCapability(
					"prompts/* depend on the upstream MCP server. The platform does not probe them.",
				),
			},
		},
	}
}

func mcpModeCapabilities(mode string) (MCPModeCapabilities, error) {
	mode = strings.TrimSpace(mode)
	caps, ok := MCPCapabilities().Modes[mode]
	if !ok {
		return MCPModeCapabilities{}, fmt.Errorf("%w: mode must be proxy or rest_adapter", ErrInvalid)
	}
	return caps, nil
}

func mcpTransportAllowed(modeCaps MCPModeCapabilities, transport string) bool {
	for _, allowed := range modeCaps.AllowedTransports {
		if allowed == transport {
			return true
		}
	}
	return false
}

// ValidateMCPTransport rejects transports the selected mode cannot honor.
func ValidateMCPTransport(mode, transport string) error {
	modeCaps, err := mcpModeCapabilities(mode)
	if err != nil {
		return err
	}
	transport = strings.TrimSpace(transport)
	if transport == "" {
		transport = mcpTransportStreamableHTTP
	}
	if transport != mcpTransportStreamableHTTP && transport != mcpTransportSSE {
		return fmt.Errorf("%w: transport must be streamable_http or sse", ErrInvalid)
	}
	if mcpTransportAllowed(modeCaps, transport) {
		return nil
	}
	detail := modeCaps.SSE.Detail
	if transport != mcpTransportSSE {
		detail = modeCaps.StreamableHTTP.Detail
	}
	if detail == "" {
		detail = "transport is not supported for this MCP mode"
	}
	return fmt.Errorf("%w: transport %s is not supported for %s: %s", ErrInvalid, transport, mode, detail)
}
