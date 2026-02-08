package audit

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

// SIEMIntegration handles integration with various SIEM platforms
type SIEMIntegration struct {
	config    *SIEMConfig
	client    *http.Client
	logger    *zap.Logger
	eventChan chan *AuditEvent
	wg        sync.WaitGroup
	ctx       context.Context
	cancel    context.CancelFunc
	metrics   *SIEMMetrics
}

// SIEMMetrics tracks SIEM integration metrics
type SIEMMetrics struct {
	mu            sync.RWMutex
	eventsSent    int64
	eventsFailed  int64
	totalLatency  time.Duration
	lastSentTime  time.Time
}

// NewSIEMIntegration creates a new SIEM integration
func NewSIEMIntegration(config *SIEMConfig, logger *zap.Logger) (*SIEMIntegration, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: config.Timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: false,
			},
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 10,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	// Set defaults
	if config.BatchSize == 0 {
		config.BatchSize = 100
	}
	if config.Timeout == 0 {
		config.Timeout = 30 * time.Second
	}

	ctx, cancel := context.WithCancel(context.Background())

	integration := &SIEMIntegration{
		config:    config,
		client:    client,
		logger:    logger,
		eventChan: make(chan *AuditEvent, 10000),
		ctx:       ctx,
		cancel:    cancel,
		metrics:   &SIEMMetrics{},
	}

	// Start background worker
	integration.wg.Add(1)
	go integration.processEvents()

	return integration, nil
}

// SendEvent sends a single event to the SIEM platform
func (s *SIEMIntegration) SendEvent(ctx context.Context, event *AuditEvent) error {
	startTime := time.Now()

	var payload interface{}
	var err error

	switch s.config.Format {
	case SIEMFormatElasticsearch:
		payload, err = s.formatForElasticsearch(event)
	case SIEMFormatSplunk:
		payload, err = s.formatForSplunk(event)
	case SIEMFormatCloudWatch:
		payload, err = s.formatForCloudWatch(event)
	case SIEMFormatFluentd:
		payload, err = s.formatForFluentd(event)
	case SIEMFormatSyslog:
		payload, err = s.formatForSyslog(event)
	default:
		return fmt.Errorf("unsupported SIEM format: %s", s.config.Format)
	}

	if err != nil {
		return fmt.Errorf("failed to format event: %w", err)
	}

	if err := s.sendPayload(ctx, payload); err != nil {
		s.updateMetrics(false, time.Since(startTime))
		return fmt.Errorf("failed to send payload: %w", err)
	}

	s.updateMetrics(true, time.Since(startTime))
	return nil
}

// SendEventAsync sends an event asynchronously
func (s *SIEMIntegration) SendEventAsync(event *AuditEvent) <-chan error {
	errChan := make(chan error, 1)

	go func() {
		defer close(errChan)
		select {
		case s.eventChan <- event:
			errChan <- nil
		case <-s.ctx.Done():
			errChan <- s.ctx.Err()
		case <-time.After(5 * time.Second):
			errChan <- fmt.Errorf("timeout sending to SIEM")
		}
	}()

	return errChan
}

// Close closes the SIEM integration
func (s *SIEMIntegration) Close() error {
	s.cancel()
	close(s.eventChan)
	s.wg.Wait()
	return nil
}

// processEvents processes events from the channel
func (s *SIEMIntegration) processEvents() {
	defer s.wg.Done()

	batch := make([]*AuditEvent, 0, s.config.BatchSize)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	flushBatch := func() {
		if len(batch) == 0 {
			return
		}

		ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
		defer cancel()

		if err := s.sendBatch(ctx, batch); err != nil {
			s.logger.Error("Failed to send SIEM batch",
				zap.Int("batch_size", len(batch)),
				zap.Error(err))
		}

		batch = batch[:0]
	}

	for {
		select {
		case event, ok := <-s.eventChan:
			if !ok {
				flushBatch()
				return
			}
			batch = append(batch, event)
			if len(batch) >= s.config.BatchSize {
				flushBatch()
			}

		case <-ticker.C:
			flushBatch()

		case <-s.ctx.Done():
			flushBatch()
			return
		}
	}
}

// sendBatch sends a batch of events
func (s *SIEMIntegration) sendBatch(ctx context.Context, events []*AuditEvent) error {
	var payload interface{}
	var err error

	switch s.config.Format {
	case SIEMFormatElasticsearch:
		payload, err = s.formatBatchForElasticsearch(events)
	case SIEMFormatSplunk:
		payload, err = s.formatBatchForSplunk(events)
	case SIEMFormatCloudWatch:
		payload, err = s.formatBatchForCloudWatch(events)
	case SIEMFormatFluentd:
		payload, err = s.formatBatchForFluentd(events)
	default:
		// For formats that don't support batching, send individually
		for _, event := range events {
			if err := s.SendEvent(ctx, event); err != nil {
				return err
			}
		}
		return nil
	}

	if err != nil {
		return err
	}

	return s.sendPayload(ctx, payload)
}

