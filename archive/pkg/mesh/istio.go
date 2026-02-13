// Package mesh provides Istio service mesh integration for AI/ML inference
// workloads including traffic management, observability, and security.
//
// Key capabilities:
// - Traffic routing and splitting (canary, A/B testing)
// - Load balancing with GPU awareness
// - Circuit breaking and retries
// - mTLS for secure service-to-service communication
// - Request-level observability
// - Rate limiting and quota enforcement
// - Fault injection for testing
package mesh

import (
	"context"
	"fmt"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ============================================================================
// ISTIO MESH MANAGER
// ============================================================================

// IstioMeshManager manages Istio service mesh configuration
type IstioMeshManager struct {
	config    *IstioConfig
	k8sClient client.Client
	namespace string

	// Virtual services
	virtualServices map[string]*VirtualServiceConfig
	vsMu            sync.RWMutex

	// Destination rules
	destinationRules map[string]*DestinationRuleConfig
	drMu             sync.RWMutex

	// Traffic policies
	trafficPolicies map[string]*TrafficPolicy
	tpMu            sync.RWMutex

	ctx    context.Context
	cancel context.CancelFunc
}

// IstioConfig configures the Istio mesh manager
type IstioConfig struct {
	Namespace           string `json:"namespace"`
	IngressGateway      string `json:"ingress_gateway"`
	EnableMTLS          bool   `json:"enable_mtls"`
	EnableTracing       bool   `json:"enable_tracing"`
	TracingSampleRate   float64 `json:"tracing_sample_rate"`
	DefaultTimeout      time.Duration `json:"default_timeout"`
	DefaultRetries      int    `json:"default_retries"`

	// Load balancing
	DefaultLBPolicy     string `json:"default_lb_policy"` // ROUND_ROBIN, LEAST_CONN, RANDOM
	EnableLocalityLB    bool   `json:"enable_locality_lb"`

	// Rate limiting
	EnableRateLimiting  bool   `json:"enable_rate_limiting"`
	DefaultRateLimit    int    `json:"default_rate_limit"` // requests per second

	// Circuit breaker
	EnableCircuitBreaker bool  `json:"enable_circuit_breaker"`
}

// VirtualServiceConfig represents an Istio VirtualService
type VirtualServiceConfig struct {
	Name        string              `json:"name"`
	Namespace   string              `json:"namespace"`
	Hosts       []string            `json:"hosts"`
	Gateways    []string            `json:"gateways,omitempty"`
	HTTP        []HTTPRoute         `json:"http,omitempty"`
	TCP         []TCPRoute          `json:"tcp,omitempty"`
	TLS         []TLSRoute          `json:"tls,omitempty"`
	ExportTo    []string            `json:"exportTo,omitempty"`
}

// HTTPRoute defines HTTP routing rules
type HTTPRoute struct {
	Name    string          `json:"name,omitempty"`
	Match   []HTTPMatchRequest `json:"match,omitempty"`
	Route   []HTTPRouteDestination `json:"route"`
	Redirect *HTTPRedirect   `json:"redirect,omitempty"`
	Rewrite *HTTPRewrite    `json:"rewrite,omitempty"`
	Timeout string          `json:"timeout,omitempty"`
	Retries *HTTPRetry      `json:"retries,omitempty"`
	Fault   *HTTPFaultInjection `json:"fault,omitempty"`
	Mirror  *Destination    `json:"mirror,omitempty"`
	MirrorPercentage *Percent `json:"mirrorPercentage,omitempty"`
	CorsPolicy *CorsPolicy  `json:"corsPolicy,omitempty"`
	Headers *Headers        `json:"headers,omitempty"`
}

// HTTPMatchRequest defines HTTP match criteria
type HTTPMatchRequest struct {
	Name          string            `json:"name,omitempty"`
	URI           *StringMatch      `json:"uri,omitempty"`
	Scheme        *StringMatch      `json:"scheme,omitempty"`
	Method        *StringMatch      `json:"method,omitempty"`
	Authority     *StringMatch      `json:"authority,omitempty"`
	Headers       map[string]StringMatch `json:"headers,omitempty"`
	QueryParams   map[string]StringMatch `json:"queryParams,omitempty"`
	SourceLabels  map[string]string `json:"sourceLabels,omitempty"`
	Gateways      []string          `json:"gateways,omitempty"`
	Port          int               `json:"port,omitempty"`
}

// StringMatch defines string matching
type StringMatch struct {
	Exact  string `json:"exact,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	Regex  string `json:"regex,omitempty"`
}

// HTTPRouteDestination defines a route destination
type HTTPRouteDestination struct {
	Destination Destination `json:"destination"`
	Weight      int         `json:"weight,omitempty"`
	Headers     *Headers    `json:"headers,omitempty"`
}

// Destination defines a service destination
type Destination struct {
	Host   string `json:"host"`
	Subset string `json:"subset,omitempty"`
	Port   *PortSelector `json:"port,omitempty"`
}

// PortSelector selects a port
type PortSelector struct {
	Number int `json:"number,omitempty"`
}

// HTTPRedirect defines HTTP redirect
type HTTPRedirect struct {
	URI          string `json:"uri,omitempty"`
	Authority    string `json:"authority,omitempty"`
	RedirectCode int    `json:"redirectCode,omitempty"`
}

// HTTPRewrite defines HTTP rewrite
type HTTPRewrite struct {
	URI       string `json:"uri,omitempty"`
	Authority string `json:"authority,omitempty"`
}

// HTTPRetry defines retry policy
type HTTPRetry struct {
	Attempts      int    `json:"attempts"`
	PerTryTimeout string `json:"perTryTimeout,omitempty"`
	RetryOn       string `json:"retryOn,omitempty"`
}

// HTTPFaultInjection defines fault injection
type HTTPFaultInjection struct {
	Delay *Delay `json:"delay,omitempty"`
	Abort *Abort `json:"abort,omitempty"`
}

// Delay defines delay fault
type Delay struct {
	FixedDelay string  `json:"fixedDelay,omitempty"`
	Percentage *Percent `json:"percentage,omitempty"`
}

// Abort defines abort fault
type Abort struct {
	HTTPStatus int      `json:"httpStatus,omitempty"`
	Percentage *Percent `json:"percentage,omitempty"`
}

// Percent defines a percentage
type Percent struct {
	Value float64 `json:"value"`
}

// CorsPolicy defines CORS settings
type CorsPolicy struct {
	AllowOrigins      []StringMatch `json:"allowOrigins,omitempty"`
	AllowMethods      []string      `json:"allowMethods,omitempty"`
	AllowHeaders      []string      `json:"allowHeaders,omitempty"`
	ExposeHeaders     []string      `json:"exposeHeaders,omitempty"`
	MaxAge            string        `json:"maxAge,omitempty"`
	AllowCredentials  bool          `json:"allowCredentials,omitempty"`
}

// Headers defines header manipulation
type Headers struct {
	Request  *HeaderOperations `json:"request,omitempty"`
	Response *HeaderOperations `json:"response,omitempty"`
}

// HeaderOperations defines header operations
type HeaderOperations struct {
	Set    map[string]string `json:"set,omitempty"`
	Add    map[string]string `json:"add,omitempty"`
	Remove []string          `json:"remove,omitempty"`
}

// TCPRoute defines TCP routing rules
type TCPRoute struct {
	Match []TCPMatchRequest     `json:"match,omitempty"`
	Route []TCPRouteDestination `json:"route"`
}

// TCPMatchRequest defines TCP match criteria
type TCPMatchRequest struct {
	Port         int               `json:"port,omitempty"`
	SourceLabels map[string]string `json:"sourceLabels,omitempty"`
	Gateways     []string          `json:"gateways,omitempty"`
}

// TCPRouteDestination defines TCP route destination
type TCPRouteDestination struct {
	Destination Destination `json:"destination"`
	Weight      int         `json:"weight,omitempty"`
}

// TLSRoute defines TLS routing rules
type TLSRoute struct {
	Match []TLSMatchAttributes  `json:"match"`
	Route []TCPRouteDestination `json:"route"`
}

// TLSMatchAttributes defines TLS match criteria
type TLSMatchAttributes struct {
	SNIHosts     []string          `json:"sniHosts"`
	Port         int               `json:"port,omitempty"`
	SourceLabels map[string]string `json:"sourceLabels,omitempty"`
	Gateways     []string          `json:"gateways,omitempty"`
}

// DestinationRuleConfig represents an Istio DestinationRule
type DestinationRuleConfig struct {
	Name          string              `json:"name"`
	Namespace     string              `json:"namespace"`
	Host          string              `json:"host"`
	TrafficPolicy *TrafficPolicy      `json:"trafficPolicy,omitempty"`
	Subsets       []Subset            `json:"subsets,omitempty"`
	ExportTo      []string            `json:"exportTo,omitempty"`
}

// TrafficPolicy defines traffic policy
type TrafficPolicy struct {
	ConnectionPool    *ConnectionPool    `json:"connectionPool,omitempty"`
	LoadBalancer      *LoadBalancer      `json:"loadBalancer,omitempty"`
	OutlierDetection  *OutlierDetection  `json:"outlierDetection,omitempty"`
	TLS               *TLSSettings       `json:"tls,omitempty"`
	PortLevelSettings []PortTrafficPolicy `json:"portLevelSettings,omitempty"`
}

// ConnectionPool defines connection pool settings
type ConnectionPool struct {
	TCP  *TCPSettings  `json:"tcp,omitempty"`
	HTTP *HTTPSettings `json:"http,omitempty"`
}

// TCPSettings defines TCP connection settings
type TCPSettings struct {
	MaxConnections int    `json:"maxConnections,omitempty"`
	ConnectTimeout string `json:"connectTimeout,omitempty"`
}

// HTTPSettings defines HTTP connection settings
type HTTPSettings struct {
	HTTP1MaxPendingRequests  int    `json:"http1MaxPendingRequests,omitempty"`
	HTTP2MaxRequests         int    `json:"http2MaxRequests,omitempty"`
	MaxRequestsPerConnection int    `json:"maxRequestsPerConnection,omitempty"`
	MaxRetries               int    `json:"maxRetries,omitempty"`
	IdleTimeout              string `json:"idleTimeout,omitempty"`
}

// LoadBalancer defines load balancing settings
type LoadBalancer struct {
	Simple             string             `json:"simple,omitempty"` // ROUND_ROBIN, LEAST_CONN, RANDOM, PASSTHROUGH
	ConsistentHash     *ConsistentHash    `json:"consistentHash,omitempty"`
	LocalityLbSetting  *LocalityLbSetting `json:"localityLbSetting,omitempty"`
}

// ConsistentHash defines consistent hash settings
type ConsistentHash struct {
	HTTPHeaderName  string `json:"httpHeaderName,omitempty"`
	HTTPCookie      *HTTPCookie `json:"httpCookie,omitempty"`
	UseSourceIP     bool   `json:"useSourceIp,omitempty"`
	HTTPQueryParameterName string `json:"httpQueryParameterName,omitempty"`
	MinimumRingSize int64  `json:"minimumRingSize,omitempty"`
}

// HTTPCookie defines cookie settings
type HTTPCookie struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
	TTL  string `json:"ttl,omitempty"`
}

// LocalityLbSetting defines locality load balancing
type LocalityLbSetting struct {
	Enabled    bool                    `json:"enabled,omitempty"`
	Distribute []LocalityDistribution  `json:"distribute,omitempty"`
	Failover   []LocalityFailover      `json:"failover,omitempty"`
}

// LocalityDistribution defines locality distribution
type LocalityDistribution struct {
	From string            `json:"from"`
	To   map[string]int    `json:"to"`
}

// LocalityFailover defines locality failover
type LocalityFailover struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// OutlierDetection defines circuit breaker settings
type OutlierDetection struct {
	Consecutive5xxErrors    int    `json:"consecutive5xxErrors,omitempty"`
	ConsecutiveGatewayErrors int   `json:"consecutiveGatewayErrors,omitempty"`
	Interval                string `json:"interval,omitempty"`
	BaseEjectionTime        string `json:"baseEjectionTime,omitempty"`
	MaxEjectionPercent      int    `json:"maxEjectionPercent,omitempty"`
	MinHealthPercent        int    `json:"minHealthPercent,omitempty"`
}

// TLSSettings defines TLS settings
type TLSSettings struct {
	Mode               string   `json:"mode,omitempty"` // DISABLE, SIMPLE, MUTUAL, ISTIO_MUTUAL
	ClientCertificate  string   `json:"clientCertificate,omitempty"`
	PrivateKey         string   `json:"privateKey,omitempty"`
	CACertificates     string   `json:"caCertificates,omitempty"`
	SubjectAltNames    []string `json:"subjectAltNames,omitempty"`
	SNI                string   `json:"sni,omitempty"`
}

// PortTrafficPolicy defines port-level traffic policy
type PortTrafficPolicy struct {
	Port              PortSelector      `json:"port"`
	ConnectionPool    *ConnectionPool   `json:"connectionPool,omitempty"`
	LoadBalancer      *LoadBalancer     `json:"loadBalancer,omitempty"`
	OutlierDetection  *OutlierDetection `json:"outlierDetection,omitempty"`
	TLS               *TLSSettings      `json:"tls,omitempty"`
}

// Subset defines a service subset
type Subset struct {
	Name          string            `json:"name"`
	Labels        map[string]string `json:"labels"`
	TrafficPolicy *TrafficPolicy    `json:"trafficPolicy,omitempty"`
}

// NewIstioMeshManager creates a new Istio mesh manager
func NewIstioMeshManager(k8sClient client.Client, config *IstioConfig) *IstioMeshManager {
	if config == nil {
		config = defaultIstioConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &IstioMeshManager{
		config:           config,
		k8sClient:        k8sClient,
		namespace:        config.Namespace,
		virtualServices:  make(map[string]*VirtualServiceConfig),
		destinationRules: make(map[string]*DestinationRuleConfig),
		trafficPolicies:  make(map[string]*TrafficPolicy),
		ctx:              ctx,
		cancel:           cancel,
	}
}

func defaultIstioConfig() *IstioConfig {
	return &IstioConfig{
		Namespace:           "default",
		IngressGateway:      "istio-system/istio-ingressgateway",
		EnableMTLS:          true,
		EnableTracing:       true,
		TracingSampleRate:   0.1, // 10%
		DefaultTimeout:      30 * time.Second,
		DefaultRetries:      3,
		DefaultLBPolicy:     "ROUND_ROBIN",
		EnableLocalityLB:    true,
		EnableRateLimiting:  true,
		DefaultRateLimit:    1000,
		EnableCircuitBreaker: true,
	}
}

// ============================================================================
// VIRTUAL SERVICE MANAGEMENT
// ============================================================================

// CreateVirtualService creates a VirtualService
func (m *IstioMeshManager) CreateVirtualService(ctx context.Context, config *VirtualServiceConfig) error {
	vs := m.buildVirtualService(config)

	if err := m.k8sClient.Create(ctx, vs); err != nil {
		return fmt.Errorf("failed to create VirtualService: %w", err)
	}

	m.vsMu.Lock()
	m.virtualServices[config.Name] = config
	m.vsMu.Unlock()

	return nil
}

// UpdateVirtualService updates a VirtualService
func (m *IstioMeshManager) UpdateVirtualService(ctx context.Context, config *VirtualServiceConfig) error {
	vs := m.buildVirtualService(config)

	if err := m.k8sClient.Update(ctx, vs); err != nil {
		return fmt.Errorf("failed to update VirtualService: %w", err)
	}

	m.vsMu.Lock()
	m.virtualServices[config.Name] = config
	m.vsMu.Unlock()

	return nil
}

// DeleteVirtualService deletes a VirtualService
func (m *IstioMeshManager) DeleteVirtualService(ctx context.Context, name string) error {
	vs := &unstructured.Unstructured{}
	vs.SetAPIVersion("networking.istio.io/v1beta1")
	vs.SetKind("VirtualService")
	vs.SetName(name)
	vs.SetNamespace(m.namespace)

	if err := m.k8sClient.Delete(ctx, vs); err != nil {
		return fmt.Errorf("failed to delete VirtualService: %w", err)
	}

	m.vsMu.Lock()
	delete(m.virtualServices, name)
	m.vsMu.Unlock()

	return nil
}

func (m *IstioMeshManager) buildVirtualService(config *VirtualServiceConfig) *unstructured.Unstructured {
	spec := map[string]interface{}{
		"hosts": config.Hosts,
	}

	if len(config.Gateways) > 0 {
		spec["gateways"] = config.Gateways
	}

	if len(config.HTTP) > 0 {
		httpRoutes := make([]interface{}, 0)
		for _, route := range config.HTTP {
			httpRoutes = append(httpRoutes, m.buildHTTPRoute(route))
		}
		spec["http"] = httpRoutes
	}

	if len(config.ExportTo) > 0 {
		spec["exportTo"] = config.ExportTo
	}

	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "networking.istio.io/v1beta1",
			"kind":       "VirtualService",
			"metadata": map[string]interface{}{
				"name":      config.Name,
				"namespace": config.Namespace,
			},
			"spec": spec,
		},
	}
}

func (m *IstioMeshManager) buildHTTPRoute(route HTTPRoute) map[string]interface{} {
	r := make(map[string]interface{})

	if route.Name != "" {
		r["name"] = route.Name
	}

	// Match
	if len(route.Match) > 0 {
		matches := make([]interface{}, 0)
		for _, match := range route.Match {
			matches = append(matches, m.buildHTTPMatch(match))
		}
		r["match"] = matches
	}

	// Route destinations
	if len(route.Route) > 0 {
		destinations := make([]interface{}, 0)
		for _, dest := range route.Route {
			d := map[string]interface{}{
				"destination": map[string]interface{}{
					"host": dest.Destination.Host,
				},
			}
			if dest.Destination.Subset != "" {
				d["destination"].(map[string]interface{})["subset"] = dest.Destination.Subset
			}
			if dest.Weight > 0 {
				d["weight"] = dest.Weight
			}
			destinations = append(destinations, d)
		}
		r["route"] = destinations
	}

	// Timeout
	if route.Timeout != "" {
		r["timeout"] = route.Timeout
	}

	// Retries
	if route.Retries != nil {
		r["retries"] = map[string]interface{}{
			"attempts":      route.Retries.Attempts,
			"perTryTimeout": route.Retries.PerTryTimeout,
			"retryOn":       route.Retries.RetryOn,
		}
	}

	// Fault injection
	if route.Fault != nil {
		fault := make(map[string]interface{})
		if route.Fault.Delay != nil {
			fault["delay"] = map[string]interface{}{
				"fixedDelay": route.Fault.Delay.FixedDelay,
				"percentage": map[string]interface{}{
					"value": route.Fault.Delay.Percentage.Value,
				},
			}
		}
		if route.Fault.Abort != nil {
			fault["abort"] = map[string]interface{}{
				"httpStatus": route.Fault.Abort.HTTPStatus,
				"percentage": map[string]interface{}{
					"value": route.Fault.Abort.Percentage.Value,
				},
			}
		}
		r["fault"] = fault
	}

	// Mirror
	if route.Mirror != nil {
		r["mirror"] = map[string]interface{}{
			"host": route.Mirror.Host,
		}
		if route.MirrorPercentage != nil {
			r["mirrorPercentage"] = map[string]interface{}{
				"value": route.MirrorPercentage.Value,
			}
		}
	}

	return r
}

func (m *IstioMeshManager) buildHTTPMatch(match HTTPMatchRequest) map[string]interface{} {
	result := make(map[string]interface{})

	if match.URI != nil {
		result["uri"] = m.buildStringMatch(*match.URI)
	}
	if len(match.Headers) > 0 {
		headers := make(map[string]interface{})
		for k, v := range match.Headers {
			headers[k] = m.buildStringMatch(v)
		}
		result["headers"] = headers
	}
	if len(match.SourceLabels) > 0 {
		result["sourceLabels"] = match.SourceLabels
	}

	return result
}

func (m *IstioMeshManager) buildStringMatch(sm StringMatch) map[string]interface{} {
	if sm.Exact != "" {
		return map[string]interface{}{"exact": sm.Exact}
	}
	if sm.Prefix != "" {
		return map[string]interface{}{"prefix": sm.Prefix}
	}
	if sm.Regex != "" {
		return map[string]interface{}{"regex": sm.Regex}
	}
	return nil
}

// ============================================================================
// DESTINATION RULE MANAGEMENT
// ============================================================================

// CreateDestinationRule creates a DestinationRule
func (m *IstioMeshManager) CreateDestinationRule(ctx context.Context, config *DestinationRuleConfig) error {
	dr := m.buildDestinationRule(config)

	if err := m.k8sClient.Create(ctx, dr); err != nil {
		return fmt.Errorf("failed to create DestinationRule: %w", err)
	}

	m.drMu.Lock()
	m.destinationRules[config.Name] = config
	m.drMu.Unlock()

	return nil
}

// UpdateDestinationRule updates a DestinationRule
func (m *IstioMeshManager) UpdateDestinationRule(ctx context.Context, config *DestinationRuleConfig) error {
	dr := m.buildDestinationRule(config)

	if err := m.k8sClient.Update(ctx, dr); err != nil {
		return fmt.Errorf("failed to update DestinationRule: %w", err)
	}

	m.drMu.Lock()
	m.destinationRules[config.Name] = config
	m.drMu.Unlock()

	return nil
}

// DeleteDestinationRule deletes a DestinationRule
func (m *IstioMeshManager) DeleteDestinationRule(ctx context.Context, name string) error {
	dr := &unstructured.Unstructured{}
	dr.SetAPIVersion("networking.istio.io/v1beta1")
	dr.SetKind("DestinationRule")
	dr.SetName(name)
	dr.SetNamespace(m.namespace)

	if err := m.k8sClient.Delete(ctx, dr); err != nil {
		return fmt.Errorf("failed to delete DestinationRule: %w", err)
	}

	m.drMu.Lock()
	delete(m.destinationRules, name)
	m.drMu.Unlock()

	return nil
}

func (m *IstioMeshManager) buildDestinationRule(config *DestinationRuleConfig) *unstructured.Unstructured {
	spec := map[string]interface{}{
		"host": config.Host,
	}

	if config.TrafficPolicy != nil {
		spec["trafficPolicy"] = m.buildTrafficPolicy(config.TrafficPolicy)
	}

	if len(config.Subsets) > 0 {
		subsets := make([]interface{}, 0)
		for _, subset := range config.Subsets {
			s := map[string]interface{}{
				"name":   subset.Name,
				"labels": subset.Labels,
			}
			if subset.TrafficPolicy != nil {
				s["trafficPolicy"] = m.buildTrafficPolicy(subset.TrafficPolicy)
			}
			subsets = append(subsets, s)
		}
		spec["subsets"] = subsets
	}

	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "networking.istio.io/v1beta1",
			"kind":       "DestinationRule",
			"metadata": map[string]interface{}{
				"name":      config.Name,
				"namespace": config.Namespace,
			},
			"spec": spec,
		},
	}
}

func (m *IstioMeshManager) buildTrafficPolicy(tp *TrafficPolicy) map[string]interface{} {
	policy := make(map[string]interface{})

	if tp.ConnectionPool != nil {
		cp := make(map[string]interface{})
		if tp.ConnectionPool.TCP != nil {
			cp["tcp"] = map[string]interface{}{
				"maxConnections": tp.ConnectionPool.TCP.MaxConnections,
				"connectTimeout": tp.ConnectionPool.TCP.ConnectTimeout,
			}
		}
		if tp.ConnectionPool.HTTP != nil {
			cp["http"] = map[string]interface{}{
				"http1MaxPendingRequests":  tp.ConnectionPool.HTTP.HTTP1MaxPendingRequests,
				"http2MaxRequests":         tp.ConnectionPool.HTTP.HTTP2MaxRequests,
				"maxRequestsPerConnection": tp.ConnectionPool.HTTP.MaxRequestsPerConnection,
				"maxRetries":               tp.ConnectionPool.HTTP.MaxRetries,
			}
		}
		policy["connectionPool"] = cp
	}

	if tp.LoadBalancer != nil {
		lb := make(map[string]interface{})
		if tp.LoadBalancer.Simple != "" {
			lb["simple"] = tp.LoadBalancer.Simple
		}
		if tp.LoadBalancer.ConsistentHash != nil {
			ch := make(map[string]interface{})
			if tp.LoadBalancer.ConsistentHash.HTTPHeaderName != "" {
				ch["httpHeaderName"] = tp.LoadBalancer.ConsistentHash.HTTPHeaderName
			}
			if tp.LoadBalancer.ConsistentHash.UseSourceIP {
				ch["useSourceIp"] = true
			}
			lb["consistentHash"] = ch
		}
		policy["loadBalancer"] = lb
	}

	if tp.OutlierDetection != nil {
		policy["outlierDetection"] = map[string]interface{}{
			"consecutive5xxErrors":   tp.OutlierDetection.Consecutive5xxErrors,
			"interval":               tp.OutlierDetection.Interval,
			"baseEjectionTime":       tp.OutlierDetection.BaseEjectionTime,
			"maxEjectionPercent":     tp.OutlierDetection.MaxEjectionPercent,
		}
	}

	if tp.TLS != nil {
		policy["tls"] = map[string]interface{}{
			"mode": tp.TLS.Mode,
		}
	}

	return policy
}

// ============================================================================
// TRAFFIC MANAGEMENT HELPERS
// ============================================================================

// ConfigureCanaryDeployment sets up canary traffic splitting
func (m *IstioMeshManager) ConfigureCanaryDeployment(ctx context.Context, service string, stableVersion, canaryVersion string, canaryPercent int) error {
	// Create destination rule with subsets
	dr := &DestinationRuleConfig{
		Name:      service + "-destination",
		Namespace: m.namespace,
		Host:      service,
		Subsets: []Subset{
			{Name: "stable", Labels: map[string]string{"version": stableVersion}},
			{Name: "canary", Labels: map[string]string{"version": canaryVersion}},
		},
	}

	if err := m.CreateDestinationRule(ctx, dr); err != nil {
		// Try update
		if err := m.UpdateDestinationRule(ctx, dr); err != nil {
			return err
		}
	}

	// Create virtual service with traffic split
	vs := &VirtualServiceConfig{
		Name:      service + "-vs",
		Namespace: m.namespace,
		Hosts:     []string{service},
		HTTP: []HTTPRoute{
			{
				Route: []HTTPRouteDestination{
					{Destination: Destination{Host: service, Subset: "stable"}, Weight: 100 - canaryPercent},
					{Destination: Destination{Host: service, Subset: "canary"}, Weight: canaryPercent},
				},
			},
		},
	}

	if err := m.CreateVirtualService(ctx, vs); err != nil {
		return m.UpdateVirtualService(ctx, vs)
	}

	return nil
}

// ConfigureABTest sets up A/B testing with header-based routing
func (m *IstioMeshManager) ConfigureABTest(ctx context.Context, service string, versionA, versionB string, headerName, headerValue string) error {
	// Create destination rule with subsets
	dr := &DestinationRuleConfig{
		Name:      service + "-destination",
		Namespace: m.namespace,
		Host:      service,
		Subsets: []Subset{
			{Name: "version-a", Labels: map[string]string{"version": versionA}},
			{Name: "version-b", Labels: map[string]string{"version": versionB}},
		},
	}

	if err := m.CreateDestinationRule(ctx, dr); err != nil {
		if err := m.UpdateDestinationRule(ctx, dr); err != nil {
			return err
		}
	}

	// Create virtual service with header-based routing
	vs := &VirtualServiceConfig{
		Name:      service + "-vs",
		Namespace: m.namespace,
		Hosts:     []string{service},
		HTTP: []HTTPRoute{
			{
				Match: []HTTPMatchRequest{
					{Headers: map[string]StringMatch{headerName: {Exact: headerValue}}},
				},
				Route: []HTTPRouteDestination{
					{Destination: Destination{Host: service, Subset: "version-b"}, Weight: 100},
				},
			},
			{
				Route: []HTTPRouteDestination{
					{Destination: Destination{Host: service, Subset: "version-a"}, Weight: 100},
				},
			},
		},
	}

	if err := m.CreateVirtualService(ctx, vs); err != nil {
		return m.UpdateVirtualService(ctx, vs)
	}

	return nil
}

// ConfigureShadowTraffic sets up shadow/mirroring traffic
func (m *IstioMeshManager) ConfigureShadowTraffic(ctx context.Context, service, shadowService string, mirrorPercent float64) error {
	vs := &VirtualServiceConfig{
		Name:      service + "-vs",
		Namespace: m.namespace,
		Hosts:     []string{service},
		HTTP: []HTTPRoute{
			{
				Route: []HTTPRouteDestination{
					{Destination: Destination{Host: service}, Weight: 100},
				},
				Mirror: &Destination{Host: shadowService},
				MirrorPercentage: &Percent{Value: mirrorPercent},
			},
		},
	}

	if err := m.CreateVirtualService(ctx, vs); err != nil {
		return m.UpdateVirtualService(ctx, vs)
	}

	return nil
}

// ConfigureCircuitBreaker sets up circuit breaker for a service
func (m *IstioMeshManager) ConfigureCircuitBreaker(ctx context.Context, service string, config *CircuitBreakerConfig) error {
	dr := &DestinationRuleConfig{
		Name:      service + "-destination",
		Namespace: m.namespace,
		Host:      service,
		TrafficPolicy: &TrafficPolicy{
			ConnectionPool: &ConnectionPool{
				TCP: &TCPSettings{
					MaxConnections: config.MaxConnections,
					ConnectTimeout: config.ConnectTimeout,
				},
				HTTP: &HTTPSettings{
					HTTP1MaxPendingRequests:  config.MaxPendingRequests,
					HTTP2MaxRequests:         config.MaxRequests,
					MaxRequestsPerConnection: config.MaxRequestsPerConnection,
					MaxRetries:               config.MaxRetries,
				},
			},
			OutlierDetection: &OutlierDetection{
				Consecutive5xxErrors: config.Consecutive5xxErrors,
				Interval:             config.Interval,
				BaseEjectionTime:     config.BaseEjectionTime,
				MaxEjectionPercent:   config.MaxEjectionPercent,
			},
		},
	}

	if err := m.CreateDestinationRule(ctx, dr); err != nil {
		return m.UpdateDestinationRule(ctx, dr)
	}

	return nil
}

// CircuitBreakerConfig configures circuit breaker
type CircuitBreakerConfig struct {
	MaxConnections           int
	ConnectTimeout           string
	MaxPendingRequests       int
	MaxRequests              int
	MaxRequestsPerConnection int
	MaxRetries               int
	Consecutive5xxErrors     int
	Interval                 string
	BaseEjectionTime         string
	MaxEjectionPercent       int
}

// ConfigureRateLimiting sets up rate limiting
func (m *IstioMeshManager) ConfigureRateLimiting(ctx context.Context, service string, requestsPerSecond int) error {
	// Rate limiting in Istio requires EnvoyFilter or external rate limit service
	// This is a simplified version using connection pool limits

	dr := &DestinationRuleConfig{
		Name:      service + "-ratelimit",
		Namespace: m.namespace,
		Host:      service,
		TrafficPolicy: &TrafficPolicy{
			ConnectionPool: &ConnectionPool{
				HTTP: &HTTPSettings{
					HTTP2MaxRequests: requestsPerSecond * 10, // Buffer
					MaxRetries:       3,
				},
			},
		},
	}

	if err := m.CreateDestinationRule(ctx, dr); err != nil {
		return m.UpdateDestinationRule(ctx, dr)
	}

	return nil
}

// ConfigureFaultInjection sets up fault injection for testing
func (m *IstioMeshManager) ConfigureFaultInjection(ctx context.Context, service string, fault *FaultInjectionConfig) error {
	vs := &VirtualServiceConfig{
		Name:      service + "-fault",
		Namespace: m.namespace,
		Hosts:     []string{service},
		HTTP: []HTTPRoute{
			{
				Fault: &HTTPFaultInjection{},
				Route: []HTTPRouteDestination{
					{Destination: Destination{Host: service}, Weight: 100},
				},
			},
		},
	}

	if fault.DelayPercent > 0 {
		vs.HTTP[0].Fault.Delay = &Delay{
			FixedDelay: fault.DelayDuration,
			Percentage: &Percent{Value: fault.DelayPercent},
		}
	}

	if fault.AbortPercent > 0 {
		vs.HTTP[0].Fault.Abort = &Abort{
			HTTPStatus: fault.AbortHTTPStatus,
			Percentage: &Percent{Value: fault.AbortPercent},
		}
	}

	if err := m.CreateVirtualService(ctx, vs); err != nil {
		return m.UpdateVirtualService(ctx, vs)
	}

	return nil
}

// FaultInjectionConfig configures fault injection
type FaultInjectionConfig struct {
	DelayPercent    float64
	DelayDuration   string
	AbortPercent    float64
	AbortHTTPStatus int
}

// RemoveFaultInjection removes fault injection
func (m *IstioMeshManager) RemoveFaultInjection(ctx context.Context, service string) error {
	return m.DeleteVirtualService(ctx, service+"-fault")
}

// ============================================================================
// GATEWAY MANAGEMENT
// ============================================================================

// GatewayConfig represents an Istio Gateway
type GatewayConfig struct {
	Name      string        `json:"name"`
	Namespace string        `json:"namespace"`
	Selector  map[string]string `json:"selector"`
	Servers   []GatewayServer `json:"servers"`
}

// GatewayServer defines a gateway server
type GatewayServer struct {
	Port  GatewayPort  `json:"port"`
	Hosts []string     `json:"hosts"`
	TLS   *GatewayTLS  `json:"tls,omitempty"`
}

// GatewayPort defines a gateway port
type GatewayPort struct {
	Number   int    `json:"number"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
}

// GatewayTLS defines gateway TLS settings
type GatewayTLS struct {
	Mode           string `json:"mode"` // PASSTHROUGH, SIMPLE, MUTUAL, AUTO_PASSTHROUGH
	CredentialName string `json:"credentialName,omitempty"`
}

// CreateGateway creates an Istio Gateway
func (m *IstioMeshManager) CreateGateway(ctx context.Context, config *GatewayConfig) error {
	servers := make([]interface{}, 0)
	for _, server := range config.Servers {
		s := map[string]interface{}{
			"port": map[string]interface{}{
				"number":   server.Port.Number,
				"name":     server.Port.Name,
				"protocol": server.Port.Protocol,
			},
			"hosts": server.Hosts,
		}
		if server.TLS != nil {
			s["tls"] = map[string]interface{}{
				"mode":           server.TLS.Mode,
				"credentialName": server.TLS.CredentialName,
			}
		}
		servers = append(servers, s)
	}

	gateway := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "networking.istio.io/v1beta1",
			"kind":       "Gateway",
			"metadata": map[string]interface{}{
				"name":      config.Name,
				"namespace": config.Namespace,
			},
			"spec": map[string]interface{}{
				"selector": config.Selector,
				"servers":  servers,
			},
		},
	}

	return m.k8sClient.Create(ctx, gateway)
}

