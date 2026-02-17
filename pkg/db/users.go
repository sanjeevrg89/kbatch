// Package db provides user repository
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// UserRepository handles all user-related database operations
type UserRepository struct {
	client *Client
}

// NewUserRepository creates a new user repository
func NewUserRepository(client *Client) *UserRepository {
	return &UserRepository{client: client}
}

// User represents a user in the database
type User struct {
	ID               uuid.UUID `json:"id"`
	Email            string    `json:"email"`
	Name             string    `json:"name,omitempty"`
	Organization     string    `json:"organization,omitempty"`
	PasswordHash     string    `json:"-"`
	EmailVerified    bool      `json:"email_verified"`
	MaxConcurrentJobs int      `json:"max_concurrent_jobs"`
	MaxGPUs          int       `json:"max_gpus"`
	MaxNodes         int       `json:"max_nodes"`
	MonthlyBudgetUSD float64   `json:"monthly_budget_usd,omitempty"`
	TotalJobs        int       `json:"total_jobs"`
	TotalCostUSD     float64   `json:"total_cost_usd"`
	CurrentJobs      int       `json:"current_jobs"`
	CurrentGPUs      int       `json:"current_gpus"`
	Status           string    `json:"status"`
	Tier             string    `json:"tier"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	LastLoginAt      *time.Time `json:"last_login_at,omitempty"`
}

// UserQuota represents user quota information
type UserQuota struct {
	UserID              uuid.UUID `json:"user_id"`
	CurrentJobs         int       `json:"current_jobs"`
	CurrentGPUs         int       `json:"current_gpus"`
	CurrentCPUs         int       `json:"current_cpus"`
	CurrentCostTodayUSD float64   `json:"current_cost_today_usd"`
	CurrentCostMonthUSD float64   `json:"current_cost_month_usd"`
	MaxConcurrentJobs   int       `json:"max_concurrent_jobs"`
	MaxConcurrentGPUs   int       `json:"max_concurrent_gpus"`
	MaxConcurrentCPUs   int       `json:"max_concurrent_cpus"`
	DailyBudgetUSD      float64   `json:"daily_budget_usd,omitempty"`
	MonthlyBudgetUSD    float64   `json:"monthly_budget_usd,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// CreateUser creates a new user
func (r *UserRepository) CreateUser(ctx context.Context, user *User) error {
	query := `
		INSERT INTO users (
			email, name, organization, password_hash, max_concurrent_jobs,
			max_gpus, max_nodes, monthly_budget_usd, status, tier
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, created_at, updated_at
	`

	err := r.client.QueryRow(ctx, query,
		user.Email, user.Name, user.Organization, user.PasswordHash,
		user.MaxConcurrentJobs, user.MaxGPUs, user.MaxNodes,
		user.MonthlyBudgetUSD, user.Status, user.Tier,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	// Initialize user quota
	return r.initializeUserQuota(ctx, user.ID, user.MaxConcurrentJobs, user.MaxGPUs)
}

// initializeUserQuota creates initial quota record for a user
func (r *UserRepository) initializeUserQuota(ctx context.Context, userID uuid.UUID, maxJobs, maxGPUs int) error {
	query := `
		INSERT INTO user_quotas (user_id, max_concurrent_jobs, max_concurrent_gpus)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO NOTHING
	`

	_, err := r.client.Exec(ctx, query, userID, maxJobs, maxGPUs)
	return err
}

// GetUser retrieves a user by ID
func (r *UserRepository) GetUser(ctx context.Context, id uuid.UUID) (*User, error) {
	query := `
		SELECT
			id, email, name, organization, email_verified, max_concurrent_jobs,
			max_gpus, max_nodes, monthly_budget_usd, total_jobs, total_cost_usd,
			current_jobs, current_gpus, status, tier, created_at, updated_at, last_login_at
		FROM users
		WHERE id = $1
	`

	user := &User{}
	err := r.client.QueryRow(ctx, query, id).Scan(
		&user.ID, &user.Email, &user.Name, &user.Organization, &user.EmailVerified,
		&user.MaxConcurrentJobs, &user.MaxGPUs, &user.MaxNodes, &user.MonthlyBudgetUSD,
		&user.TotalJobs, &user.TotalCostUSD, &user.CurrentJobs, &user.CurrentGPUs,
		&user.Status, &user.Tier, &user.CreatedAt, &user.UpdatedAt, &user.LastLoginAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("user not found: %s", id)
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return user, nil
}

// GetUserByEmail retrieves a user by email
func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	query := `
		SELECT
			id, email, name, organization, password_hash, email_verified,
			max_concurrent_jobs, max_gpus, status, tier, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	user := &User{}
	err := r.client.QueryRow(ctx, query, email).Scan(
		&user.ID, &user.Email, &user.Name, &user.Organization, &user.PasswordHash,
		&user.EmailVerified, &user.MaxConcurrentJobs, &user.MaxGPUs,
		&user.Status, &user.Tier, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("user not found: %s", email)
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return user, nil
}

// GetUserWithQuota retrieves a user with their current quota information
func (r *UserRepository) GetUserWithQuota(ctx context.Context, id uuid.UUID) (*User, *UserQuota, error) {
	query := `
		SELECT
			u.id, u.email, u.name, u.organization, u.max_concurrent_jobs,
			u.max_gpus, u.status, u.tier,
			q.current_jobs, q.current_gpus, q.current_cpus,
			q.current_cost_today_usd, q.current_cost_month_usd,
			q.max_concurrent_jobs, q.max_concurrent_gpus, q.max_concurrent_cpus,
			q.daily_budget_usd, q.monthly_budget_usd
		FROM users u
		LEFT JOIN user_quotas q ON u.id = q.user_id
		WHERE u.id = $1
	`

	user := &User{}
	quota := &UserQuota{}

	err := r.client.QueryRow(ctx, query, id).Scan(
		&user.ID, &user.Email, &user.Name, &user.Organization,
		&user.MaxConcurrentJobs, &user.MaxGPUs, &user.Status, &user.Tier,
		&quota.CurrentJobs, &quota.CurrentGPUs, &quota.CurrentCPUs,
		&quota.CurrentCostTodayUSD, &quota.CurrentCostMonthUSD,
		&quota.MaxConcurrentJobs, &quota.MaxConcurrentGPUs, &quota.MaxConcurrentCPUs,
		&quota.DailyBudgetUSD, &quota.MonthlyBudgetUSD,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil, fmt.Errorf("user not found: %s", id)
		}
		return nil, nil, fmt.Errorf("failed to get user with quota: %w", err)
	}

	quota.UserID = user.ID
	return user, quota, nil
}

// CheckUserQuota checks if a user can submit a job based on their quota
func (r *UserRepository) CheckUserQuota(ctx context.Context, userID uuid.UUID, requestedGPUs, requestedCPUs int) (bool, error) {
	query := `
		SELECT
			CASE
				WHEN q.current_jobs >= q.max_concurrent_jobs THEN FALSE
				WHEN q.current_gpus + $2 > q.max_concurrent_gpus THEN FALSE
				WHEN q.current_cpus + $3 > q.max_concurrent_cpus THEN FALSE
				WHEN q.monthly_budget_usd IS NOT NULL
				 AND q.current_cost_month_usd >= q.monthly_budget_usd THEN FALSE
				ELSE TRUE
			END AS can_submit
		FROM user_quotas q
		WHERE q.user_id = $1
	`

	var canSubmit bool
	err := r.client.QueryRow(ctx, query, userID, requestedGPUs, requestedCPUs).Scan(&canSubmit)
	if err != nil {
		return false, fmt.Errorf("failed to check user quota: %w", err)
	}

	return canSubmit, nil
}

// UpdateUser updates user information
func (r *UserRepository) UpdateUser(ctx context.Context, user *User) error {
	query := `
		UPDATE users
		SET
			name = $2,
			organization = $3,
			max_concurrent_jobs = $4,
			max_gpus = $5,
			monthly_budget_usd = $6,
			status = $7,
			tier = $8,
			updated_at = NOW()
		WHERE id = $1
	`

	tag, err := r.client.Exec(ctx, query,
		user.ID, user.Name, user.Organization, user.MaxConcurrentJobs,
		user.MaxGPUs, user.MonthlyBudgetUSD, user.Status, user.Tier,
	)

	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found: %s", user.ID)
	}

	return nil
}

// UpdateLastLogin updates the last login timestamp for a user
func (r *UserRepository) UpdateLastLogin(ctx context.Context, userID uuid.UUID) error {
	query := `UPDATE users SET last_login_at = NOW() WHERE id = $1`

	_, err := r.client.Exec(ctx, query, userID)
	return err
}

// ListUsers lists all users with pagination
func (r *UserRepository) ListUsers(ctx context.Context, limit, offset int) ([]*User, error) {
	query := `
		SELECT
			id, email, name, organization, status, tier,
			total_jobs, total_cost_usd, created_at
		FROM users
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`

	rows, err := r.client.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	defer rows.Close()

	users := []*User{}
	for rows.Next() {
		user := &User{}
		err := rows.Scan(
			&user.ID, &user.Email, &user.Name, &user.Organization,
			&user.Status, &user.Tier, &user.TotalJobs, &user.TotalCostUSD,
			&user.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, user)
	}

	return users, nil
}

// DeleteUser deletes a user (use with caution)
func (r *UserRepository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM users WHERE id = $1`

	tag, err := r.client.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("user not found: %s", id)
	}

	return nil
}
