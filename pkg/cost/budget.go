// Budget tracking and enforcement for Quantum
// Implements Altman's requirements for cost control at scale
package cost

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// BudgetManager manages cost budgets and enforces spending limits
type BudgetManager struct {
	mu sync.RWMutex

	// Budgets by team/project
	teamBudgets    map[string]*Budget
	projectBudgets map[string]*Budget

	// Job cost tracking
	jobCosts map[string]*JobCost

	// Alert thresholds
	alertManager *BudgetAlertManager

	// Configuration
	config *BudgetConfig

	ctx    context.Context
	cancel context.CancelFunc
}

// BudgetConfig configures the budget manager
type BudgetConfig struct {
	// Default budget for new teams ($/month)
	DefaultTeamBudget    float64
	DefaultProjectBudget float64

	// Alert thresholds (% of budget)
	AlertThreshold50  bool
	AlertThreshold80  bool
	AlertThreshold90  bool
	AlertThreshold100 bool

	// Enforcement
	EnforceBudgetLimits bool // Block jobs that exceed budget
	GracePeriodHours    int  // Allow jobs to complete even if over budget

	// Tracking
	TrackingInterval time.Duration
	RetentionDays    int

	// Notifications
	AlertWebhooks []string
	SlackWebhook  string
}

// DefaultBudgetConfig returns production defaults
func DefaultBudgetConfig() *BudgetConfig {
	return &BudgetConfig{
		DefaultTeamBudget:    10000.0,  // $10K/month
		DefaultProjectBudget: 5000.0,   // $5K/month
		AlertThreshold50:     false,
		AlertThreshold80:     true,
		AlertThreshold90:     true,
		AlertThreshold100:    true,
		EnforceBudgetLimits:  true,
		GracePeriodHours:     24,
		TrackingInterval:     1 * time.Minute,
		RetentionDays:        90,
	}
}

// Budget represents a cost budget
type Budget struct {
	// Identity
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"` // "team" or "project"
	TeamID   string `json:"team_id,omitempty"`

	// Budget limits
	MonthlyLimit  float64 `json:"monthly_limit"`  // $/month
	DailyLimit    float64 `json:"daily_limit"`    // $/day (optional)
	PerJobLimit   float64 `json:"per_job_limit"`  // Max cost per job (optional)

	// Current spend
	MonthlySpend float64 `json:"monthly_spend"`
	DailySpend   float64 `json:"daily_spend"`
	TotalSpend   float64 `json:"total_spend"` // All time

	// Usage stats
	JobCount      int64   `json:"job_count"`
	GPUHours      float64 `json:"gpu_hours"`
	ComputeHours  float64 `json:"compute_hours"`

	// Time tracking
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	ResetDay      int       `json:"reset_day"` // Day of month to reset (1-28)
	LastResetAt   time.Time `json:"last_reset_at"`

	// Alerts
	AlertsSent    map[int]time.Time `json:"alerts_sent"` // threshold% -> last sent
	Enabled       bool              `json:"enabled"`
}

// JobCost tracks costs for a single job
type JobCost struct {
	// Identity
	JobID       string `json:"job_id"`
	JobName     string `json:"job_name"`
	TeamID      string `json:"team_id"`
	ProjectID   string `json:"project_id"`
	UserID      string `json:"user_id"`

	// Resources used
	GPUs        int     `json:"gpus"`
	GPUType     string  `json:"gpu_type"`
	CPUs        int     `json:"cpus"`
	MemoryGB    int     `json:"memory_gb"`
	Nodes       int     `json:"nodes"`

	// Time
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time,omitempty"`
	DurationSec int64     `json:"duration_seconds"`

	// Cost breakdown
	ComputeCost    float64 `json:"compute_cost"`    // GPU/CPU cost
	StorageCost    float64 `json:"storage_cost"`    // Data transfer, storage
	NetworkCost    float64 `json:"network_cost"`    // Cross-region, egress
	TotalCost      float64 `json:"total_cost"`

	// Cost rate
	HourlyRate     float64 `json:"hourly_rate"`     // $/hour
	EffectiveRate  float64 `json:"effective_rate"`  // After spot discounts

	// Pricing
	PricingType    string  `json:"pricing_type"`    // on-demand, spot, reserved
	SpotSavings    float64 `json:"spot_savings"`    // $ saved using spot

	// Status
	Status         string  `json:"status"`          // running, completed, failed
	IsRunning      bool    `json:"is_running"`
}

