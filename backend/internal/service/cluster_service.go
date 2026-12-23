package service

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const (
	clusterAuthNone   = "none"
	clusterAuthToken  = "token"
	clusterAuthBasic  = "basic"
	clusterAuthAPIKey = "api_key"
	healthHealthy     = "healthy"
	healthUnhealthy   = "unhealthy"
)

// ClusterStore persists Gateway Cluster inventory rows.
type ClusterStore interface {
	List(ctx context.Context) ([]model.KongCluster, error)
	Get(ctx context.Context, id string) (*model.KongCluster, error)
	GetDefault(ctx context.Context) (*model.KongCluster, error)
	Update(ctx context.Context, cluster *model.KongCluster) error
	TouchHealth(ctx context.Context, id string, at time.Time) error
}

// KongRuntime is the live Admin API client used by the control plane.
type KongRuntime interface {
	Configure(baseURL string, auth kong.Auth)
	Healthy(ctx context.Context) error
	Endpoint() (string, kong.Auth)
}

// ClusterService manages the default Gateway Cluster without multi-cluster scheduling.
type ClusterService struct {
	store          ClusterStore
	runtime        KongRuntime
	fallbackAdmin  string
	fallbackProxy  string
	fallbackAuth   kong.Auth
	auditor        Auditor
	probeDataPlane func(ctx context.Context, proxyURL string) error
	now            func() time.Time
}

func NewClusterService(store ClusterStore, runtime KongRuntime, fallbackAdmin, fallbackProxy string, fallbackAuth kong.Auth) *ClusterService {
	return &ClusterService{
		store:          store,
		runtime:        runtime,
		fallbackAdmin:  strings.TrimRight(strings.TrimSpace(fallbackAdmin), "/"),
		fallbackProxy:  strings.TrimRight(strings.TrimSpace(fallbackProxy), "/"),
		fallbackAuth:   fallbackAuth,
		probeDataPlane: probeProxy,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (s *ClusterService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *ClusterService) List(ctx context.Context) ([]model.KongCluster, error) {
	list, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.KongCluster, 0, len(list))
	for i := range list {
		out = append(out, publicCluster(list[i], s.fallbackAdmin, s.fallbackProxy))
	}
	return out, nil
}

func (s *ClusterService) Get(ctx context.Context, id string) (*model.KongCluster, error) {
	cluster, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	public := publicCluster(*cluster, s.fallbackAdmin, s.fallbackProxy)
	return &public, nil
}

func (s *ClusterService) GetDefault(ctx context.Context) (*model.KongCluster, error) {
	cluster, err := s.store.GetDefault(ctx)
	if err != nil {
		return nil, err
	}
	public := publicCluster(*cluster, s.fallbackAdmin, s.fallbackProxy)
	return &public, nil
}

// ApplyRuntime points the live Kong client at the default cluster, falling back to process config.
func (s *ClusterService) ApplyRuntime(ctx context.Context) error {
	cluster, err := s.store.GetDefault(ctx)
	if err != nil {
		return err
	}
	adminURL, auth := resolveRuntime(*cluster, s.fallbackAdmin, s.fallbackAuth)
	if adminURL == "" {
		return fmt.Errorf("%w: kong admin url is required", ErrInvalid)
	}
	if s.runtime != nil {
		s.runtime.Configure(adminURL, auth)
	}
	return nil
}

func (s *ClusterService) Update(ctx context.Context, id string, patch model.ClusterUpdate) (*model.KongCluster, error) {
	current, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	before := publicCluster(*current, s.fallbackAdmin, s.fallbackProxy)
	next := *current
	if err := applyClusterPatch(&next, patch); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, &next); err != nil {
		return nil, err
	}
	if next.Name == "default" {
		if err := s.ApplyRuntime(ctx); err != nil {
			return nil, err
		}
	}
	updated, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	public := publicCluster(*updated, s.fallbackAdmin, s.fallbackProxy)
	if err := recordChange(ctx, s.auditor, "cluster.update", "kong_cluster", public.ID, "", before, public); err != nil {
		return nil, err
	}
	return &public, nil
}

// Health probes Control Plane and Data Plane for one cluster and records last_health_at.
func (s *ClusterService) Health(ctx context.Context, id string) (*model.ClusterHealth, error) {
	cluster, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.probeCluster(ctx, cluster)
}

