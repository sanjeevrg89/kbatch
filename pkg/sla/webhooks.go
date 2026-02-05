package sla

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// Alerter handles alerting and notifications
type Alerter struct {
	pagerDutyClient *PagerDutyClient
	slackClient     *SlackClient
	emailClient     *EmailClient
	logger          *zap.Logger
}

// AlerterConfig configures the alerter
type AlerterConfig struct {
	PagerDutyIntegrationKey string
	SlackWebhookURL        string
	EmailSMTPHost          string
	EmailSMTPPort          int
	EmailUsername          string
	EmailPassword          string
	EmailFrom              string
	Logger                 *zap.Logger
}

// Alert represents an SLA alert
type Alert struct {
	AlertID      string         `json:"alertId"`
	SLOId        string         `json:"sloId"`
	SLOName      string         `json:"sloName"`
	Level        BreachLevel    `json:"level"`
	Status       ComplianceStatus `json:"status"`
	CurrentValue float64        `json:"currentValue"`
	TargetValue  float64        `json:"targetValue"`
	Timestamp    time.Time      `json:"timestamp"`
	Description  string         `json:"description"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// NewAlerter creates a new alerter
func NewAlerter(cfg *AlerterConfig) *Alerter {
	if cfg.Logger == nil {
		logger, err := zap.NewProduction()
		if err != nil {
			cfg.Logger = zap.NewNop()
		} else {
			cfg.Logger = logger
		}
	}

	alerter := &Alerter{
		logger: cfg.Logger,
	}

	// Initialize PagerDuty client if configured
	if cfg.PagerDutyIntegrationKey != "" {
		alerter.pagerDutyClient = &PagerDutyClient{
			integrationKey: cfg.PagerDutyIntegrationKey,
			httpClient:    &http.Client{Timeout: 30 * time.Second},
			logger:        cfg.Logger,
		}
	}

	// Initialize Slack client if configured
	if cfg.SlackWebhookURL != "" {
		alerter.slackClient = &SlackClient{
			webhookURL: cfg.SlackWebhookURL,
			httpClient: &http.Client{Timeout: 30 * time.Second},
			logger:     cfg.Logger,
		}
	}

	// Initialize email client if configured
	if cfg.EmailSMTPHost != "" {
		alerter.emailClient = &EmailClient{
			smtpHost: cfg.EmailSMTPHost,
			smtpPort: cfg.EmailSMTPPort,
			username: cfg.EmailUsername,
			password: cfg.EmailPassword,
			from:     cfg.EmailFrom,
			logger:   cfg.Logger,
		}
	}

	return alerter
}

// SendAlert sends an alert through all configured channels
func (a *Alerter) SendAlert(ctx context.Context, alert *Alert) error {
	a.logger.Info("Sending SLA alert",
		zap.String("alert_id", alert.AlertID),
		zap.String("slo_name", alert.SLOName),
		zap.String("level", string(alert.Level)),
	)

	// Send to PagerDuty for critical alerts
	if alert.Level == BreachCritical && a.pagerDutyClient != nil {
		if err := a.pagerDutyClient.SendEvent(ctx, alert); err != nil {
			a.logger.Error("Failed to send PagerDuty alert", zap.Error(err))
		}
	}

	// Send to Slack
	if a.slackClient != nil {
		if err := a.slackClient.SendMessage(ctx, alert); err != nil {
			a.logger.Error("Failed to send Slack alert", zap.Error(err))
		}
	}

	// Send email for major and critical breaches
	if (alert.Level == BreachMajor || alert.Level == BreachCritical) && a.emailClient != nil {
		if err := a.emailClient.SendEmail(ctx, alert); err != nil {
			a.logger.Error("Failed to send email alert", zap.Error(err))
		}
	}

	return nil
}

// PagerDutyClient sends alerts to PagerDuty
type PagerDutyClient struct {
	integrationKey string
	httpClient     *http.Client
	logger         *zap.Logger
}

// PagerDutyEvent represents a PagerDuty event
type PagerDutyEvent struct {
	RoutingKey  string                 `json:"routing_key"`
	EventAction string                 `json:"event_action"`
	Payload     PagerDutyPayload       `json:"payload"`
	DedupKey    string                 `json:"dedup_key,omitempty"`
	Client      string                 `json:"client"`
	ClientURL   string                 `json:"client_url,omitempty"`
}

// PagerDutyPayload represents the event payload
type PagerDutyPayload struct {
	Summary   string            `json:"summary"`
	Severity  string            `json:"severity"`
	Source    string            `json:"source"`
	Timestamp string            `json:"timestamp"`
	Component string            `json:"component,omitempty"`
	Group     string            `json:"group,omitempty"`
	Class     string            `json:"class,omitempty"`
	CustomDetails map[string]interface{} `json:"custom_details,omitempty"`
}

// SendEvent sends an event to PagerDuty
func (p *PagerDutyClient) SendEvent(ctx context.Context, alert *Alert) error {
	severity := "info"
	switch alert.Level {
	case BreachMinor:
		severity = "warning"
	case BreachMajor:
		severity = "error"
	case BreachCritical:
		severity = "critical"
	}

	event := PagerDutyEvent{
		RoutingKey:  p.integrationKey,
		EventAction: "trigger",
		Payload: PagerDutyPayload{
			Summary:   fmt.Sprintf("SLA Breach: %s", alert.SLOName),
			Severity:  severity,
			Source:    "quantumhpc-scheduler",
			Timestamp: alert.Timestamp.Format(time.RFC3339),
			Component: "SLA Monitor",
			Class:     "sla_breach",
			CustomDetails: map[string]interface{}{
				"slo_id":          alert.SLOId,
				"current_value":   alert.CurrentValue,
				"target_value":    alert.TargetValue,
				"status":          string(alert.Status),
				"description":     alert.Description,
				"alert_id":        alert.AlertID,
			},
		},
		DedupKey: alert.AlertID,
		Client:   "QuantumHPC SLA Monitor",
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal PagerDuty event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", "https://events.pagerduty.com/v2/enqueue", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("PagerDuty returned status %d", resp.StatusCode)
	}

	p.logger.Info("PagerDuty alert sent successfully",
		zap.String("alert_id", alert.AlertID),
	)

	return nil
}

// SlackClient sends alerts to Slack
type SlackClient struct {
	webhookURL string
	httpClient *http.Client
	logger     *zap.Logger
}

// SlackMessage represents a Slack message
type SlackMessage struct {
	Text        string           `json:"text"`
	Attachments []SlackAttachment `json:"attachments,omitempty"`
}

// SlackAttachment represents a Slack attachment
type SlackAttachment struct {
	Color      string            `json:"color"`
	Title      string            `json:"title"`
	Text       string            `json:"text"`
	Fields     []SlackField      `json:"fields,omitempty"`
	Timestamp  int64             `json:"ts,omitempty"`
	Footer     string            `json:"footer,omitempty"`
}

// SlackField represents a field in a Slack attachment
type SlackField struct {
	Title string `json:"title"`
	Value string `json:"value"`
	Short bool   `json:"short,omitempty"`
}

// SendMessage sends a message to Slack
func (s *SlackClient) SendMessage(ctx context.Context, alert *Alert) error {
	color := "#36a64f" // green
	switch alert.Level {
	case BreachMinor:
		color = "#ff9900" // orange
	case BreachMajor:
		color = "#ff0000" // red
	case BreachCritical:
		color = "#990000" // dark red
	}

	emoji := "✅"
	if alert.Status == StatusBreaching {
		emoji = "🚨"
	} else if alert.Status == StatusWarning {
		emoji = "⚠️"
	}

	message := SlackMessage{
		Text: fmt.Sprintf("%s SLA Alert: %s", emoji, alert.SLOName),
		Attachments: []SlackAttachment{
			{
				Color: color,
				Title: alert.Description,
				Fields: []SlackField{
					{
						Title: "SLO Name",
						Value: alert.SLOName,
						Short: true,
					},
					{
						Title: "Status",
						Value: string(alert.Status),
						Short: true,
					},
					{
						Title: "Current Value",
						Value: fmt.Sprintf("%.2f", alert.CurrentValue),
						Short: true,
					},
					{
						Title: "Target Value",
						Value: fmt.Sprintf("%.2f", alert.TargetValue),
						Short: true,
					},
					{
						Title: "Level",
						Value: string(alert.Level),
						Short: true,
					},
					{
						Title: "Time",
						Value: alert.Timestamp.Format(time.RFC3339),
						Short: true,
					},
				},
				Timestamp: alert.Timestamp.Unix(),
				Footer:    "QuantumHPC SLA Monitor",
			},
		},
	}

	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal Slack message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.webhookURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Slack returned status %d", resp.StatusCode)
	}

	s.logger.Info("Slack alert sent successfully",
		zap.String("alert_id", alert.AlertID),
	)

	return nil
}

// EmailClient sends email alerts
type EmailClient struct {
	smtpHost string
	smtpPort int
	username string
	password string
	from     string
	logger   *zap.Logger
}

// Email represents an email message
type Email struct {
	To      []string
	Subject string
	Body    string
	HTML    bool
}

// SendEmail sends an email alert
func (e *EmailClient) SendEmail(ctx context.Context, alert *Alert) error {
	// This is a placeholder implementation
	// In production, you would use a proper email library like gomail
	// For now, we'll just log that an email would be sent

	e.logger.Info("Email alert would be sent",
		zap.String("alert_id", alert.AlertID),
		zap.String("slo_name", alert.SLOName),
		zap.String("level", string(alert.Level)),
		zap.String("from", e.from),
	)

	// TODO: Implement actual email sending
	// Example using gomail:
	/*
		m := gomail.NewMessage()
		m.SetHeader("From", e.from)
		m.SetHeader("To", "oncall@example.com")
		m.SetHeader("Subject", fmt.Sprintf("SLA Alert: %s", alert.SLOName))

		body := fmt.Sprintf(`
			<h2>SLA Breach Alert</h2>
			<p><strong>SLO:</strong> %s</p>
			<p><strong>Status:</strong> %s</p>
			<p><strong>Level:</strong> %s</p>
			<p><strong>Current Value:</strong> %.2f</p>
			<p><strong>Target Value:</strong> %.2f</p>
			<p><strong>Description:</strong> %s</p>
			<p><strong>Time:</strong> %s</p>
		`, alert.SLOName, alert.Status, alert.Level, alert.CurrentValue, alert.TargetValue, alert.Description, alert.Timestamp.Format(time.RFC3339))

		m.SetBody("text/html", body)

		d := gomail.NewDialer(e.smtpHost, e.smtpPort, e.username, e.password)
		if err := d.DialAndSend(m); err != nil {
			return fmt.Errorf("failed to send email: %w", err)
		}
	*/

	return nil
}

// EscalationPolicy defines alert escalation rules
type EscalationPolicy struct {
	Name            string           `json:"name"`
	Rules           []EscalationRule `json:"rules"`
}

// EscalationRule defines when and how to escalate
type EscalationRule struct {
	Duration       time.Duration    `json:"duration"`        // How long to wait before escalating
	BreachLevel    BreachLevel      `json:"breachLevel"`     // Which breach level triggers this
	NotifyChannels []string         `json:"notifyChannels"`  // slack, pagerduty, email, sms
	Recipients     []string         `json:"recipients"`      // Specific people or groups
	Message        string           `json:"message"`         // Custom message
}

// EscalationManager handles alert escalation
type EscalationManager struct {
	policies    map[string]*EscalationPolicy
	alerter     *Alerter
	logger      *zap.Logger
	activeEscalations map[string]*EscalationState
}

// EscalationState tracks ongoing escalations
type EscalationState struct {
	AlertID        string
	CurrentLevel   int
	StartTime      time.Time
	LastEscalation time.Time
}

// NewEscalationManager creates a new escalation manager
func NewEscalationManager(alerter *Alerter, logger *zap.Logger) *EscalationManager {
	if logger == nil {
		logger = zap.NewNop()
	}

	return &EscalationManager{
		policies:         make(map[string]*EscalationPolicy),
		alerter:          alerter,
		logger:           logger,
		activeEscalations: make(map[string]*EscalationState),
	}
}

// AddPolicy adds an escalation policy
func (e *EscalationManager) AddPolicy(policy *EscalationPolicy) {
	e.policies[policy.Name] = policy
	e.logger.Info("Added escalation policy",
		zap.String("policy", policy.Name),
		zap.Int("rules", len(policy.Rules)),
	)
}

// CheckEscalation checks if an alert should be escalated
func (e *EscalationManager) CheckEscalation(ctx context.Context, alert *Alert) error {
	for _, policy := range e.policies {
		if err := e.checkPolicy(ctx, policy, alert); err != nil {
			e.logger.Error("Escalation check failed",
				zap.String("policy", policy.Name),
				zap.Error(err),
			)
		}
	}
	return nil
}

// checkPolicy checks a specific escalation policy
func (e *EscalationManager) checkPolicy(ctx context.Context, policy *EscalationPolicy, alert *Alert) error {
	// Get or create escalation state
	state, exists := e.activeEscalations[alert.AlertID]
	if !exists {
		state = &EscalationState{
			AlertID:        alert.AlertID,
			CurrentLevel:   0,
			StartTime:      time.Now(),
			LastEscalation: time.Now(),
		}
		e.activeEscalations[alert.AlertID] = state
	}

	// Check each escalation rule
	for i, rule := range policy.Rules {
		// Skip if we've already escalated to this level
		if i <= state.CurrentLevel {
			continue
		}

		// Check if breach level matches
		if rule.BreachLevel != alert.Level {
			continue
		}

		// Check if enough time has passed
		if time.Since(state.StartTime) < rule.Duration {
			continue
		}

		// Escalate
		e.logger.Info("Escalating alert",
			zap.String("alert_id", alert.AlertID),
			zap.String("policy", policy.Name),
			zap.Int("level", i),
		)

		// Create escalation alert
		escalationAlert := &Alert{
			AlertID:      fmt.Sprintf("%s-escalation-%d", alert.AlertID, i),
			SLOId:        alert.SLOId,
			SLOName:      alert.SLOName,
			Level:        alert.Level,
			Status:       alert.Status,
			CurrentValue: alert.CurrentValue,
			TargetValue:  alert.TargetValue,
			Timestamp:    time.Now(),
			Description:  rule.Message,
			Metadata: map[string]string{
				"original_alert_id": alert.AlertID,
				"escalation_level":  fmt.Sprintf("%d", i),
				"policy":            policy.Name,
			},
		}

		// Send escalation notification
		if err := e.alerter.SendAlert(ctx, escalationAlert); err != nil {
			return fmt.Errorf("failed to send escalation alert: %w", err)
		}

		// Update state
		state.CurrentLevel = i
		state.LastEscalation = time.Now()
	}

	return nil
}

// ClearEscalation clears an active escalation
func (e *EscalationManager) ClearEscalation(alertID string) {
	delete(e.activeEscalations, alertID)
	e.logger.Info("Cleared escalation",
		zap.String("alert_id", alertID),
	)
}

// GetActiveEscalations returns all active escalations
func (e *EscalationManager) GetActiveEscalations() map[string]*EscalationState {
	return e.activeEscalations
}

// DefaultEscalationPolicy returns the default escalation policy
func DefaultEscalationPolicy() *EscalationPolicy {
	return &EscalationPolicy{
		Name: "default",
		Rules: []EscalationRule{
			{
				Duration:     15 * time.Minute,
				BreachLevel:  BreachMajor,
				NotifyChannels: []string{"slack"},
				Message:      "SLA breach ongoing for 15 minutes. Please investigate.",
			},
			{
				Duration:     30 * time.Minute,
				BreachLevel:  BreachMajor,
				NotifyChannels: []string{"slack", "pagerduty"},
				Message:      "SLA breach ongoing for 30 minutes. Immediate action required.",
			},
			{
				Duration:     5 * time.Minute,
				BreachLevel:  BreachCritical,
				NotifyChannels: []string{"slack", "pagerduty", "email"},
				Message:      "CRITICAL SLA breach detected. Immediate action required!",
			},
		},
	}
}