// CostBreakdown provides detailed cost analysis
type CostBreakdown struct {
	// By resource type
	ComputeCost   float64 `json:"compute_cost"`
	GPUCost       float64 `json:"gpu_cost"`
	CPUCost       float64 `json:"cpu_cost"`
	StorageCost   float64 `json:"storage_cost"`
	NetworkCost   float64 `json:"network_cost"`

	// By pricing type
	OnDemandCost  float64 `json:"on_demand_cost"`
	SpotCost      float64 `json:"spot_cost"`
	ReservedCost  float64 `json:"reserved_cost"`

	// By cloud
	AWSCost       float64 `json:"aws_cost"`
	GCPCost       float64 `json:"gcp_cost"`
	AzureCost     float64 `json:"azure_cost"`
	CoreWeaveCost float64 `json:"coreweave_cost"`

	// Savings
	SpotSavings   float64 `json:"spot_savings"`
	TotalSavings  float64 `json:"total_savings"`
	SavingsPercent float64 `json:"savings_percent"`
}

// NewBudgetManager creates a budget manager
func NewBudgetManager(config *BudgetConfig) *BudgetManager {
	if config == nil {
		config = DefaultBudgetConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &BudgetManager{
		teamBudgets:    make(map[string]*Budget),
		projectBudgets: make(map[string]*Budget),
		jobCosts:       make(map[string]*JobCost),
		alertManager:   NewBudgetAlertManager(config),
		config:         config,
		ctx:            ctx,
		cancel:         cancel,
	}
}

// Start starts the budget tracking loop
func (m *BudgetManager) Start() {
	go m.trackingLoop()
	go m.resetLoop()
}

// Stop stops the manager
func (m *BudgetManager) Stop() {
	m.cancel()
}

func (m *BudgetManager) trackingLoop() {
	ticker := time.NewTicker(m.config.TrackingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.updateRunningJobCosts()
			m.checkBudgetAlerts()
		}
	}
}

func (m *BudgetManager) resetLoop() {
	// Check for monthly budget resets at midnight
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.checkMonthlyResets()
		}
	}
}

// CreateTeamBudget creates a budget for a team
func (m *BudgetManager) CreateTeamBudget(teamID, name string, monthlyLimit float64) (*Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.teamBudgets[teamID]; exists {
		return nil, fmt.Errorf("budget already exists for team %s", teamID)
	}

	budget := &Budget{
		ID:           fmt.Sprintf("budget-%s", teamID),
		Name:         name,
		Type:         "team",
		TeamID:       teamID,
		MonthlyLimit: monthlyLimit,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		ResetDay:     1, // First of month
		AlertsSent:   make(map[int]time.Time),
		Enabled:      true,
	}

	m.teamBudgets[teamID] = budget
	return budget, nil
}

// CreateProjectBudget creates a budget for a project
func (m *BudgetManager) CreateProjectBudget(projectID, teamID, name string, monthlyLimit float64) (*Budget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.projectBudgets[projectID]; exists {
		return nil, fmt.Errorf("budget already exists for project %s", projectID)
	}

	budget := &Budget{
		ID:           fmt.Sprintf("budget-%s", projectID),
		Name:         name,
		Type:         "project",
		TeamID:       teamID,
		MonthlyLimit: monthlyLimit,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		ResetDay:     1,
		AlertsSent:   make(map[int]time.Time),
		Enabled:      true,
	}

	m.projectBudgets[projectID] = budget
	return budget, nil
}

// CheckBudget checks if a job can be submitted within budget
func (m *BudgetManager) CheckBudget(teamID, projectID string, estimatedCost float64) (*BudgetCheckResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := &BudgetCheckResult{
		Allowed:       true,
		EstimatedCost: estimatedCost,
	}

	// Check team budget
	if teamBudget, exists := m.teamBudgets[teamID]; exists && teamBudget.Enabled {
		projectedSpend := teamBudget.MonthlySpend + estimatedCost
		result.TeamBudget = teamBudget.MonthlyLimit
		result.TeamSpend = teamBudget.MonthlySpend
		result.TeamRemaining = teamBudget.MonthlyLimit - teamBudget.MonthlySpend

		if m.config.EnforceBudgetLimits && projectedSpend > teamBudget.MonthlyLimit {
			result.Allowed = false
			result.Reason = fmt.Sprintf("Job would exceed team budget: $%.2f + $%.2f > $%.2f",
				teamBudget.MonthlySpend, estimatedCost, teamBudget.MonthlyLimit)
		}
	}

	// Check project budget
	if projectBudget, exists := m.projectBudgets[projectID]; exists && projectBudget.Enabled {
		projectedSpend := projectBudget.MonthlySpend + estimatedCost
		result.ProjectBudget = projectBudget.MonthlyLimit
		result.ProjectSpend = projectBudget.MonthlySpend
		result.ProjectRemaining = projectBudget.MonthlyLimit - projectBudget.MonthlySpend

		if m.config.EnforceBudgetLimits && projectedSpend > projectBudget.MonthlyLimit {
			result.Allowed = false
			result.Reason = fmt.Sprintf("Job would exceed project budget: $%.2f + $%.2f > $%.2f",
				projectBudget.MonthlySpend, estimatedCost, projectBudget.MonthlyLimit)
		}
	}

	return result, nil
}

