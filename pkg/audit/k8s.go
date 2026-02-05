package audit

import (
	"context"
	"fmt"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"go.uber.org/zap"
)

// KubernetesWatcher watches Kubernetes events for audit logging
type KubernetesWatcher struct {
	clientset  *kubernetes.Clientset
	logger     Logger
	zapLogger  *zap.Logger
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	config     *K8sAuditConfig
	metrics    *K8sMetrics
}

// K8sAuditConfig represents Kubernetes audit configuration
type K8sAuditConfig struct {
	Namespaces       []string      `json:"namespaces"`
	WatchPods        bool          `json:"watch_pods"`
	WatchServices    bool          `json:"watch_services"`
	WatchConfigMaps  bool          `json:"watch_configmaps"`
	WatchSecrets     bool          `json:"watch_secrets"`
	WatchEvents      bool          `json:"watch_events"`
	WatchNodes       bool          `json:"watch_nodes"`
	RetryInterval    time.Duration `json:"retry_interval"`
	ClusterID        string        `json:"cluster_id"`
}

// K8sMetrics tracks Kubernetes audit metrics
type K8sMetrics struct {
	mu              sync.RWMutex
	eventsWatched    int64
	eventsLogged     int64
	eventsFailed     int64
	restartCount     int64
	lastEventTime    time.Time
}

// NewKubernetesWatcher creates a new Kubernetes watcher
func NewKubernetesWatcher(config *K8sAuditConfig, logger Logger, zapLogger *zap.Logger) (*KubernetesWatcher, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}
	if logger == nil {
		return nil, fmt.Errorf("logger cannot be nil")
	}

	// Set defaults
	if config.RetryInterval == 0 {
		config.RetryInterval = 30 * time.Second
	}

	// Create Kubernetes client
	clientset, err := createKubernetesClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	watcher := &KubernetesWatcher{
		clientset: clientset,
		logger:    logger,
		zapLogger: zapLogger,
		ctx:       ctx,
		cancel:    cancel,
		config:    config,
		metrics:   &K8sMetrics{},
	}

	return watcher, nil
}

// Start starts watching Kubernetes events
func (kw *KubernetesWatcher) Start() error {
	kw.zapLogger.Info("Starting Kubernetes audit watcher")

	// Start watchers
	if kw.config.WatchPods {
		kw.wg.Add(1)
		go kw.watchPods()
	}

	if kw.config.WatchServices {
		kw.wg.Add(1)
		go kw.watchServices()
	}

	if kw.config.WatchConfigMaps {
		kw.wg.Add(1)
		go kw.watchConfigMaps()
	}

	if kw.config.WatchSecrets {
		kw.wg.Add(1)
		go kw.watchSecrets()
	}

	if kw.config.WatchEvents {
		kw.wg.Add(1)
		go kw.watchEvents()
	}

	if kw.config.WatchNodes {
		kw.wg.Add(1)
		go kw.watchNodes()
	}

	return nil
}

// Stop stops watching Kubernetes events
func (kw *KubernetesWatcher) Stop() {
	kw.zapLogger.Info("Stopping Kubernetes audit watcher")
	kw.cancel()
	kw.wg.Wait()
}

