package events

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/nats-io/nkeys"
)

// EventBus provides a high-level interface for event-driven communication.
// It wraps NATS JetStream with Quantum-specific semantics.
type EventBus interface {
	// Publish sends an event to subscribers
	Publish(ctx context.Context, event *Event, opts *PublishOptions) (*PublishResult, error)

	// Subscribe creates a subscription to events matching the filter
	Subscribe(ctx context.Context, opts *SubscriptionOptions, handler EventHandler) (Subscription, error)

	// Request sends an event and waits for a response (request-reply pattern)
	Request(ctx context.Context, event *Event, timeout time.Duration) (*Event, error)

	// Stream returns the underlying JetStream for advanced operations
	Stream() jetstream.Stream

	// Close closes the event bus connection
	Close() error

	// Healthy returns true if the connection is healthy
	Healthy() bool
}

// EventBusConfig configures the event bus
type EventBusConfig struct {
	// NATSURLs is a comma-separated list of NATS server URLs
	NATSURLs string

	// StreamName is the JetStream stream name
	StreamName string

	// StreamSubjects are the subjects the stream captures
	StreamSubjects []string

	// Retention is the message retention policy
	Retention jetstream.RetentionPolicy

	// MaxBytes is the maximum stream size in bytes
	MaxBytes int64

	// MaxAge is the maximum message age
	MaxAge time.Duration

	// Replicas is the number of stream replicas for HA
	Replicas int

	// MaxMsgsPerSubject limits messages per subject
	MaxMsgsPerSubject int64

	// Source identifies this client for events
	Source string

	// ReconnectWait is the time between reconnection attempts
	ReconnectWait time.Duration

	// MaxReconnects is the maximum number of reconnection attempts
	MaxReconnects int

	// Credentials for authentication
	CredentialsFile string
	Token           string
	NKey            string
}

// DefaultEventBusConfig returns production-ready defaults
func DefaultEventBusConfig() *EventBusConfig {
	return &EventBusConfig{
		NATSURLs:          "nats://localhost:4222",
		StreamName:        "QUANTUM_EVENTS",
		StreamSubjects:    []string{"quantum.>"},
		Retention:         jetstream.LimitsPolicy,
		MaxBytes:          10 * 1024 * 1024 * 1024, // 10GB
		MaxAge:            7 * 24 * time.Hour,       // 7 days
		Replicas:          3,
		MaxMsgsPerSubject: 1000000,
		Source:            "quantum-api",
		ReconnectWait:     2 * time.Second,
		MaxReconnects:     -1, // Unlimited
	}
}

// natsEventBus implements EventBus using NATS JetStream
type natsEventBus struct {
	config     *EventBusConfig
	conn       *nats.Conn
	js         jetstream.JetStream
	stream     jetstream.Stream
	mu         sync.RWMutex
	closed     bool
	healthChan chan bool
}

// NewEventBus creates a new NATS JetStream-backed event bus
func NewEventBus(ctx context.Context, config *EventBusConfig) (EventBus, error) {
	if config == nil {
		config = DefaultEventBusConfig()
	}

	// Build NATS options
	opts := []nats.Option{
		nats.Name("quantum-eventbus"),
		nats.ReconnectWait(config.ReconnectWait),
		nats.MaxReconnects(config.MaxReconnects),
		nats.ReconnectBufSize(5 * 1024 * 1024), // 5MB buffer during reconnect
		nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
			if err != nil {
				fmt.Printf("EventBus disconnected: %v\n", err)
			}
		}),
		nats.ReconnectHandler(func(nc *nats.Conn) {
			fmt.Printf("EventBus reconnected to %s\n", nc.ConnectedUrl())
		}),
		nats.ClosedHandler(func(nc *nats.Conn) {
			fmt.Println("EventBus connection closed")
		}),
	}

	// Add authentication if configured
	if config.CredentialsFile != "" {
		opts = append(opts, nats.UserCredentials(config.CredentialsFile))
	} else if config.Token != "" {
		opts = append(opts, nats.Token(config.Token))
	} else if config.NKey != "" {
		opts = append(opts, nats.Nkey(config.NKey, func(nonce []byte) ([]byte, error) {
			// Parse the NKey seed to create a key pair
			kp, err := nkeys.FromSeed([]byte(config.NKey))
			if err != nil {
				// If it's not a seed, try parsing as a public key (read-only)
				return nil, fmt.Errorf("failed to parse NKey seed: %w", err)
			}
			defer kp.Wipe()

			// Sign the nonce
			sig, err := kp.Sign(nonce)
			if err != nil {
				return nil, fmt.Errorf("failed to sign nonce: %w", err)
			}
			return sig, nil
		}))
	}

	// Connect to NATS
	conn, err := nats.Connect(config.NATSURLs, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	// Create JetStream context
	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create JetStream context: %w", err)
	}

	// Create or update stream
	streamCfg := jetstream.StreamConfig{
		Name:              config.StreamName,
		Subjects:          config.StreamSubjects,
		Retention:         config.Retention,
		MaxBytes:          config.MaxBytes,
		MaxAge:            config.MaxAge,
		Replicas:          config.Replicas,
		MaxMsgsPerSubject: config.MaxMsgsPerSubject,
		Discard:           jetstream.DiscardOld,
		Storage:           jetstream.FileStorage,
		AllowRollup:       true,
		DenyDelete:        false,
		DenyPurge:         false,
	}

	stream, err := js.CreateOrUpdateStream(ctx, streamCfg)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to create/update stream: %w", err)
	}

	bus := &natsEventBus{
		config:     config,
		conn:       conn,
		js:         js,
		stream:     stream,
		healthChan: make(chan bool, 1),
	}

	return bus, nil
}