// BudgetCheckResult contains the result of a budget check
type BudgetCheckResult struct {
	Allowed          bool    `json:"allowed"`
	Reason           string  `json:"reason,omitempty"`
	EstimatedCost    float64 `json:"estimated_cost"`

	TeamBudget       float64 `json:"team_budget"`
	TeamSpend        float64 `json:"team_spend"`
	TeamRemaining    float64 `json:"team_remaining"`

	ProjectBudget    float64 `json:"project_budget"`
	ProjectSpend     float64 `json:"project_spend"`
	ProjectRemaining float64 `json:"project_remaining"`
}

// TrackJobCost starts tracking cost for a job
func (m *BudgetManager) TrackJobCost(job *JobCost) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job.StartTime = time.Now()
	job.IsRunning = true
	job.Status = "running"

	m.jobCosts[job.JobID] = job

	return nil
}

// UpdateJobCost updates the cost for a running job
func (m *BudgetManager) UpdateJobCost(jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobCosts[jobID]
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	if !job.IsRunning {
		return nil // Already completed
	}

	// Calculate duration
	duration := time.Since(job.StartTime)
	job.DurationSec = int64(duration.Seconds())

	// Calculate cost
	hours := duration.Hours()
	job.ComputeCost = hours * job.HourlyRate
	job.TotalCost = job.ComputeCost + job.StorageCost + job.NetworkCost

	// If using spot, calculate savings
	if job.PricingType == "spot" && job.EffectiveRate < job.HourlyRate {
		job.SpotSavings = hours * (job.HourlyRate - job.EffectiveRate)
	}

	// Update team budget
	if team, exists := m.teamBudgets[job.TeamID]; exists {
		// This is incremental - we track the delta since last update
		team.MonthlySpend = m.sumTeamCosts(job.TeamID)
		team.UpdatedAt = time.Now()
	}

	// Update project budget
	if project, exists := m.projectBudgets[job.ProjectID]; exists {
		project.MonthlySpend = m.sumProjectCosts(job.ProjectID)
		project.UpdatedAt = time.Now()
	}

	return nil
}

// CompleteJob marks a job as completed
func (m *BudgetManager) CompleteJob(jobID string, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	job, exists := m.jobCosts[jobID]
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}

	job.EndTime = time.Now()
	job.IsRunning = false
	job.Status = status
	job.DurationSec = int64(job.EndTime.Sub(job.StartTime).Seconds())

	// Final cost calculation
	hours := job.EndTime.Sub(job.StartTime).Hours()
	job.ComputeCost = hours * job.EffectiveRate
	job.TotalCost = job.ComputeCost + job.StorageCost + job.NetworkCost

	// Update budgets
	if team, exists := m.teamBudgets[job.TeamID]; exists {
		team.JobCount++
		team.GPUHours += hours * float64(job.GPUs)
		team.ComputeHours += hours
	}

	if project, exists := m.projectBudgets[job.ProjectID]; exists {
		project.JobCount++
		project.GPUHours += hours * float64(job.GPUs)
		project.ComputeHours += hours
	}

	return nil
}

func (m *BudgetManager) sumTeamCosts(teamID string) float64 {
	var total float64
	for _, job := range m.jobCosts {
		if job.TeamID == teamID {
			total += job.TotalCost
		}
	}
	return total
}

func (m *BudgetManager) sumProjectCosts(projectID string) float64 {
	var total float64
	for _, job := range m.jobCosts {
		if job.ProjectID == projectID {
			total += job.TotalCost
		}
	}
	return total
}