// watchPods watches pod events
func (kw *KubernetesWatcher) watchPods() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchPodsInternal(); err != nil {
				kw.zapLogger.Error("Error watching pods", zap.Error(err))
				kw.metrics.mu.Lock()
				kw.metrics.restartCount++
				kw.metrics.mu.Unlock()
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchPodsInternal() error {
	namespaces := kw.config.Namespaces
	if len(namespaces) == 0 {
		namespaces = []string{""}
	}

	for _, ns := range namespaces {
		watcher, err := kw.clientset.CoreV1().Pods(ns).Watch(kw.ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("failed to watch pods in namespace %s: %w", ns, err)
		}
		defer watcher.Stop()

		kw.zapLogger.Info("Watching pods", zap.String("namespace", ns))

		for {
			select {
			case <-kw.ctx.Done():
				return nil
			case event, ok := <-watcher.ResultChan():
				if !ok {
					return fmt.Errorf("watcher channel closed")
				}

				kw.metrics.mu.Lock()
				kw.metrics.eventsWatched++
				kw.metrics.lastEventTime = time.Now()
				kw.metrics.mu.Unlock()

				pod, ok := event.Object.(*corev1.Pod)
				if !ok {
					continue
				}

				auditEvent := kw.createPodAuditEvent(event.Type, pod)
				if auditEvent != nil {
					if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
						kw.zapLogger.Error("Failed to log pod event", zap.Error(err))
						kw.metrics.mu.Lock()
						kw.metrics.eventsFailed++
						kw.metrics.mu.Unlock()
					} else {
						kw.metrics.mu.Lock()
						kw.metrics.eventsLogged++
						kw.metrics.mu.Unlock()
					}
				}
			}
		}
	}
}

// createPodAuditEvent creates an audit event from a pod event
func (kw *KubernetesWatcher) createPodAuditEvent(eventType watch.EventType, pod *corev1.Pod) *AuditEvent {
	var auditEventType EventType
	var severity EventSeverity
	var result EventResult
	var message string

	switch eventType {
	case watch.Added:
		auditEventType = PodCreate
		severity = SeverityInfo
		result = ResultSuccess
		message = fmt.Sprintf("Pod created: %s/%s", pod.Namespace, pod.Name)
	case watch.Modified:
		auditEventType = PodUpdate
		severity = SeverityInfo
		result = ResultSuccess
		message = fmt.Sprintf("Pod updated: %s/%s", pod.Namespace, pod.Name)
	case watch.Deleted:
		auditEventType = PodDelete
		severity = SeverityWarning
		result = ResultSuccess
		message = fmt.Sprintf("Pod deleted: %s/%s", pod.Namespace, pod.Name)
	case watch.Error:
		auditEventType = PodUpdate
		severity = SeverityError
		result = ResultFailure
		message = fmt.Sprintf("Pod error: %s/%s", pod.Namespace, pod.Name)
	default:
		return nil
	}

	event := &AuditEvent{
		Timestamp:      time.Now().UTC(),
		EventType:      auditEventType,
		Severity:       severity,
		Result:         result,
		Message:        message,
		ResourceID:     pod.Name,
		ResourceType:   "pod",
		ClusterID:      kw.config.ClusterID,
		NodeID:         pod.Spec.NodeName,
		Namespace:      pod.Namespace,
		Metadata: map[string]string{
			"pod_phase":           string(pod.Status.Phase),
			"pod_ip":              pod.Status.PodIP,
			"host_ip":             pod.Status.HostIP,
			"restart_policy":      string(pod.Spec.RestartPolicy),
			"qos_class":           string(pod.Status.QOSClass),
			"uid":                 string(pod.UID),
			"resource_version":    pod.ResourceVersion,
		},
	}

	// Add pod labels
	if len(pod.Labels) > 0 {
		for k, v := range pod.Labels {
			event.Metadata["label_"+k] = v
		}
	}

	// Check for failures
	if pod.Status.Phase == corev1.PodFailed {
		severity = SeverityError
		message = fmt.Sprintf("Pod failed: %s/%s - %s", pod.Namespace, pod.Name, getPodFailureMessage(pod))
	} else if pod.Status.Phase == corev1.PodPending {
		severity = SeverityWarning
		message = fmt.Sprintf("Pod pending: %s/%s", pod.Namespace, pod.Name)
	}

	// Add container information
	if len(pod.Status.ContainerStatuses) > 0 {
		var waiting, running, terminated int
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.State.Waiting != nil {
				waiting++
			}
			if cs.State.Running != nil {
				running++
			}
			if cs.State.Terminated != nil {
				terminated++
			}
		}
		event.Metadata["containers_waiting"] = fmt.Sprintf("%d", waiting)
		event.Metadata["containers_running"] = fmt.Sprintf("%d", running)
		event.Metadata["containers_terminated"] = fmt.Sprintf("%d", terminated)
	}

	return event
}

