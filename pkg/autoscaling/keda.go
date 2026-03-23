// Package autoscaling provides KEDA (Kubernetes Event-Driven Autoscaling) support.
package autoscaling

// KEDAManager manages KEDA ScaledObjects for inference workloads.
type KEDAManager struct {
	namespace    string
	defaultMin   *int32
	defaultMax   int32
	cooldownSec  int32
	pollInterval int32
}

// KEDAConfig configures the KEDA manager.
type KEDAConfig struct {
	Namespace       string `json:"namespace"`
	DefaultMin      *int32 `json:"defaultMin,omitempty"`
	DefaultMax      int32  `json:"defaultMax"`
	CooldownSeconds int32  `json:"cooldownSeconds"`
	PollInterval    int32  `json:"pollInterval"`
}

// NewKEDAManager creates a new KEDA manager.
func NewKEDAManager(config *KEDAConfig) *KEDAManager {
	if config == nil {
		config = &KEDAConfig{
			Namespace:       "default",
			DefaultMax:      10,
			CooldownSeconds: 300,
			PollInterval:    30,
		}
	}

	return &KEDAManager{
		namespace:    config.Namespace,
		defaultMin:   config.DefaultMin,
		defaultMax:   config.DefaultMax,
		cooldownSec:  config.CooldownSeconds,
		pollInterval: config.PollInterval,
	}
}
