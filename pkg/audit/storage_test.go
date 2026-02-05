package audit

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostgreSQLStorage_BuildWhereClause(t *testing.T) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	tests := []struct {
		name   string
		filter AuditFilter
		check  func(t *testing.T, where string, args []interface{})
	}{
		{
			name: "empty filter",
			filter: AuditFilter{},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Empty(t, where)
				assert.Empty(t, args)
			},
		},
		{
			name: "time range filter",
			filter: AuditFilter{
				StartTime: ptrTime(time.Now().Add(-24 * time.Hour)),
				EndTime:   ptrTime(time.Now()),
			},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Contains(t, where, "timestamp >=")
				assert.Contains(t, where, "timestamp <=")
				assert.Len(t, args, 2)
			},
		},
		{
			name: "event types filter",
			filter: AuditFilter{
				EventTypes: []EventType{JobSubmit, JobCancel},
			},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Contains(t, where, "event_type IN")
				assert.Len(t, args, 2)
			},
		},
		{
			name: "user IDs filter",
			filter: AuditFilter{
				UserIDs: []string{"user-1", "user-2"},
			},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Contains(t, where, "user_id IN")
				assert.Len(t, args, 2)
			},
		},
		{
			name: "search query filter",
			filter: AuditFilter{
				SearchQuery: "test query",
			},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Contains(t, where, "message ILIKE")
				assert.Len(t, args, 1)
			},
		},
		{
			name: "combined filter",
			filter: AuditFilter{
				StartTime:    ptrTime(time.Now().Add(-24 * time.Hour)),
				EventTypes:   []EventType{JobSubmit},
				Severities:   []EventSeverity{SeverityError},
				SearchQuery:  "error",
			},
			check: func(t *testing.T, where string, args []interface{}) {
				assert.Contains(t, where, "timestamp >=")
				assert.Contains(t, where, "event_type IN")
				assert.Contains(t, where, "severity IN")
				assert.Contains(t, where, "message ILIKE")
				assert.GreaterOrEqual(t, len(args), 4)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			where, args := storage.buildWhereClause(tt.filter)
			tt.check(t, where, args)
		})
	}
}

func TestPostgreSQLStorage_ExportJSON(t *testing.T) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	events := []*AuditEvent{
		{
			ID:        "1",
			Timestamp: time.Now(),
			EventType: JobSubmit,
			Severity:  SeverityInfo,
			Result:    ResultSuccess,
			Message:   "Test event 1",
		},
		{
			ID:        "2",
			Timestamp: time.Now(),
			EventType: JobCancel,
			Severity:  SeverityWarning,
			Result:    ResultSuccess,
			Message:   "Test event 2",
		},
	}

	tmpDir := os.TempDir()
	filePath := filepath.Join(tmpDir, "test_export.json")

	err := storage.exportJSON(events, filePath, false)
	assert.NoError(t, err)

	// Verify file exists
	_, err = os.Stat(filePath)
	assert.NoError(t, err)

	// Verify content
	data, err := os.ReadFile(filePath)
	assert.NoError(t, err)

	var exportedEvents []*AuditEvent
	err = json.Unmarshal(data, &exportedEvents)
	assert.NoError(t, err)
	assert.Len(t, exportedEvents, 2)

	// Cleanup
	os.Remove(filePath)
}

func TestPostgreSQLStorage_ExportCSV(t *testing.T) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	events := []*AuditEvent{
		{
			ID:           "1",
			Timestamp:    time.Now(),
			EventType:    JobSubmit,
			Severity:     SeverityInfo,
			Result:       ResultSuccess,
			UserID:       "user-123",
			Username:     "testuser",
			ResourceID:   "job-456",
			ResourceType: "job",
			IPAddress:    "192.168.1.1",
			Message:      "Test event 1",
			ClusterID:    "cluster-1",
			NodeID:       "node-1",
		},
	}

	tmpDir := os.TempDir()
	filePath := filepath.Join(tmpDir, "test_export.csv")

	err := storage.exportCSV(events, filePath, false)
	assert.NoError(t, err)

	// Verify file exists
	_, err = os.Stat(filePath)
	assert.NoError(t, err)

	// Verify content
	file, err := os.Open(filePath)
	assert.NoError(t, err)
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	assert.NoError(t, err)

	// Header + 1 data row
	assert.Len(t, records, 2)

	// Verify header
	expectedHeaders := []string{
		"ID", "Timestamp", "EventType", "Severity", "Result",
		"UserID", "Username", "ResourceID", "ResourceType",
		"IPAddress", "Message", "ClusterID", "NodeID",
	}
	assert.Equal(t, expectedHeaders, records[0])

	// Verify data row
	assert.Equal(t, "1", records[1][0])
	assert.Equal(t, "user-123", records[1][5])
	assert.Equal(t, "testuser", records[1][6])

	// Cleanup
	os.Remove(filePath)
}