// watchServices watches service events
func (kw *KubernetesWatcher) watchServices() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchServicesInternal(); err != nil {
				kw.zapLogger.Error("Error watching services", zap.Error(err))
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchServicesInternal() error {
	namespaces := kw.config.Namespaces
	if len(namespaces) == 0 {
		namespaces = []string{""}
	}

	for _, ns := range namespaces {
		watcher, err := kw.clientset.CoreV1().Services(ns).Watch(kw.ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("failed to watch services in namespace %s: %w", ns, err)
		}
		defer watcher.Stop()

		kw.zapLogger.Info("Watching services", zap.String("namespace", ns))

		for {
			select {
			case <-kw.ctx.Done():
				return nil
			case event, ok := <-watcher.ResultChan():
				if !ok {
					return fmt.Errorf("watcher channel closed")
				}

				service, ok := event.Object.(*corev1.Service)
				if !ok {
					continue
				}

				auditEvent := kw.createServiceAuditEvent(event.Type, service)
				if auditEvent != nil {
					if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
						kw.zapLogger.Error("Failed to log service event", zap.Error(err))
					}
				}
			}
		}
	}
}

func (kw *KubernetesWatcher) createServiceAuditEvent(eventType watch.EventType, service *corev1.Service) *AuditEvent {
	var auditEventType EventType
	var message string

	switch eventType {
	case watch.Added:
		auditEventType = ServiceCreate
		message = fmt.Sprintf("Service created: %s/%s", service.Namespace, service.Name)
	case watch.Deleted:
		auditEventType = ServiceDelete
		message = fmt.Sprintf("Service deleted: %s/%s", service.Namespace, service.Name)
	default:
		return nil
	}

	return &AuditEvent{
		Timestamp:    time.Now().UTC(),
		EventType:    auditEventType,
		Severity:     SeverityInfo,
		Result:       ResultSuccess,
		Message:      message,
		ResourceID:   service.Name,
		ResourceType: "service",
		ClusterID:    kw.config.ClusterID,
		Namespace:    service.Namespace,
		Metadata: map[string]string{
			"service_type": string(service.Spec.Type),
			"cluster_ip":   service.Spec.ClusterIP,
			"uid":          string(service.UID),
		},
	}
}

// watchConfigMaps watches ConfigMap events
func (kw *KubernetesWatcher) watchConfigMaps() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchConfigMapsInternal(); err != nil {
				kw.zapLogger.Error("Error watching configmaps", zap.Error(err))
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchConfigMapsInternal() error {
	namespaces := kw.config.Namespaces
	if len(namespaces) == 0 {
		namespaces = []string{""}
	}

	for _, ns := range namespaces {
		watcher, err := kw.clientset.CoreV1().ConfigMaps(ns).Watch(kw.ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("failed to watch configmaps in namespace %s: %w", ns, err)
		}
		defer watcher.Stop()

		kw.zapLogger.Info("Watching configmaps", zap.String("namespace", ns))

		for {
			select {
			case <-kw.ctx.Done():
				return nil
			case event, ok := <-watcher.ResultChan():
				if !ok {
					return fmt.Errorf("watcher channel closed")
				}

				cm, ok := event.Object.(*corev1.ConfigMap)
				if !ok {
					continue
				}

				auditEvent := &AuditEvent{
					Timestamp:    time.Now().UTC(),
					EventType:    ConfigMapUpdate,
					Severity:     SeverityInfo,
					Result:       ResultSuccess,
					Message:      fmt.Sprintf("ConfigMap updated: %s/%s", cm.Namespace, cm.Name),
					ResourceID:   cm.Name,
					ResourceType: "configmap",
					ClusterID:    kw.config.ClusterID,
					Namespace:    cm.Namespace,
					Metadata: map[string]string{
						"uid": string(cm.UID),
					},
				}

				if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
					kw.zapLogger.Error("Failed to log configmap event", zap.Error(err))
				}
			}
		}
	}
}

