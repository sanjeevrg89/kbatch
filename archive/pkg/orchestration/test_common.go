//go:build ignore

package orchestration

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/stretchr/testify/mock"
)

// MockOracleClient implements OracleClient interface for testing
type MockOracleClient struct {
	mock.Mock
}

func (m *MockOracleClient) DeployJob(ctx context.Context, resource interface{}) error {
	args := m.Called(ctx, resource)
	return args.Error(0)
}

func (m *MockOracleClient) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	args := m.Called(ctx, jobName, apiVersion, kind)
	return args.String(0), args.Error(1)
}

// MockGCPClient implements GCPClient interface for testing
type MockGCPClient struct {
	mock.Mock
}

func (m *MockGCPClient) DeployJob(ctx context.Context, resource interface{}) error {
	args := m.Called(ctx, resource)
	return args.Error(0)
}

func (m *MockGCPClient) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	args := m.Called(ctx, jobName, apiVersion, kind)
	return args.String(0), args.Error(1)
}

// MockOrchestratorClientSync is a mock implementation for testing sync operations
type MockOrchestratorClientSync struct {
	mock.Mock
}

func (m *MockOrchestratorClientSync) ListJobs(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockOrchestratorClientSync) PullState(ctx context.Context, jobID string) (*JobState, error) {
	args := m.Called(ctx, jobID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*JobState), args.Error(1)
}

func (m *MockOrchestratorClientSync) PushState(ctx context.Context, jobID string, state *JobState) error {
	args := m.Called(ctx, jobID, state)
	return args.Error(0)
}

func (m *MockOrchestratorClientSync) GetStatus(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

// MockOrchestratorClientBasic is a basic map-based mock for testing
type MockOrchestratorClientBasic struct {
	jobs map[string]*JobState
}

func NewMockOrchestratorClientBasic() *MockOrchestratorClientBasic {
	return &MockOrchestratorClientBasic{
		jobs: make(map[string]*JobState),
	}
}

func (m *MockOrchestratorClientBasic) PullState(ctx context.Context, jobID string) (*JobState, error) {
	state, ok := m.jobs[jobID]
	if !ok {
		return nil, fmt.Errorf("job not found: %s", jobID)
	}
	return state, nil
}

func (m *MockOrchestratorClientBasic) PushState(ctx context.Context, jobID string, state *JobState) error {
	m.jobs[jobID] = state
	return nil
}

func (m *MockOrchestratorClientBasic) ListJobs(ctx context.Context) ([]string, error) {
	jobs := make([]string, 0, len(m.jobs))
	for jobID := range m.jobs {
		jobs = append(jobs, jobID)
	}
	return jobs, nil
}

func (m *MockOrchestratorClientBasic) GetStatus(ctx context.Context) error {
	return nil
}

func (m *MockOrchestratorClientBasic) AddJob(state *JobState) {
	m.jobs[state.JobID] = state
}

// MockRoutingRepository is a mock implementation of RoutingRepository
type MockRoutingRepository struct {
	mock.Mock
}

func (m *MockRoutingRepository) RecordRoutingDecision(ctx context.Context, history *db.CloudRoutingHistory) error {
	args := m.Called(ctx, history)
	return args.Error(0)
}

// MockJobRepositoryExtended is a mock for extended job repository operations
type MockJobRepositoryExtended struct {
	mock.Mock
}

func (m *MockJobRepositoryExtended) GetRunningJobs(ctx context.Context) ([]*db.Job, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*db.Job), args.Error(1)
}

func (m *MockJobRepositoryExtended) UpdateJobCompleted(ctx context.Context, jobID uuid.UUID, exitCode int, gpuHours float64) error {
	args := m.Called(ctx, jobID, exitCode, gpuHours)
	return args.Error(0)
}

func (m *MockJobRepositoryExtended) UpdateJobStarted(ctx context.Context, jobID uuid.UUID) error {
	args := m.Called(ctx, jobID)
	return args.Error(0)
}

func (m *MockJobRepositoryExtended) UpdateJobError(ctx context.Context, jobID uuid.UUID, errorMsg string) error {
	args := m.Called(ctx, jobID, errorMsg)
	return args.Error(0)
}

func (m *MockJobRepositoryExtended) UpdateJobStatus(ctx context.Context, jobID uuid.UUID, status string) error {
	args := m.Called(ctx, jobID, status)
	return args.Error(0)
}

// MockJobRepository is a common mock implementation of JobRepository for testing
type MockJobRepository struct {
	mock.Mock
}

func (m *MockJobRepository) GetPendingJobs(ctx context.Context, limit int) ([]*db.Job, error) {
	args := m.Called(ctx, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*db.Job), args.Error(1)
}

func (m *MockJobRepository) GetJob(ctx context.Context, id uuid.UUID) (*db.Job, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*db.Job), args.Error(1)
}

func (m *MockJobRepository) UpdateJob(ctx context.Context, job *db.Job) error {
	args := m.Called(ctx, job)
	return args.Error(0)
}

func (m *MockJobRepository) UpdateJobStatus(ctx context.Context, id uuid.UUID, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// MockCoreWeaveClient is a common mock implementation for testing
type MockCoreWeaveClient struct {
	mock.Mock
}

func (m *MockCoreWeaveClient) DeployJob(ctx context.Context, resource interface{}) error {
	args := m.Called(ctx, resource)
	return args.Error(0)
}

func (m *MockCoreWeaveClient) GetJobStatus(ctx context.Context, jobName, apiVersion, kind string) (string, error) {
	args := m.Called(ctx, jobName, apiVersion, kind)
	return args.String(0), args.Error(1)
}