func TestPostgreSQLStorage_ExportCSVWithHashes(t *testing.T) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	events := []*AuditEvent{
		{
			ID:         "1",
			Timestamp:  time.Now(),
			EventType:  JobSubmit,
			Severity:   SeverityInfo,
			Result:     ResultSuccess,
			EventHash:  "hash123",
			PrevHash:   "prevhash456",
			Signature:  "signature789",
		},
	}

	tmpDir := os.TempDir()
	filePath := filepath.Join(tmpDir, "test_export_hashes.csv")

	err := storage.exportCSV(events, filePath, true)
	assert.NoError(t, err)

	// Verify file exists
	file, err := os.Open(filePath)
	assert.NoError(t, err)
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	assert.NoError(t, err)

	// Verify headers include hash fields
	assert.Contains(t, records[0], "EventHash")
	assert.Contains(t, records[0], "PrevHash")
	assert.Contains(t, records[0], "Signature")

	// Verify data includes hashes
	hashIdx := indexOf(records[0], "EventHash")
	assert.Equal(t, "hash123", records[1][hashIdx])

	// Cleanup
	os.Remove(filePath)
}

func TestAuditFilter_TimeRange(t *testing.T) {
	now := time.Now()
	startTime := now.Add(-24 * time.Hour)
	endTime := now

	filter := AuditFilter{
		StartTime: &startTime,
		EndTime:   &endTime,
	}

	assert.NotNil(t, filter.StartTime)
	assert.NotNil(t, filter.EndTime)
	assert.True(t, filter.EndTime.After(*filter.StartTime))
}

func TestExportOptions_Validation(t *testing.T) {
	tests := []struct {
		name    string
		options ExportOptions
		valid   bool
	}{
		{
			name: "valid JSON export",
			options: ExportOptions{
				Format:        ExportFormatJSON,
				IncludeHashes: true,
				Compress:      false,
			},
			valid: true,
		},
		{
			name: "valid CSV export",
			options: ExportOptions{
				Format:        ExportFormatCSV,
				IncludeHashes: false,
				Compress:      false,
			},
			valid: true,
		},
		{
			name: "valid XML export",
			options: ExportOptions{
				Format:        ExportFormatXML,
				IncludeHashes: false,
				Compress:      true,
				Encrypt:       true,
			},
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify format is valid
			assert.Contains(t, []ExportFormat{
				ExportFormatJSON,
				ExportFormatCSV,
				ExportFormatXML,
			}, tt.options.Format)
		})
	}
}

func TestSIEMConfig_Validation(t *testing.T) {
	tests := []struct {
		name   string
		config SIEMConfig
		valid  bool
	}{
		{
			name: "valid Elasticsearch config",
			config: SIEMConfig{
				Format:    SIEMFormatElasticsearch,
				Endpoint:  "http://localhost:9200",
				Index:     "audit-logs",
				BatchSize: 100,
				Timeout:   30 * time.Second,
			},
			valid: true,
		},
		{
			name: "valid Splunk config",
			config: SIEMConfig{
				Format:     SIEMFormatSplunk,
				Endpoint:   "http://localhost:8088",
				Token:      "test-token",
				Source:     "quantumhpc",
				Sourcetype: "json",
				BatchSize:  50,
			},
			valid: true,
		},
		{
			name: "valid CloudWatch config",
			config: SIEMConfig{
				Format:    SIEMFormatCloudWatch,
				Endpoint:  "https://logs.us-east-1.amazonaws.com",
				Index:     "quantumhpc-logs",
				BatchSize: 25,
			},
			valid: true,
		},
		{
			name: "valid Fluentd config",
			config: SIEMConfig{
				Format:    SIEMFormatFluentd,
				Endpoint:  "http://localhost:24224",
				BatchSize: 100,
			},
			valid: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify format is valid
			assert.Contains(t, []SIEMFormat{
				SIEMFormatElasticsearch,
				SIEMFormatSplunk,
				SIEMFormatCloudWatch,
				SIEMFormatFluentd,
			}, tt.config.Format)

			// Verify required fields based on format
			if tt.config.Format == SIEMFormatElasticsearch {
				assert.NotEmpty(t, tt.config.Index)
			}
			if tt.config.Format == SIEMFormatSplunk {
				assert.NotEmpty(t, tt.config.Source)
				assert.NotEmpty(t, tt.config.Sourcetype)
			}
		})
	}
}

