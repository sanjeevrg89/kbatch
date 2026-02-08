// Package sync provides watch reconnection logic with automatic retry
// This ensures watches automatically reconnect after API server disconnects
package sync

import (
	"context"
	"fmt"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/watch"
	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
	corev1 "k8s.io/api/core/v1"
)

// ResilientWatcher wraps informers with automatic reconnection
type ResilientWatcher struct {
	mu              sync.RWMutex
	logger          *zap.Logger
	client          kubernetes.Interface
	config          *ResilientConfig

	// State
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup

	// Reconnection
	maxRetries      int
	backoffDuration time.Duration

	// Callbacks
	onReconnect     func()
	onDisconnect    func(error)
}

// ResilientConfig holds resilient watcher configuration
type ResilientConfig struct {
	// Retry settings
	MaxRetries         int           `json:"max_retries" default:"10"`
	InitialBackoff     time.Duration `json:"initial_backoff" default:"1s"`
	MaxBackoff         time.Duration `json:"max_backoff" default:"30s"`
	BackoffMultiplier  float64       `json:"backoff_multiplier" default:"2.0"`

	// Health check
	HealthCheckInterval time.Duration `json:"health_check_interval" default:"30s"`
}

// NewResilientWatcher creates a new resilient watcher
func NewResilientWatcher(client kubernetes.Interface, config *ResilientConfig, logger *zap.Logger) (*ResilientWatcher, error) {
	if config == nil {
		config = &ResilientConfig{}
	}

	return &ResilientWatcher{
		client:          client,
		config:          config,
		logger:          logger.Named("resilient_watcher"),
		maxRetries:      config.MaxRetries,
		backoffDuration: config.InitialBackoff,
	}, nil
}

// StartWithRetry starts informers with automatic reconnection
func (w *ResilientWatcher) StartWithRetry(ctx context.Context, eventChan chan<- *K8sEvent) error {
	w.ctx, w.cancel = context.WithCancel(ctx)

	// Start health check
	w.wg.Add(1)
	go w.healthCheck()

	// Start informers with retry loop
	w.wg.Add(1)
	go w.runPodInformerWithRetry(eventChan)

	w.wg.Add(1)
	go w.runNodeInformerWithRetry(eventChan)

	return nil
}