// watchSecrets watches Secret events
func (kw *KubernetesWatcher) watchSecrets() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchSecretsInternal(); err != nil {
				kw.zapLogger.Error("Error watching secrets", zap.Error(err))
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchSecretsInternal() error {
	namespaces := kw.config.Namespaces
	if len(namespaces) == 0 {
		namespaces = []string{""}
	}

	for _, ns := range namespaces {
		watcher, err := kw.clientset.CoreV1().Secrets(ns).Watch(kw.ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("failed to watch secrets in namespace %s: %w", ns, err)
		}
		defer watcher.Stop()

		kw.zapLogger.Info("Watching secrets", zap.String("namespace", ns))

		for {
			select {
			case <-kw.ctx.Done():
				return nil
			case event, ok := <-watcher.ResultChan():
				if !ok {
					return fmt.Errorf("watcher channel closed")
				}

				secret, ok := event.Object.(*corev1.Secret)
				if !ok {
					continue
				}

				// Log secret access events
				auditEvent := &AuditEvent{
					Timestamp:    time.Now().UTC(),
					EventType:    SecretAccess,
					Severity:     SeverityWarning,
					Result:       ResultSuccess,
					Message:      fmt.Sprintf("Secret accessed: %s/%s", secret.Namespace, secret.Name),
					ResourceID:   secret.Name,
					ResourceType: "secret",
					ClusterID:    kw.config.ClusterID,
					Namespace:    secret.Namespace,
					Metadata: map[string]string{
						"secret_type": secret.Type,
						"uid":         string(secret.UID),
					},
				}

				if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
					kw.zapLogger.Error("Failed to log secret event", zap.Error(err))
				}
			}
		}
	}
}

// watchEvents watches Kubernetes events
func (kw *KubernetesWatcher) watchEvents() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchEventsInternal(); err != nil {
				kw.zapLogger.Error("Error watching events", zap.Error(err))
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchEventsInternal() error {
	namespaces := kw.config.Namespaces
	if len(namespaces) == 0 {
		namespaces = []string{""}
	}

	for _, ns := range namespaces {
		watcher, err := kw.clientset.CoreV1().Events(ns).Watch(kw.ctx, metav1.ListOptions{})
		if err != nil {
			return fmt.Errorf("failed to watch events in namespace %s: %w", ns, err)
		}
		defer watcher.Stop()

		kw.zapLogger.Info("Watching kubernetes events", zap.String("namespace", ns))

		for {
			select {
			case <-kw.ctx.Done():
				return nil
			case event, ok := <-watcher.ResultChan():
				if !ok {
					return fmt.Errorf("watcher channel closed")
				}

				k8sEvent, ok := event.Object.(*corev1.Event)
				if !ok {
					continue
				}

				// Only log warning and error events
				if k8sEvent.Type == corev1.EventTypeWarning || k8sEvent.Type == corev1.EventTypeError {
					auditEvent := &AuditEvent{
						Timestamp:    k8sEvent.LastTimestamp.Time,
						EventType:    SecurityAlert,
						Severity:     SeverityWarning,
						Result:       ResultSuccess,
						Message:      fmt.Sprintf("Kubernetes Event: %s - %s", k8sEvent.Reason, k8sEvent.Message),
						ResourceID:   k8sEvent.InvolvedObject.Name,
						ResourceType: string(k8sEvent.InvolvedObject.Kind),
						ClusterID:    kw.config.ClusterID,
						Namespace:    k8sEvent.InvolvedObject.Namespace,
						Metadata: map[string]string{
							"event_type":  k8sEvent.Type,
							"reason":      k8sEvent.Reason,
							"source":      k8sEvent.Source.Component,
							"count":       fmt.Sprintf("%d", k8sEvent.Count),
							"first_time":  k8sEvent.FirstTimestamp.String(),
							"last_time":   k8sEvent.LastTimestamp.String(),
						},
					}

					if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
						kw.zapLogger.Error("Failed to log kubernetes event", zap.Error(err))
					}
				}
			}
		}
	}
}