func TestRetentionPolicy_Validation(t *testing.T) {
	policies := []*RetentionPolicy{
		{
			Name:            "standard",
			Description:     "Standard 90-day retention",
			RetentionPeriod: 90 * 24 * time.Hour,
			ComplianceMode:  false,
		},
		{
			Name:            "compliance",
			Description:     "7-year compliance retention",
			RetentionPeriod: 7 * 365 * 24 * time.Hour,
			ComplianceMode:  true,
			EventTypes: []EventType{
				SecurityAlert,
				ComplianceAudit,
				DataExport,
			},
		},
	}

	for _, policy := range policies {
		assert.NotEmpty(t, policy.Name)
		assert.NotEmpty(t, policy.Description)
		assert.Greater(t, policy.RetentionPeriod, time.Duration(0))
	}
}

// Helper functions
func ptrTime(t time.Time) *time.Time {
	return &t
}

func indexOf(slice []string, item string) int {
	for i, s := range slice {
		if s == item {
			return i
		}
	}
	return -1
}

// Benchmark tests
func BenchmarkBuildWhereClause(b *testing.B) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	filter := AuditFilter{
		StartTime:     ptrTime(time.Now().Add(-24 * time.Hour)),
		EndTime:       ptrTime(time.Now()),
		EventTypes:    []EventType{JobSubmit, JobCancel, JobComplete},
		Severities:    []EventSeverity{SeverityError, SeverityWarning},
		UserIDs:       []string{"user-1", "user-2", "user-3"},
		ResourceTypes: []string{"pod", "service", "deployment"},
		SearchQuery:   "test error",
		Limit:         100,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = storage.buildWhereClause(filter)
	}
}

func BenchmarkExportJSON(b *testing.B) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	events := make([]*AuditEvent, 1000)
	for i := 0; i < len(events); i++ {
		events[i] = &AuditEvent{
			ID:        string(rune(i)),
			Timestamp: time.Now(),
			EventType: JobSubmit,
			Severity:  SeverityInfo,
			Result:    ResultSuccess,
			Message:   "Test event",
		}
	}

	tmpDir := os.TempDir()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filePath := filepath.Join(tmpDir, "bench_export.json")
		_ = storage.exportJSON(events, filePath, false)
		os.Remove(filePath)
	}
}

func BenchmarkExportCSV(b *testing.B) {
	storage := &PostgreSQLStorage{
		logger: zap.NewNop(),
	}

	events := make([]*AuditEvent, 1000)
	for i := 0; i < len(events); i++ {
		events[i] = &AuditEvent{
			ID:           string(rune(i)),
			Timestamp:    time.Now(),
			EventType:    JobSubmit,
			Severity:     SeverityInfo,
			Result:       ResultSuccess,
			UserID:       "user-123",
			Username:     "testuser",
			ResourceID:   "job-456",
			ResourceType: "job",
			IPAddress:    "192.168.1.1",
			Message:      "Test event",
			ClusterID:    "cluster-1",
			NodeID:       "node-1",
		}
	}

	tmpDir := os.TempDir()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		filePath := filepath.Join(tmpDir, "bench_export.csv")
		_ = storage.exportCSV(events, filePath, false)
		os.Remove(filePath)
	}
}