func (m *BudgetManager) updateRunningJobCosts() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, job := range m.jobCosts {
		if job.IsRunning {
			// Calculate current cost
			duration := time.Since(job.StartTime)
			hours := duration.Hours()
			job.ComputeCost = hours * job.EffectiveRate
			job.TotalCost = job.ComputeCost + job.StorageCost + job.NetworkCost
			job.DurationSec = int64(duration.Seconds())
		}
	}

	// Update all budget totals
	for teamID, budget := range m.teamBudgets {
		budget.MonthlySpend = m.sumTeamCosts(teamID)
		budget.UpdatedAt = time.Now()
	}

	for projectID, budget := range m.projectBudgets {
		budget.MonthlySpend = m.sumProjectCosts(projectID)
		budget.UpdatedAt = time.Now()
	}
}

func (m *BudgetManager) checkBudgetAlerts() {
	m.mu.RLock()
	defer m.mu.RUnlock()

	checkBudget := func(budget *Budget) {
		if !budget.Enabled || budget.MonthlyLimit == 0 {
			return
		}

		percentUsed := (budget.MonthlySpend / budget.MonthlyLimit) * 100

		thresholds := []int{50, 80, 90, 100}
		for _, threshold := range thresholds {
			if percentUsed >= float64(threshold) {
				// Check if we should send alert
				if m.shouldSendAlert(budget, threshold) {
					budget.AlertsSent[threshold] = time.Now()
					m.alertManager.SendBudgetAlert(BudgetAlert{
						BudgetID:     budget.ID,
						BudgetName:   budget.Name,
						Type:         budget.Type,
						TeamID:       budget.TeamID,
						Threshold:    threshold,
						CurrentSpend: budget.MonthlySpend,
						BudgetLimit:  budget.MonthlyLimit,
						PercentUsed:  percentUsed,
						Timestamp:    time.Now(),
					})
				}
			}
		}
	}

	for _, budget := range m.teamBudgets {
		checkBudget(budget)
	}

	for _, budget := range m.projectBudgets {
		checkBudget(budget)
	}
}

func (m *BudgetManager) shouldSendAlert(budget *Budget, threshold int) bool {
	// Check config
	switch threshold {
	case 50:
		if !m.config.AlertThreshold50 {
			return false
		}
	case 80:
		if !m.config.AlertThreshold80 {
			return false
		}
	case 90:
		if !m.config.AlertThreshold90 {
			return false
		}
	case 100:
		if !m.config.AlertThreshold100 {
			return false
		}
	}

	// Check if already sent this period
	if lastSent, exists := budget.AlertsSent[threshold]; exists {
		// Only send once per month
		if lastSent.Month() == time.Now().Month() && lastSent.Year() == time.Now().Year() {
			return false
		}
	}

	return true
}

func (m *BudgetManager) checkMonthlyResets() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()

	resetBudget := func(budget *Budget) {
		if budget.LastResetAt.IsZero() ||
		   (now.Day() >= budget.ResetDay &&
		    (budget.LastResetAt.Month() != now.Month() || budget.LastResetAt.Year() != now.Year())) {

			// Archive last month's data (would store in database in production)
			fmt.Printf("[Budget] Monthly reset for %s: $%.2f spend\n", budget.Name, budget.MonthlySpend)

			budget.MonthlySpend = 0
			budget.DailySpend = 0
			budget.AlertsSent = make(map[int]time.Time)
			budget.LastResetAt = now
			budget.UpdatedAt = now
		}
	}

	for _, budget := range m.teamBudgets {
		resetBudget(budget)
	}

	for _, budget := range m.projectBudgets {
		resetBudget(budget)
	}
}

// GetTeamBudget returns a team's budget
func (m *BudgetManager) GetTeamBudget(teamID string) (*Budget, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	budget, exists := m.teamBudgets[teamID]
	if !exists {
		return nil, fmt.Errorf("budget not found for team %s", teamID)
	}

	return budget, nil
}

// GetProjectBudget returns a project's budget
func (m *BudgetManager) GetProjectBudget(projectID string) (*Budget, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	budget, exists := m.projectBudgets[projectID]
	if !exists {
		return nil, fmt.Errorf("budget not found for project %s", projectID)
	}

	return budget, nil
}

// GetJobCost returns cost details for a job
func (m *BudgetManager) GetJobCost(jobID string) (*JobCost, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	job, exists := m.jobCosts[jobID]
	if !exists {
		return nil, fmt.Errorf("job %s not found", jobID)
	}

	return job, nil
}