// ============================================================================
// SERVICE ENTRY MANAGEMENT
// ============================================================================

// ServiceEntryConfig represents an Istio ServiceEntry
type ServiceEntryConfig struct {
	Name       string   `json:"name"`
	Namespace  string   `json:"namespace"`
	Hosts      []string `json:"hosts"`
	Location   string   `json:"location"` // MESH_EXTERNAL, MESH_INTERNAL
	Resolution string   `json:"resolution"` // NONE, STATIC, DNS
	Ports      []ServicePort `json:"ports"`
	Endpoints  []ServiceEndpoint `json:"endpoints,omitempty"`
}

// ServicePort defines a service port
type ServicePort struct {
	Number   int    `json:"number"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
}

// ServiceEndpoint defines a service endpoint
type ServiceEndpoint struct {
	Address string            `json:"address"`
	Ports   map[string]int    `json:"ports,omitempty"`
	Labels  map[string]string `json:"labels,omitempty"`
}

// CreateServiceEntry creates an Istio ServiceEntry
func (m *IstioMeshManager) CreateServiceEntry(ctx context.Context, config *ServiceEntryConfig) error {
	ports := make([]interface{}, 0)
	for _, port := range config.Ports {
		ports = append(ports, map[string]interface{}{
			"number":   port.Number,
			"name":     port.Name,
			"protocol": port.Protocol,
		})
	}

	spec := map[string]interface{}{
		"hosts":      config.Hosts,
		"location":   config.Location,
		"resolution": config.Resolution,
		"ports":      ports,
	}

	if len(config.Endpoints) > 0 {
		endpoints := make([]interface{}, 0)
		for _, ep := range config.Endpoints {
			endpoints = append(endpoints, map[string]interface{}{
				"address": ep.Address,
				"ports":   ep.Ports,
				"labels":  ep.Labels,
			})
		}
		spec["endpoints"] = endpoints
	}

	se := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "networking.istio.io/v1beta1",
			"kind":       "ServiceEntry",
			"metadata": map[string]interface{}{
				"name":      config.Name,
				"namespace": config.Namespace,
			},
			"spec": spec,
		},
	}

	return m.k8sClient.Create(ctx, se)
}

// Stop halts the mesh manager
func (m *IstioMeshManager) Stop() {
	m.cancel()
}