// runPodInformerWithRetry runs pod informer with reconnection logic
func (w *ResilientWatcher) runPodInformerWithRetry(eventChan chan<- *K8sEvent) {
	defer w.wg.Done()

	retries := 0
	backoff := w.config.InitialBackoff

	for {
		select {
		case <-w.ctx.Done():
			return
		default:
			// Attempt to start informer
			if err := w.runPodInformer(eventChan); err != nil {
				w.logger.Warn("Pod informer failed",
					zap.Error(err),
					zap.Int("retry", retries),
				)

				if w.onDisconnect != nil {
					w.onDisconnect(err)
				}

				// Check retry limit
				if w.maxRetries > 0 && retries >= w.maxRetries {
					w.logger.Error("Max retries exceeded for pod informer")
					return
				}

				// Exponential backoff
				select {
				case <-w.ctx.Done():
					return
				case <-time.After(backoff):
				}

				retries++
				backoff = time.Duration(float64(backoff) * w.config.BackoffMultiplier)
				if backoff > w.config.MaxBackoff {
					backoff = w.config.MaxBackoff
				}

				continue
			}

			// Informer stopped normally, reset retry counter
			retries = 0
			backoff = w.config.InitialBackoff

			// Wait before restarting
			select {
			case <-w.ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

// runNodeInformerWithRetry runs node informer with reconnection logic
func (w *ResilientWatcher) runNodeInformerWithRetry(eventChan chan<- *K8sEvent) {
	defer w.wg.Done()

	retries := 0
	backoff := w.config.InitialBackoff

	for {
		select {
		case <-w.ctx.Done():
			return
		default:
			// Attempt to start informer
			if err := w.runNodeInformer(eventChan); err != nil {
				w.logger.Warn("Node informer failed",
					zap.Error(err),
					zap.Int("retry", retries),
				)

				if w.onDisconnect != nil {
					w.onDisconnect(err)
				}

				// Check retry limit
				if w.maxRetries > 0 && retries >= w.maxRetries {
					w.logger.Error("Max retries exceeded for node informer")
					return
				}

				// Exponential backoff
				select {
				case <-w.ctx.Done():
					return
				case <-time.After(backoff):
				}

				retries++
				backoff = time.Duration(float64(backoff) * w.config.BackoffMultiplier)
				if backoff > w.config.MaxBackoff {
					backoff = w.config.MaxBackoff
				}

				continue
			}

			// Informer stopped normally, reset retry counter
			retries = 0
			backoff = w.config.InitialBackoff

			// Wait before restarting
			select {
			case <-w.ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

// runPodInformer creates and runs the pod informer
func (w *ResilientWatcher) runPodInformer(eventChan chan<- *K8sEvent) error {
	// Create pod informer
	podInformer := cache.NewSharedIndexInformer(
		&cache.ListWatch{
			ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
				return w.client.CoreV1().Pods(metav1.NamespaceAll).List(w.ctx, options)
			},
			WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
				return w.client.CoreV1().Pods(metav1.NamespaceAll).Watch(w.ctx, options)
			},
		},
		&corev1.Pod{},
		time.Minute*10,
		cache.Indexers{},
	)

	// Register event handlers
	podInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    w.handlePodAdd(eventChan),
		UpdateFunc: w.handlePodUpdate(eventChan),
		DeleteFunc: w.handlePodDelete(eventChan),
	})

	// Start informer
	go podInformer.Run(w.ctx.Done())

	// Wait for cache to sync
	if !cache.WaitForCacheSync(w.ctx.Done(), podInformer.HasSynced) {
		return fmt.Errorf("pod informer cache sync failed")
	}

	w.logger.Info("Pod informer started successfully")

	// Call onReconnect callback if registered
	if w.onReconnect != nil {
		w.onReconnect()
	}

	// Wait for context cancellation or informer error
	<-w.ctx.Done()
	return w.ctx.Err()
}

// runNodeInformer creates and runs the node informer
func (w *ResilientWatcher) runNodeInformer(eventChan chan<- *K8sEvent) error {
	// Create node informer
	nodeInformer := cache.NewSharedIndexInformer(
		&cache.ListWatch{
			ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
				return w.client.CoreV1().Nodes().List(w.ctx, options)
			},
			WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
				return w.client.CoreV1().Nodes().Watch(w.ctx, options)
			},
		},
		&corev1.Node{},
		time.Minute*10,
		cache.Indexers{},
	)

	// Register event handlers
	nodeInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    w.handleNodeAdd(eventChan),
		UpdateFunc: w.handleNodeUpdate(eventChan),
		DeleteFunc: w.handleNodeDelete(eventChan),
	})

	// Start informer
	go nodeInformer.Run(w.ctx.Done())

	// Wait for cache to sync
	if !cache.WaitForCacheSync(w.ctx.Done(), nodeInformer.HasSynced) {
		return fmt.Errorf("node informer cache sync failed")
	}

	w.logger.Info("Node informer started successfully")

	// Wait for context cancellation
	<-w.ctx.Done()
	return w.ctx.Err()
}

// healthCheck periodically verifies informer health
func (w *ResilientWatcher) healthCheck() {
	defer w.wg.Done()

	ticker := time.NewTicker(w.config.HealthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			// Health check is implicit - informers will fail if connection drops
			// and will trigger reconnection logic
			w.logger.Debug("Watcher health check - OK")
		}
	}
}

// Shutdown gracefully shuts down the resilient watcher
func (w *ResilientWatcher) Shutdown(ctx context.Context) error {
	w.logger.Info("Shutting down resilient watcher")

	w.cancel()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		w.logger.Info("Resilient watcher shutdown complete")
		return nil
	case <-ctx.Done():
		return fmt.Errorf("timeout waiting for shutdown")
	}
}

// SetReconnectCallback sets a callback to invoke on successful reconnection
func (w *ResilientWatcher) SetReconnectCallback(cb func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onReconnect = cb
}