// eventTypeToSubject converts an EventType to a NATS subject
func eventTypeToSubject(eventType EventType) string {
	return "quantum." + string(eventType)
}

// subjectToEventType converts a NATS subject to an EventType
func subjectToEventType(subject string) EventType {
	if len(subject) > 8 && subject[:8] == "quantum." {
		return EventType(subject[8:])
	}
	return EventType(subject)
}

// Publish sends an event to subscribers
func (b *natsEventBus) Publish(ctx context.Context, event *Event, opts *PublishOptions) (*PublishResult, error) {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return nil, fmt.Errorf("event bus is closed")
	}
	b.mu.RUnlock()

	if opts == nil {
		opts = DefaultPublishOptions()
	}

	// Set source if not set
	if event.Source == "" {
		event.Source = b.config.Source
	}

	// Serialize event
	data, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event: %w", err)
	}

	// Build publish options
	pubOpts := []jetstream.PublishOpt{}
	if opts.ExpectedLastMsgID != "" {
		pubOpts = append(pubOpts, jetstream.WithExpectLastMsgID(opts.ExpectedLastMsgID))
	}
	if opts.ExpectedLastSequence > 0 {
		pubOpts = append(pubOpts, jetstream.WithExpectLastSequence(opts.ExpectedLastSequence))
	}
	if opts.MsgID != "" {
		pubOpts = append(pubOpts, jetstream.WithMsgID(opts.MsgID))
	}

	// Publish
	subject := eventTypeToSubject(event.Type)
	ack, err := b.js.Publish(ctx, subject, data, pubOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to publish event: %w", err)
	}

	return &PublishResult{
		Sequence:  ack.Sequence,
		Duplicate: ack.Duplicate,
		Domain:    ack.Domain,
		Stream:    ack.Stream,
	}, nil
}

// natsSubscription wraps a JetStream consumer
type natsSubscription struct {
	consumer  jetstream.Consumer
	ctx       context.Context
	cancel    context.CancelFunc
	delivered uint64
	mu        sync.Mutex
}

func (s *natsSubscription) Unsubscribe() error {
	s.cancel()
	return nil
}

func (s *natsSubscription) Drain() error {
	// JetStream handles this automatically
	s.cancel()
	return nil
}

func (s *natsSubscription) Pending() (int, error) {
	info, err := s.consumer.Info(s.ctx)
	if err != nil {
		return 0, err
	}
	return int(info.NumPending), nil
}

func (s *natsSubscription) Delivered() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.delivered
}

func (s *natsSubscription) incrementDelivered() {
	s.mu.Lock()
	s.delivered++
	s.mu.Unlock()
}