func (s *ClusterService) DefaultHealth(ctx context.Context) (*model.ClusterHealth, error) {
	cluster, err := s.store.GetDefault(ctx)
	if err != nil {
		return nil, err
	}
	return s.probeCluster(ctx, cluster)
}

func (s *ClusterService) probeCluster(ctx context.Context, cluster *model.KongCluster) (*model.ClusterHealth, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	adminURL, _ := resolveRuntime(*cluster, s.fallbackAdmin, s.fallbackAuth)
	proxyURL := strings.TrimSpace(cluster.ProxyURL)
	if proxyURL == "" {
		proxyURL = s.fallbackProxy
	}

	control := probeControlPlane(probeCtx, s.runtime, adminURL)
	data := probeDataPlaneHealth(probeCtx, s.probeDataPlane, proxyURL)
	status := healthHealthy
	if control.Status != healthHealthy || data.Status != healthHealthy {
		status = healthUnhealthy
	}
	checkedAt := s.now()
	if err := s.store.TouchHealth(ctx, cluster.ID, checkedAt); err != nil {
		return nil, err
	}
	return &model.ClusterHealth{
		ClusterID:    cluster.ID,
		Name:         cluster.Name,
		Status:       status,
		ControlPlane: control,
		DataPlane:    data,
		LastHealthAt: &checkedAt,
	}, nil
}

func probeControlPlane(ctx context.Context, runtime KongRuntime, adminURL string) model.PlaneHealth {
	start := time.Now()
	health := model.PlaneHealth{Endpoint: adminURL, Status: healthUnhealthy}
	if runtime == nil {
		health.Error = "kong admin client is unavailable"
		health.LatencyMs = time.Since(start).Milliseconds()
		return health
	}
	if err := runtime.Healthy(ctx); err != nil {
		health.Error = err.Error()
		health.LatencyMs = time.Since(start).Milliseconds()
		return health
	}
	health.Status = healthHealthy
	health.LatencyMs = time.Since(start).Milliseconds()
	return health
}

func probeDataPlaneHealth(ctx context.Context, probe func(context.Context, string) error, proxyURL string) model.PlaneHealth {
	start := time.Now()
	health := model.PlaneHealth{Endpoint: proxyURL, Status: healthUnhealthy}
	if strings.TrimSpace(proxyURL) == "" {
		health.Error = "kong proxy url is required"
		health.LatencyMs = time.Since(start).Milliseconds()
		return health
	}
	if probe == nil {
		probe = probeProxy
	}
	if err := probe(ctx, proxyURL); err != nil {
		health.Error = err.Error()
		health.LatencyMs = time.Since(start).Milliseconds()
		return health
	}
	health.Status = healthHealthy
	health.LatencyMs = time.Since(start).Milliseconds()
	return health
}