// watchNodes watches node events
func (kw *KubernetesWatcher) watchNodes() {
	defer kw.wg.Done()

	for {
		select {
		case <-kw.ctx.Done():
			return
		default:
			if err := kw.watchNodesInternal(); err != nil {
				kw.zapLogger.Error("Error watching nodes", zap.Error(err))
				time.Sleep(kw.config.RetryInterval)
			}
		}
	}
}

func (kw *KubernetesWatcher) watchNodesInternal() error {
	watcher, err := kw.clientset.CoreV1().Nodes().Watch(kw.ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("failed to watch nodes: %w", err)
	}
	defer watcher.Stop()

	kw.zapLogger.Info("Watching nodes")

	for {
		select {
		case <-kw.ctx.Done():
			return nil
		case event, ok := <-watcher.ResultChan():
			if !ok {
				return fmt.Errorf("watcher channel closed")
			}

			node, ok := event.Object.(*corev1.Node)
			if !ok {
				continue
			}

			severity := SeverityInfo
			if event.Type == watch.Deleted {
				severity = SeverityWarning
			}

			auditEvent := &AuditEvent{
				Timestamp:    time.Now().UTC(),
				EventType:    PodUpdate, // Reuse existing event type
				Severity:     severity,
				Result:       ResultSuccess,
				Message:      fmt.Sprintf("Node %s: %s", event.Type, node.Name),
				ResourceID:   node.Name,
				ResourceType: "node",
				ClusterID:    kw.config.ClusterID,
				NodeID:       node.Name,
				Metadata: map[string]string{
					"event_type": string(event.Type),
					"uid":        string(node.UID),
				},
			}

			// Check node conditions
			for _, cond := range node.Status.Conditions {
				if cond.Type == corev1.NodeReady && cond.Status != corev1.ConditionTrue {
					auditEvent.Severity = SeverityWarning
					auditEvent.Message = fmt.Sprintf("Node not ready: %s - %s", node.Name, cond.Reason)
				}
			}

			if err := kw.logger.LogEventAsync(kw.ctx, auditEvent); err != nil {
				kw.zapLogger.Error("Failed to log node event", zap.Error(err))
			}
		}
	}
}

// GetMetrics returns current metrics
func (kw *KubernetesWatcher) GetMetrics() *K8sMetrics {
	kw.metrics.mu.RLock()
	defer kw.metrics.mu.RUnlock()

	return &K8sMetrics{
		eventsWatched: kw.metrics.eventsWatched,
		eventsLogged:  kw.metrics.eventsLogged,
		eventsFailed:  kw.metrics.eventsFailed,
		restartCount:  kw.metrics.restartCount,
		lastEventTime: kw.metrics.lastEventTime,
	}
}

// createKubernetesClient creates a Kubernetes client
func createKubernetesClient() (*kubernetes.Clientset, error) {
	// Try in-cluster config first
	config, err := rest.InClusterConfig()
	if err != nil {
		// Fall back to kubeconfig
		kubeconfig := clientcmd.NewDefaultClientConfigLoadingRules().GetDefaultFilename()
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("failed to create Kubernetes config: %w", err)
		}
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes clientset: %w", err)
	}

	return clientset, nil
}

// getPodFailureMessage extracts failure message from pod
func getPodFailureMessage(pod *corev1.Pod) string {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
			return fmt.Sprintf("Container %s terminated with exit code %d: %s",
				cs.Name, cs.State.Terminated.ExitCode, cs.State.Terminated.Message)
		}
		if cs.State.Waiting != nil {
			return fmt.Sprintf("Container %s waiting: %s", cs.Name, cs.State.Waiting.Message)
		}
	}
	if pod.Status.Message != "" {
		return pod.Status.Message
	}
	return "Unknown failure reason"
}