// sendPayload sends a payload to the SIEM endpoint
func (s *SIEMIntegration) sendPayload(ctx context.Context, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.config.Endpoint, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	if s.config.Token != "" {
		switch s.config.Format {
		case SIEMFormatElasticsearch:
			req.Header.Set("Authorization", "Bearer "+s.config.Token)
		case SIEMFormatSplunk:
			req.Header.Set("Authorization", "Splunk "+s.config.Token)
		case SIEMFormatCloudWatch:
			// AWS signature would be added here
			req.Header.Set("X-Amz-Security-Token", s.config.Token)
		}
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

// Elasticsearch formatting
func (s *SIEMIntegration) formatForElasticsearch(event *AuditEvent) (interface{}, error) {
	doc := map[string]interface{}{
		"@timestamp":   event.Timestamp.Format(time.RFC3339Nano),
		"event_type":   string(event.EventType),
		"severity":     string(event.Severity),
		"result":       string(event.Result),
		"user_id":      event.UserID,
		"username":     event.Username,
		"resource_id":  event.ResourceID,
		"resource_type": event.ResourceType,
		"action":       event.Action,
		"ip_address":   event.IPAddress,
		"user_agent":   event.UserAgent,
		"request_id":   event.RequestID,
		"message":      event.Message,
		"cluster_id":   event.ClusterID,
		"node_id":      event.NodeID,
		"namespace":    event.Namespace,
		"duration_ms":  event.Duration.Milliseconds(),
	}

	if event.Details != nil {
		doc["details"] = event.Details
	}
	if event.Metadata != nil {
		doc["metadata"] = event.Metadata
	}
	if event.Signature != "" {
		doc["signature"] = event.Signature
	}
	if event.EventHash != "" {
		doc["event_hash"] = event.EventHash
	}

	return map[string]interface{}{
		"index": s.config.Index,
		"doc":   doc,
	}, nil
}

func (s *SIEMIntegration) formatBatchForElasticsearch(events []*AuditEvent) (interface{}, error) {
	batch := make([]map[string]interface{}, 0, len(events))

	for _, event := range events {
		doc, err := s.formatForElasticsearch(event)
		if err != nil {
			continue
		}

		indexOp := map[string]interface{}{
			"index": map[string]interface{}{
				"_index": s.config.Index,
				"_id":    event.ID,
			},
		}
		batch = append(batch, indexOp)
		batch = append(batch, doc.(map[string]interface{}))
	}

	return batch, nil
}

// Splunk formatting
func (s *SIEMIntegration) formatForSplunk(event *AuditEvent) (interface{}, error) {
	doc := map[string]interface{}{
		"time":       event.Timestamp.Unix(),
		"event":      event.Message,
		"host":       event.NodeID,
		"source":     s.config.Source,
		"sourcetype": s.config.Sourcetype,
		"index":      s.config.Index,
	}

	fields := map[string]interface{}{
		"event_type":    string(event.EventType),
		"severity":      string(event.Severity),
		"result":        string(event.Result),
		"user_id":       event.UserID,
		"username":      event.Username,
		"resource_id":   event.ResourceID,
		"resource_type": event.ResourceType,
		"action":        event.Action,
		"ip_address":    event.IPAddress,
		"request_id":    event.RequestID,
		"cluster_id":    event.ClusterID,
		"node_id":       event.NodeID,
		"namespace":     event.Namespace,
	}

	if event.Details != nil {
		fields["details"] = event.Details
	}
	if event.Metadata != nil {
		for k, v := range event.Metadata {
			fields[k] = v
		}
	}

	doc["fields"] = fields
	return doc, nil
}

func (s *SIEMIntegration) formatBatchForSplunk(events []*AuditEvent) (interface{}, error) {
	batch := make([]map[string]interface{}, 0, len(events))

	for _, event := range events {
		doc, err := s.formatForSplunk(event)
		if err != nil {
			continue
		}
		batch = append(batch, doc.(map[string]interface{}))
	}

	return batch, nil
}

// CloudWatch formatting
func (s *SIEMIntegration) formatForCloudWatch(event *AuditEvent) (interface{}, error) {
	logEvent := map[string]interface{}{
		"timestamp": event.Timestamp.UnixMilli(),
		"message":   event.Message,
	}

	// Add structured data
	details := map[string]interface{}{
		"event_type":    string(event.EventType),
		"severity":      string(event.Severity),
		"result":        string(event.Result),
		"user_id":       event.UserID,
		"username":      event.Username,
		"resource_id":   event.ResourceID,
		"resource_type": event.ResourceType,
		"action":        event.Action,
		"ip_address":    event.IPAddress,
		"request_id":    event.RequestID,
		"cluster_id":    event.ClusterID,
		"node_id":       event.NodeID,
		"namespace":     event.Namespace,
	}

	if event.Details != nil {
		details["details"] = event.Details
	}
	if event.Metadata != nil {
		for k, v := range event.Metadata {
			details[k] = v
		}
	}

	logEvent["structured"] = details

	return map[string]interface{}{
		"logGroupName":  s.config.Index,
		"logStreamName": event.ClusterID,
		"logEvents":     []map[string]interface{}{logEvent},
	}, nil
}

func (s *SIEMIntegration) formatBatchForCloudWatch(events []*AuditEvent) (interface{}, error) {
	logEvents := make([]map[string]interface{}, 0, len(events))

	for _, event := range events {
		logEvent := map[string]interface{}{
			"timestamp": event.Timestamp.UnixMilli(),
			"message":   event.Message,
		}

		details := map[string]interface{}{
			"event_type":    string(event.EventType),
			"severity":      string(event.Severity),
			"result":        string(event.Result),
			"user_id":       event.UserID,
			"username":      event.Username,
			"resource_id":   event.ResourceID,
			"resource_type": event.ResourceType,
			"action":        event.Action,
			"ip_address":    event.IPAddress,
			"request_id":    event.RequestID,
			"cluster_id":    event.ClusterID,
			"node_id":       event.NodeID,
			"namespace":     event.Namespace,
		}

		if event.Details != nil {
			details["details"] = event.Details
		}
		if event.Metadata != nil {
			for k, v := range event.Metadata {
				details[k] = v
			}
		}

		logEvent["structured"] = details
		logEvents = append(logEvents, logEvent)
	}

	return map[string]interface{}{
		"logGroupName":  s.config.Index,
		"logStreamName": events[0].ClusterID,
		"logEvents":     logEvents,
	}, nil
}

// Fluentd formatting
func (s *SIEMIntegration) formatForFluentd(event *AuditEvent) (interface{}, error) {
	doc := map[string]interface{}{
		"timestamp":      event.Timestamp.Format(time.RFC3339Nano),
		"event_type":     string(event.EventType),
		"severity":       string(event.Severity),
		"result":         string(event.Result),
		"user_id":        event.UserID,
		"username":       event.Username,
		"resource_id":    event.ResourceID,
		"resource_type":  event.ResourceType,
		"action":         event.Action,
		"ip_address":     event.IPAddress,
		"user_agent":     event.UserAgent,
		"request_id":     event.RequestID,
		"message":        event.Message,
		"cluster_id":     event.ClusterID,
		"node_id":        event.NodeID,
		"namespace":      event.Namespace,
		"duration_ms":    event.Duration.Milliseconds(),
	}

	if event.Details != nil {
		doc["details"] = event.Details
	}
	if event.Metadata != nil {
		for k, v := range event.Metadata {
			doc[k] = v
		}
	}
	if event.Signature != "" {
		doc["signature"] = event.Signature
	}
	if event.EventHash != "" {
		doc["event_hash"] = event.EventHash
	}

	return map[string]interface{}{
		"tag":     "audit.event",
		"record":  doc,
	}, nil
}

func (s *SIEMIntegration) formatBatchForFluentd(events []*AuditEvent) (interface{}, error) {
	records := make([]map[string]interface{}, 0, len(events))

	for _, event := range events {
		doc, err := s.formatForFluentd(event)
		if err != nil {
			continue
		}
		records = append(records, doc.(map[string]interface{}))
	}

	return records, nil
}

// Syslog formatting
func (s *SIEMIntegration) formatForSyslog(event *AuditEvent) (interface{}, error) {
	// RFC5424 format
	priority := 14 // Info (14) = Facility (1) + Severity (6)
	switch event.Severity {
	case SeverityCritical:
		priority = 2 // Critical (2) = Facility (1) + Severity (0)
	case SeverityError:
		priority = 3 // Error (3) = Facility (1) + Severity (1)
	case SeverityWarning:
		priority = 4 // Warning (4) = Facility (1) + Severity (2)
	}

	msg := fmt.Sprintf("<%d>%s %s %s[%d]: %s user=%s resource=%s result=%s",
		priority,
		event.Timestamp.Format(time.RFC3339),
		event.NodeID,
		"quantumhpc",
		0,
		event.Message,
		event.Username,
		event.ResourceID,
		event.Result,
	)

	return msg, nil
}

// updateMetrics updates SIEM metrics
func (s *SIEMIntegration) updateMetrics(success bool, latency time.Duration) {
	s.metrics.mu.Lock()
	defer s.metrics.mu.Unlock()

	if success {
		s.metrics.eventsSent++
	} else {
		s.metrics.eventsFailed++
	}
	s.metrics.totalLatency += latency
	s.metrics.lastSentTime = time.Now()
}

// GetMetrics returns current metrics
func (s *SIEMIntegration) GetMetrics() *SIEMMetrics {
	s.metrics.mu.RLock()
	defer s.metrics.mu.RUnlock()

	return &SIEMMetrics{
		eventsSent:   s.metrics.eventsSent,
		eventsFailed: s.metrics.eventsFailed,
		totalLatency: s.metrics.totalLatency,
		lastSentTime: s.metrics.lastSentTime,
	}
}