func probeProxy(ctx context.Context, proxyURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, proxyURL, nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func applyClusterPatch(cluster *model.KongCluster, patch model.ClusterUpdate) error {
	if patch.AdminURL != nil {
		adminURL, err := normalizeClusterURL(*patch.AdminURL, "admin_url")
		if err != nil {
			return err
		}
		cluster.AdminURL = adminURL
	}
	if patch.ProxyURL != nil {
		if strings.TrimSpace(*patch.ProxyURL) == "" {
			cluster.ProxyURL = ""
		} else {
			proxyURL, err := normalizeClusterURL(*patch.ProxyURL, "proxy_url")
			if err != nil {
				return err
			}
			cluster.ProxyURL = proxyURL
		}
	}
	if patch.Status != nil {
		status := strings.TrimSpace(*patch.Status)
		if status != "active" && status != "disabled" {
			return fmt.Errorf("%w: status must be active or disabled", ErrInvalid)
		}
		cluster.Status = status
	}
	if patch.AuthType != nil {
		authType := strings.TrimSpace(*patch.AuthType)
		switch authType {
		case clusterAuthNone, clusterAuthToken, clusterAuthBasic, clusterAuthAPIKey:
			cluster.AuthType = authType
		default:
			return fmt.Errorf("%w: auth_type must be none, token, basic, or api_key", ErrInvalid)
		}
	}
	if patch.AuthUsername != nil {
		cluster.AuthUsername = strings.TrimSpace(*patch.AuthUsername)
	}
	if patch.AuthAPIKeyHeader != nil {
		header := strings.TrimSpace(*patch.AuthAPIKeyHeader)
		if header == "" {
			header = "apikey"
		}
		cluster.AuthAPIKeyHeader = header
	}
	if patch.AuthToken != nil && strings.TrimSpace(*patch.AuthToken) != "" {
		cluster.AuthToken = strings.TrimSpace(*patch.AuthToken)
	}
	if patch.AuthPassword != nil && strings.TrimSpace(*patch.AuthPassword) != "" {
		cluster.AuthPassword = *patch.AuthPassword
	}
	if patch.AuthAPIKey != nil && strings.TrimSpace(*patch.AuthAPIKey) != "" {
		cluster.AuthAPIKey = strings.TrimSpace(*patch.AuthAPIKey)
	}
	if cluster.AuthType == clusterAuthNone {
		cluster.AuthToken = ""
		cluster.AuthPassword = ""
		cluster.AuthAPIKey = ""
		cluster.AuthUsername = ""
	}
	if cluster.AuthAPIKeyHeader == "" {
		cluster.AuthAPIKeyHeader = "apikey"
	}
	if cluster.AdminURL == "" {
		return fmt.Errorf("%w: admin_url is required", ErrInvalid)
	}
	return validateClusterAuth(*cluster)
}

func validateClusterAuth(cluster model.KongCluster) error {
	switch cluster.AuthType {
	case "", clusterAuthNone:
		return nil
	case clusterAuthToken:
		if cluster.AuthToken == "" {
			return fmt.Errorf("%w: auth_token is required for token auth", ErrInvalid)
		}
	case clusterAuthBasic:
		if cluster.AuthUsername == "" || cluster.AuthPassword == "" {
			return fmt.Errorf("%w: auth_username and auth_password are required for basic auth", ErrInvalid)
		}
	case clusterAuthAPIKey:
		if cluster.AuthAPIKey == "" {
			return fmt.Errorf("%w: auth_api_key is required for api_key auth", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: auth_type must be none, token, basic, or api_key", ErrInvalid)
	}
	return nil
}

func normalizeClusterURL(raw, field string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("%w: %s must be an http or https URL", ErrInvalid, field)
	}
	return strings.TrimRight(trimmed, "/"), nil
}

func resolveRuntime(cluster model.KongCluster, fallbackAdmin string, fallbackAuth kong.Auth) (string, kong.Auth) {
	adminURL := strings.TrimSpace(cluster.AdminURL)
	if adminURL == "" {
		adminURL = fallbackAdmin
	}
	if clusterUsesStoredAuth(cluster) {
		return adminURL, clusterAuth(cluster)
	}
	return adminURL, fallbackAuth
}

func clusterUsesStoredAuth(cluster model.KongCluster) bool {
	return cluster.AuthType != "" && cluster.AuthType != clusterAuthNone
}

func clusterAuth(cluster model.KongCluster) kong.Auth {
	auth := kong.Auth{
		Username:     cluster.AuthUsername,
		APIKeyHeader: cluster.AuthAPIKeyHeader,
	}
	switch cluster.AuthType {
	case clusterAuthToken:
		auth.Token = cluster.AuthToken
	case clusterAuthBasic:
		auth.Password = cluster.AuthPassword
	case clusterAuthAPIKey:
		auth.APIKey = cluster.AuthAPIKey
	}
	if auth.APIKeyHeader == "" {
		auth.APIKeyHeader = "apikey"
	}
	return auth
}

func publicCluster(cluster model.KongCluster, fallbackAdmin, fallbackProxy string) model.KongCluster {
	cluster.AuthToken = ""
	cluster.AuthPassword = ""
	cluster.AuthAPIKey = ""
	cluster.AuthConfigured = clusterUsesStoredAuth(cluster) || cluster.AuthConfigured
	if strings.TrimSpace(cluster.AdminURL) == "" {
		cluster.AdminURL = fallbackAdmin
	}
	if strings.TrimSpace(cluster.ProxyURL) == "" {
		cluster.ProxyURL = fallbackProxy
	}
	if cluster.AuthType == "" {
		cluster.AuthType = clusterAuthNone
	}
	if cluster.AuthAPIKeyHeader == "" {
		cluster.AuthAPIKeyHeader = "apikey"
	}
	return cluster
}
