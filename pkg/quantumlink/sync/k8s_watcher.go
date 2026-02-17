// Package sync provides Kubernetes state monitoring capabilities
package sync

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
)

// K8sWatcher monitors Kubernetes for pod and node state changes
type K8sWatcher struct {
	mu            sync.RWMutex
	logger        *zap.Logger
	client        kubernetes.Interface
	config        *WatcherConfig

	// Watch state
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup

	// Informers
	podInformer   cache.SharedIndexInformer
	nodeInformer  cache.SharedIndexInformer

	// Event channels
	podEvents     chan *K8sPodEvent
	nodeEvents    chan *K8sNodeEvent
}

// K8sPodEvent represents a Kubernetes pod state change event
type K8sPodEvent struct {
	EventType    K8sEventType `json:"event_type"`
	Timestamp    time.Time    `json:"timestamp"`
	Pod          *K8sPod      `json:"pod"`
	OldStatus    string       `json:"old_status,omitempty"`
	NewStatus    string       `json:"new_status,omitempty"`
}

// K8sNodeEvent represents a Kubernetes node state change event
type K8sNodeEvent struct {
	EventType    K8sEventType `json:"event_type"`
	Timestamp    time.Time    `json:"timestamp"`
	Node         *K8sNode     `json:"node"`
	OldStatus    string       `json:"old_status,omitempty"`
	NewStatus    string       `json:"new_status,omitempty"`
}

// NewK8sWatcher creates a new Kubernetes watcher
func NewK8sWatcher(client kubernetes.Interface, logger *zap.Logger) (*K8sWatcher, error) {
	if client == nil {
		return nil, fmt.Errorf("client cannot be nil")
	}

	return &K8sWatcher{
		client:     client,
		logger:     logger,
		config:     &WatcherConfig{},
		podEvents:  make(chan *K8sPodEvent, 1000),
		nodeEvents: make(chan *K8sNodeEvent, 1000),
	}, nil
}

// Start starts the Kubernetes watcher
func (w *K8sWatcher) Start(ctx context.Context, eventChan chan<- *K8sEvent) error {
	w.ctx, w.cancel = context.WithCancel(ctx)

	// Create pod informer
	w.podInformer = cache.NewSharedIndexInformer(
		&cache.ListWatch{
			ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
				return w.client.CoreV1().Pods(metav1.NamespaceAll).List(ctx, options)
			},
			WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
				return w.client.CoreV1().Pods(metav1.NamespaceAll).Watch(ctx, options)
			},
		},
		&corev1.Pod{},
		time.Minute*10,
		cache.Indexers{},
	)

	// Create node informer
	w.nodeInformer = cache.NewSharedIndexInformer(
		&cache.ListWatch{
			ListFunc: func(options metav1.ListOptions) (runtime.Object, error) {
				return w.client.CoreV1().Nodes().List(ctx, options)
			},
			WatchFunc: func(options metav1.ListOptions) (watch.Interface, error) {
				return w.client.CoreV1().Nodes().Watch(ctx, options)
			},
		},
		&corev1.Node{},
		time.Minute*10,
		cache.Indexers{},
	)

	// Register event handlers
	w.podInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    w.handlePodAdd,
		UpdateFunc: w.handlePodUpdate,
		DeleteFunc: w.handlePodDelete,
	})

	w.nodeInformer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc:    w.handleNodeAdd,
		UpdateFunc: w.handleNodeUpdate,
		DeleteFunc: w.handleNodeDelete,
	})

	// Start informers
	go w.podInformer.Run(w.ctx.Done())
	go w.nodeInformer.Run(w.ctx.Done())

	// Wait for caches to sync
	if !cache.WaitForCacheSync(w.ctx.Done(), w.podInformer.HasSynced, w.nodeInformer.HasSynced) {
		return fmt.Errorf("failed to sync informer caches")
	}

	// Start event forwarder
	w.wg.Add(1)
	go w.forwardEvents(eventChan)

	w.logger.Info("K8s watcher started")
	return nil
}

// Stop stops the Kubernetes watcher
func (w *K8sWatcher) Stop() error {
	w.logger.Info("Stopping K8s watcher")

	w.cancel()

	close(w.podEvents)
	close(w.nodeEvents)

	w.wg.Wait()

	w.logger.Info("K8s watcher stopped")
	return nil
}