// GetCostBreakdown returns detailed cost breakdown for a team
func (m *BudgetManager) GetCostBreakdown(teamID string, start, end time.Time) (*CostBreakdown, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	breakdown := &CostBreakdown{}

	for _, job := range m.jobCosts {
		if job.TeamID != teamID {
			continue
		}

		// Check time range
		if job.StartTime.Before(start) || job.StartTime.After(end) {
			continue
		}

		// Aggregate costs
		breakdown.ComputeCost += job.ComputeCost
		breakdown.GPUCost += job.ComputeCost * 0.9 // Assume 90% is GPU
		breakdown.CPUCost += job.ComputeCost * 0.1
		breakdown.StorageCost += job.StorageCost
		breakdown.NetworkCost += job.NetworkCost

		// By pricing type
		switch job.PricingType {
		case "on-demand":
			breakdown.OnDemandCost += job.TotalCost
		case "spot":
			breakdown.SpotCost += job.TotalCost
			breakdown.SpotSavings += job.SpotSavings
		case "reserved":
			breakdown.ReservedCost += job.TotalCost
		}
	}

	totalCost := breakdown.ComputeCost + breakdown.StorageCost + breakdown.NetworkCost
	if totalCost > 0 {
		breakdown.TotalSavings = breakdown.SpotSavings
		breakdown.SavingsPercent = (breakdown.SpotSavings / (totalCost + breakdown.SpotSavings)) * 100
	}

	return breakdown, nil
}

// EstimateJobCost estimates the cost of a job before submission
func (m *BudgetManager) EstimateJobCost(gpus, cpus int, gpuType string, durationHours float64, pricingType string) float64 {
	// GPU pricing per hour (approximate)
	gpuPricing := map[string]float64{
		"h100":    3.50,  // NVIDIA H100
		"a100":    2.50,  // NVIDIA A100 80GB
		"a100-40": 2.00,  // NVIDIA A100 40GB
		"l40s":    1.50,  // NVIDIA L40S
		"a10":     1.00,  // NVIDIA A10
		"t4":      0.50,  // NVIDIA T4
		"default": 2.00,
	}

	pricePerGPU, ok := gpuPricing[gpuType]
	if !ok {
		pricePerGPU = gpuPricing["default"]
	}

	// CPU pricing
	cpuPrice := 0.05 * float64(cpus) // $0.05/core/hour

	// Base cost
	hourlyRate := (pricePerGPU * float64(gpus)) + cpuPrice

	// Apply discount for spot
	if pricingType == "spot" {
		hourlyRate *= 0.3 // 70% discount
	} else if pricingType == "reserved" {
		hourlyRate *= 0.6 // 40% discount
	}

	return hourlyRate * durationHours
}

// BudgetAlert represents a budget alert
type BudgetAlert struct {
	BudgetID     string    `json:"budget_id"`
	BudgetName   string    `json:"budget_name"`
	Type         string    `json:"type"` // team or project
	TeamID       string    `json:"team_id"`
	Threshold    int       `json:"threshold"` // 50, 80, 90, 100
	CurrentSpend float64   `json:"current_spend"`
	BudgetLimit  float64   `json:"budget_limit"`
	PercentUsed  float64   `json:"percent_used"`
	Timestamp    time.Time `json:"timestamp"`
}

// BudgetAlertManager handles budget alerts
type BudgetAlertManager struct {
	config *BudgetConfig
}

// NewBudgetAlertManager creates an alert manager
func NewBudgetAlertManager(config *BudgetConfig) *BudgetAlertManager {
	return &BudgetAlertManager{config: config}
}

// SendBudgetAlert sends a budget alert
func (m *BudgetAlertManager) SendBudgetAlert(alert BudgetAlert) {
	emoji := "⚠️"
	if alert.Threshold >= 90 {
		emoji = "🚨"
	}

	fmt.Printf("%s [BUDGET ALERT] %s (%s): %.0f%% of $%.2f budget used ($%.2f)\n",
		emoji, alert.BudgetName, alert.Type, alert.PercentUsed, alert.BudgetLimit, alert.CurrentSpend)

	// Send to webhooks
	for _, webhook := range m.config.AlertWebhooks {
		go m.sendToWebhook(webhook, alert)
	}

	// Send to Slack
	if m.config.SlackWebhook != "" {
		go m.sendToSlack(alert)
	}
}

func (m *BudgetAlertManager) sendToWebhook(url string, alert BudgetAlert) {
	fmt.Printf("[Budget Alert] Would POST to %s\n", url)
}

func (m *BudgetAlertManager) sendToSlack(alert BudgetAlert) {
	fmt.Printf("[Budget Alert] Would send to Slack\n")
}