// Subscribe creates a subscription to events
func (b *natsEventBus) Subscribe(ctx context.Context, opts *SubscriptionOptions, handler EventHandler) (Subscription, error) {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return nil, fmt.Errorf("event bus is closed")
	}
	b.mu.RUnlock()

	if opts == nil {
		opts = DefaultSubscriptionOptions()
	}

	// Build consumer config
	consumerCfg := jetstream.ConsumerConfig{
		MaxDeliver:    opts.MaxDeliver,
		AckWait:       opts.AckWait,
		MaxAckPending: opts.MaxAckPending,
	}

	// Set delivery policy
	switch opts.DeliverPolicy {
	case DeliverAll:
		consumerCfg.DeliverPolicy = jetstream.DeliverAllPolicy
	case DeliverLast:
		consumerCfg.DeliverPolicy = jetstream.DeliverLastPolicy
	case DeliverNew:
		consumerCfg.DeliverPolicy = jetstream.DeliverNewPolicy
	case DeliverByStartSequence:
		consumerCfg.DeliverPolicy = jetstream.DeliverByStartSequencePolicy
		consumerCfg.OptStartSeq = opts.StartSequence
	case DeliverByStartTime:
		consumerCfg.DeliverPolicy = jetstream.DeliverByStartTimePolicy
		consumerCfg.OptStartTime = &opts.StartTime
	case DeliverLastPerSubject:
		consumerCfg.DeliverPolicy = jetstream.DeliverLastPerSubjectPolicy
	}

	// Set durable name if provided
	if opts.DurableName != "" {
		consumerCfg.Durable = opts.DurableName
	} else {
		consumerCfg.Name = fmt.Sprintf("quantum-sub-%s", uuid.New().String()[:8])
	}

	// Set filter subjects based on event types
	if opts.Filter != nil && len(opts.Filter.Types) > 0 {
		if len(opts.Filter.Types) == 1 {
			consumerCfg.FilterSubject = eventTypeToSubject(opts.Filter.Types[0])
		} else {
			subjects := make([]string, len(opts.Filter.Types))
			for i, t := range opts.Filter.Types {
				subjects[i] = eventTypeToSubject(t)
			}
			consumerCfg.FilterSubjects = subjects
		}
	}

	// Create consumer
	consumer, err := b.stream.CreateOrUpdateConsumer(ctx, consumerCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create consumer: %w", err)
	}

	// Create subscription context
	subCtx, cancel := context.WithCancel(ctx)
	sub := &natsSubscription{
		consumer: consumer,
		ctx:      subCtx,
		cancel:   cancel,
	}

	// Start consuming messages
	go func() {
		iter, err := consumer.Messages()
		if err != nil {
			fmt.Printf("Failed to get message iterator: %v\n", err)
			return
		}
		defer iter.Stop()

		for {
			select {
			case <-subCtx.Done():
				return
			default:
				msg, err := iter.Next()
				if err != nil {
					if subCtx.Err() != nil {
						return
					}
					fmt.Printf("Failed to get next message: %v\n", err)
					continue
				}

				// Parse event
				var event Event
				if err := json.Unmarshal(msg.Data(), &event); err != nil {
					fmt.Printf("Failed to unmarshal event: %v\n", err)
					msg.Nak()
					continue
				}

				// Apply filter
				if opts.Filter != nil && !opts.Filter.Matches(&event) {
					msg.Ack()
					continue
				}

				// Handle event
				if err := handler(subCtx, &event); err != nil {
					fmt.Printf("Event handler error: %v\n", err)
					msg.NakWithDelay(5 * time.Second)
					continue
				}

				// Acknowledge
				msg.Ack()
				sub.incrementDelivered()
			}
		}
	}()

	return sub, nil
}

// Request sends an event and waits for a response
func (b *natsEventBus) Request(ctx context.Context, event *Event, timeout time.Duration) (*Event, error) {
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return nil, fmt.Errorf("event bus is closed")
	}
	b.mu.RUnlock()

	// Create response inbox
	inbox := b.conn.NewRespInbox()

	// Subscribe to inbox for response
	responseChan := make(chan *Event, 1)
	errorChan := make(chan error, 1)

	natsConn := b.conn
	sub, err := natsConn.Subscribe(inbox, func(msg *nats.Msg) {
		var respEvent Event
		if err := json.Unmarshal(msg.Data, &respEvent); err != nil {
			errorChan <- err
			return
		}
		responseChan <- &respEvent
	})
	if err != nil {
		return nil, fmt.Errorf("failed to subscribe to inbox: %w", err)
	}
	defer sub.Unsubscribe()

	// Add reply-to header
	event.Metadata["reply-to"] = inbox

	// Publish event
	if _, err := b.Publish(ctx, event, nil); err != nil {
		return nil, err
	}

	// Wait for response or timeout
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(timeout):
		return nil, fmt.Errorf("request timed out after %v", timeout)
	case err := <-errorChan:
		return nil, err
	case resp := <-responseChan:
		return resp, nil
	}
}

// Stream returns the underlying JetStream stream
func (b *natsEventBus) Stream() jetstream.Stream {
	return b.stream
}

// Close closes the event bus connection
func (b *natsEventBus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil
	}
	b.closed = true

	// Drain connection to ensure all pending messages are processed
	if err := b.conn.Drain(); err != nil {
		b.conn.Close()
		return err
	}

	return nil
}

// Healthy returns true if the connection is healthy
func (b *natsEventBus) Healthy() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.closed {
		return false
	}

	return b.conn.IsConnected()
}

// generateEventID generates a unique event ID
func generateEventID() string {
	return uuid.New().String()
}