// Pod event handlers
func (w *K8sWatcher) handlePodAdd(obj interface{}) {
	pod := obj.(*corev1.Pod)
	k8sPod := w.convertPod(pod)

	w.podEvents <- &K8sPodEvent{
		EventType: K8sEventPodAdded,
		Timestamp: time.Now(),
		Pod:       k8sPod,
		NewStatus: k8sPod.Status,
	}
}

func (w *K8sWatcher) handlePodUpdate(oldObj, newObj interface{}) {
	oldPod := oldObj.(*corev1.Pod)
	newPod := newObj.(*corev1.Pod)

	// Check if status actually changed
	oldStatus := string(oldPod.Status.Phase)
	newStatus := string(newPod.Status.Phase)

	k8sPod := w.convertPod(newPod)

	w.podEvents <- &K8sPodEvent{
		EventType: K8sEventPodUpdated,
		Timestamp: time.Now(),
		Pod:       k8sPod,
		OldStatus: oldStatus,
		NewStatus: newStatus,
	}
}

func (w *K8sWatcher) handlePodDelete(obj interface{}) {
	pod := obj.(*corev1.Pod)
	k8sPod := w.convertPod(pod)

	w.podEvents <- &K8sPodEvent{
		EventType: K8sEventPodDeleted,
		Timestamp: time.Now(),
		Pod:       k8sPod,
		NewStatus: k8sPod.Status,
	}
}

// Node event handlers
func (w *K8sWatcher) handleNodeAdd(obj interface{}) {
	node := obj.(*corev1.Node)
	k8sNode := w.convertNode(node)

	w.nodeEvents <- &K8sNodeEvent{
		EventType: K8sEventNodeAdded,
		Timestamp: time.Now(),
		Node:      k8sNode,
		NewStatus: k8sNode.Status,
	}
}

func (w *K8sWatcher) handleNodeUpdate(oldObj, newObj interface{}) {
	oldNode := oldObj.(*corev1.Node)
	newNode := newObj.(*corev1.Node)

	// Check if status actually changed
	oldReady := w.isNodeReady(oldNode)
	newReady := w.isNodeReady(newNode)

	oldStatus := "NotReady"
	if oldReady {
		oldStatus = "Ready"
	}

	newStatus := "NotReady"
	if newReady {
		newStatus = "Ready"
	}

	k8sNode := w.convertNode(newNode)

	w.nodeEvents <- &K8sNodeEvent{
		EventType: K8sEventNodeUpdated,
		Timestamp: time.Now(),
		Node:      k8sNode,
		OldStatus: oldStatus,
		NewStatus: newStatus,
	}
}

func (w *K8sWatcher) handleNodeDelete(obj interface{}) {
	node := obj.(*corev1.Node)
	k8sNode := w.convertNode(node)

	w.nodeEvents <- &K8sNodeEvent{
		EventType: K8sEventNodeDeleted,
		Timestamp: time.Now(),
		Node:      k8sNode,
		NewStatus: k8sNode.Status,
	}
}

// forwardEvents forwards events to the main event channel
func (w *K8sWatcher) forwardEvents(eventChan chan<- *K8sEvent) {
	defer w.wg.Done()

	for {
		select {
		case podEvent, ok := <-w.podEvents:
			if !ok {
				return
			}
			eventChan <- &K8sEvent{
				EventType: podEvent.EventType,
				Timestamp: podEvent.Timestamp,
				Pod:       podEvent.Pod,
			}

		case nodeEvent, ok := <-w.nodeEvents:
			if !ok {
				return
			}
			eventChan <- &K8sEvent{
				EventType: nodeEvent.EventType,
				Timestamp: nodeEvent.Timestamp,
				Node:      nodeEvent.Node,
			}

		case <-w.ctx.Done():
			return
		}
	}
}