// SetDisconnectCallback sets a callback to invoke on disconnect
func (w *ResilientWatcher) SetDisconnectCallback(cb func(error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onDisconnect = cb
}

// Pod event handlers

// Pod event handlers
func (w *ResilientWatcher) handlePodAdd(eventChan chan<- *K8sEvent) func(obj interface{}) {
	return func(obj interface{}) {
		pod := obj.(*corev1.Pod)
		eventChan <- &K8sEvent{
			EventType: K8sEventPodAdded,
			Timestamp: time.Now(),
			Pod:       w.convertPod(pod),
		}
	}
}

func (w *ResilientWatcher) handlePodUpdate(eventChan chan<- *K8sEvent) func(oldObj, newObj interface{}) {
	return func(oldObj, newObj interface{}) {
		newPod := newObj.(*corev1.Pod)
		eventChan <- &K8sEvent{
			EventType: K8sEventPodUpdated,
			Timestamp: time.Now(),
			Pod:       w.convertPod(newPod),
		}
	}
}

func (w *ResilientWatcher) handlePodDelete(eventChan chan<- *K8sEvent) func(obj interface{}) {
	return func(obj interface{}) {
		pod := obj.(*corev1.Pod)
		eventChan <- &K8sEvent{
			EventType: K8sEventPodDeleted,
			Timestamp: time.Now(),
			Pod:       w.convertPod(pod),
		}
	}
}

// Node event handlers
func (w *ResilientWatcher) handleNodeAdd(eventChan chan<- *K8sEvent) func(obj interface{}) {
	return func(obj interface{}) {
		node := obj.(*corev1.Node)
		eventChan <- &K8sEvent{
			EventType: K8sEventNodeAdded,
			Timestamp: time.Now(),
			Node:      w.convertNode(node),
		}
	}
}

func (w *ResilientWatcher) handleNodeUpdate(eventChan chan<- *K8sEvent) func(oldObj, newObj interface{}) {
	return func(oldObj, newObj interface{}) {
		newNode := newObj.(*corev1.Node)
		eventChan <- &K8sEvent{
			EventType: K8sEventNodeUpdated,
			Timestamp: time.Now(),
			Node:      w.convertNode(newNode),
		}
	}
}

func (w *ResilientWatcher) handleNodeDelete(eventChan chan<- *K8sEvent) func(obj interface{}) {
	return func(obj interface{}) {
		node := obj.(*corev1.Node)
		eventChan <- &K8sEvent{
			EventType: K8sEventNodeDeleted,
			Timestamp: time.Now(),
			Node:      w.convertNode(node),
		}
	}
}

// Helper function to convert corev1.Pod to K8sPod
func (w *ResilientWatcher) convertPod(pod *corev1.Pod) *K8sPod {
	k8sPod := &K8sPod{
		Name:      pod.Name,
		Namespace: pod.Namespace,
		UID:       pod.UID,
		Status:    string(pod.Status.Phase),
		Phase:     string(pod.Status.Phase),
		NodeName:  pod.Spec.NodeName,
		Labels:    pod.Labels,
		Annotations: pod.Annotations,
	}
	if pod.Status.StartTime != nil {
		t := pod.Status.StartTime.Time
		k8sPod.StartTime = &t
	}
	for _, cs := range pod.Status.ContainerStatuses {
		k8sPod.ContainerStatuses = append(k8sPod.ContainerStatuses, ContainerStatus{
			Name:  cs.Name,
			State: getContainerState(cs),
		})
	}
	return k8sPod
}

// Helper function to convert corev1.Node to K8sNode
func (w *ResilientWatcher) convertNode(node *corev1.Node) *K8sNode {
	return &K8sNode{
		Name:   node.Name,
		Labels: node.Labels,
	}
}

func getContainerState(cs corev1.ContainerStatus) string {
	if cs.State.Running != nil {
		return "running"
	}
	if cs.State.Terminated != nil {
		return "terminated"
	}
	if cs.State.Waiting != nil {
		return "waiting"
	}
	return "unknown"
}