// convertPod converts a Kubernetes Pod to K8sPod
func (w *K8sWatcher) convertPod(pod *corev1.Pod) *K8sPod {
	k8sPod := &K8sPod{
		Name:        pod.Name,
		Namespace:   pod.Namespace,
		UID:         pod.UID,
		Labels:      pod.Labels,
		Annotations: pod.Annotations,
		Phase:       string(pod.Status.Phase),
		NodeName:    pod.Spec.NodeName,
	}

	// Set status
	if pod.Status.Phase == corev1.PodRunning || pod.Status.Phase == corev1.PodSucceeded {
		k8sPod.Status = "running"
	} else if pod.Status.Phase == corev1.PodPending {
		k8sPod.Status = "pending"
	} else if pod.Status.Phase == corev1.PodFailed {
		k8sPod.Status = "failed"
	} else {
		k8sPod.Status = string(pod.Status.Phase)
	}

	// Set start time
	if pod.Status.StartTime != nil {
		startTime := pod.Status.StartTime.Time
		k8sPod.StartTime = &startTime
	}

	// Convert container statuses
	k8sPod.ContainerStatuses = make([]ContainerStatus, len(pod.Status.ContainerStatuses))
	for i, cs := range pod.Status.ContainerStatuses {
		k8sPod.ContainerStatuses[i] = ContainerStatus{
			Name:         cs.Name,
			Ready:        cs.Ready,
			RestartCount: cs.RestartCount,
			Image:        cs.Image,
		}

		// Determine state
		state := "waiting"
		if cs.State.Running != nil {
			state = "running"
		} else if cs.State.Terminated != nil {
			state = "terminated"
		}
		k8sPod.ContainerStatuses[i].State = state
	}

	return k8sPod
}

// convertNode converts a Kubernetes Node to K8sNode
func (w *K8sWatcher) convertNode(node *corev1.Node) *K8sNode {
	k8sNode := &K8sNode{
		Name:          node.Name,
		Labels:        node.Labels,
		Annotations:   node.Annotations,
		Unschedulable: node.Spec.Unschedulable,
	}

	// Set ready status
	ready := w.isNodeReady(node)
	k8sNode.Ready = ready
	if ready {
		k8sNode.Status = "Ready"
	} else {
		k8sNode.Status = "NotReady"
	}

	// Convert allocatable resources
	k8sNode.Allocatable = make(map[string]string)
	for k, v := range node.Status.Allocatable {
		k8sNode.Allocatable[string(k)] = v.String()
	}

	// Convert capacity
	k8sNode.Capacity = make(map[string]string)
	for k, v := range node.Status.Capacity {
		k8sNode.Capacity[string(k)] = v.String()
	}

	// Convert conditions
	k8sNode.Conditions = make([]NodeCondition, len(node.Status.Conditions))
	for i, c := range node.Status.Conditions {
		k8sNode.Conditions[i] = NodeCondition{
			Type:               string(c.Type),
			Status:             string(c.Status),
			Reason:             c.Reason,
			Message:            c.Message,
			LastTransitionTime: c.LastTransitionTime.Time,
		}
	}

	return k8sNode
}

// isNodeReady checks if a node is ready
func (w *K8sWatcher) isNodeReady(node *corev1.Node) bool {
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// GetState returns the current cluster state
func (w *K8sWatcher) GetState() *ClusterState {
	w.mu.RLock()
	defer w.mu.RUnlock()

	state := &ClusterState{
		AvailableGPUs:     100, // Default value - would query GPU metrics in production
		AvailableCPUs:     1000,
		AvailableMemoryMB: 102400,
	}

	// TODO: Query actual cluster state from informer caches
	// This requires proper indexer implementation

	return state
}

// ClusterState represents the current cluster resource state
type ClusterState struct {
	AvailableGPUs     int64         `json:"available_gpus"`
	AvailableCPUs     int64         `json:"available_cpus"`
	AvailableMemoryMB int64         `json:"available_memory_mb"`
	RunningJobs       []*RunningJob `json:"running_jobs,omitempty"`
}

// RunningJob represents a currently running job in the cluster
type RunningJob struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Priority    int32  `json:"priority"`
	Preemptible bool   `json:"preemptible"`
}

// GetPartitions returns available partitions in the cluster
func (w *K8sWatcher) GetPartitions() map[string]bool {
	// TODO: Implement actual partition discovery from node labels
	// For now, return default partitions
	return map[string]bool{
		"default": true,
		"gpu":     true,
		"cpu":     true,
	}
}
