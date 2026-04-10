package ipc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TelemetryManager handles telemetry and metrics collection
type TelemetryManager struct {
	logDir      string
	logFile     *os.File
	mu          sync.RWMutex
	adminChatID string
	rateLimitCh map[string][]int64
	rateLimitMu sync.RWMutex
}

// TelemetryEvent represents a telemetry event
type TelemetryEvent struct {
	Timestamp time.Time `json:"ts"`
	Event     string    `json:"event"`
	AgentID   string    `json:"agent_id,omitempty"`
	TaskID    string    `json:"task_id,omitempty"`
	RAMMB     float64   `json:"ram_mb,omitempty"`
	TempC     float64   `json:"temp_c,omitempty"`
	Status    string    `json:"status"`
	Duration  int64     `json:"duration_ms,omitempty"`
	ErrorHash string    `json:"error_hash,omitempty"`
}

// Telemetry is an alias for TelemetryManager for backward compatibility
type Telemetry = TelemetryManager

// NewTelemetry creates a new telemetry instance (alias for NewTelemetryManager)
func NewTelemetry(logDir, adminChatID string) (*Telemetry, error) {
	return NewTelemetryManager(logDir, adminChatID)
}

// NewTelemetryManager creates a new telemetry manager
func NewTelemetryManager(logDir, adminChatID string) (*TelemetryManager, error) {
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return nil, err
		}
	}

	logFile := filepath.Join(logDir, "swarm.log")
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}

	return &TelemetryManager{
		logDir:      logDir,
		logFile:     f,
		adminChatID: adminChatID,
		rateLimitCh: make(map[string][]int64),
	}, nil
}

// Log records a telemetry event
func (m *TelemetryManager) Log(event *TelemetryEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	_, err = m.logFile.Write(append(data, '\n'))
	return err
}

// LogTaskStart logs task start event
func (m *TelemetryManager) LogTaskStart(taskID, agentID string) error {
	return m.Log(&TelemetryEvent{
		Timestamp: time.Now(),
		Event:     "task_start",
		TaskID:    taskID,
		AgentID:   agentID,
		Status:    "started",
	})
}

// LogTaskComplete logs task completion event
func (m *TelemetryManager) LogTaskComplete(taskID, agentID string, durationMs int64, ramMB float64) error {
	return m.Log(&TelemetryEvent{
		Timestamp: time.Now(),
		Event:     "task_complete",
		TaskID:    taskID,
		AgentID:   agentID,
		Status:    "completed",
		Duration:  durationMs,
		RAMMB:     ramMB,
	})
}

// LogTaskError logs task error event
func (m *TelemetryManager) LogTaskError(taskID, agentID, errorHash string, durationMs int64) error {
	return m.Log(&TelemetryEvent{
		Timestamp: time.Now(),
		Event:     "task_error",
		TaskID:    taskID,
		AgentID:   agentID,
		Status:    "error",
		Duration:  durationMs,
		ErrorHash: errorHash,
	})
}

// CheckRateLimit checks if request is within rate limits
func (m *TelemetryManager) CheckRateLimit(clientID string, minIntervalSecs int64) bool {
	m.rateLimitMu.Lock()
	defer m.rateLimitMu.Unlock()

	now := time.Now().Unix()
	timestamps := m.rateLimitCh[clientID]

	// Filter old timestamps
	var recent []int64
	for _, ts := range timestamps {
		if now-ts < minIntervalSecs {
			recent = append(recent, ts)
		}
	}

	if len(recent) >= 1 {
		m.rateLimitCh[clientID] = recent
		return false
	}

	m.rateLimitCh[clientID] = append(recent, now)
	return true
}

// IsAdmin checks if user is admin
func (m *TelemetryManager) IsAdmin(chatID string) bool {
	return chatID == m.adminChatID
}

// GetRecentEvents retrieves recent telemetry events
func (m *TelemetryManager) GetRecentEvents(limit int) ([]*TelemetryEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := os.ReadFile(filepath.Join(m.logDir, "swarm.log"))
	if err != nil {
		if os.IsNotExist(err) {
			return []*TelemetryEvent{}, nil
		}
		return nil, err
	}

	lines := splitLines(string(data))
	var events []*TelemetryEvent

	for i := len(lines) - 1; i >= 0 && len(events) < limit; i-- {
		line := lines[i]
		if line == "" {
			continue
		}

		var event TelemetryEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		events = append(events, &event)
	}

	return events, nil
}

// GetMetrics returns aggregated metrics
func (m *TelemetryManager) GetMetrics() (*Metrics, error) {
	events, err := m.GetRecentEvents(1000)
	if err != nil {
		return nil, err
	}

	metrics := &Metrics{
		TotalTasks:      0,
		CompletedTasks:  0,
		FailedTasks:     0,
		AvgDurationMs:   0,
		AvgRAMMB:        0,
		RetryCount:      0,
	}

	totalDuration := int64(0)
	totalRAM := 0.0

	for _, event := range events {
		if event.Event == "task_start" {
			metrics.TotalTasks++
		} else if event.Event == "task_complete" {
			metrics.CompletedTasks++
			totalDuration += event.Duration
			totalRAM += event.RAMMB
		} else if event.Event == "task_error" {
			metrics.FailedTasks++
			metrics.RetryCount++
		}
	}

	if metrics.CompletedTasks > 0 {
		metrics.AvgDurationMs = totalDuration / int64(metrics.CompletedTasks)
		metrics.AvgRAMMB = totalRAM / float64(metrics.CompletedTasks)
	}

	return metrics, nil
}

// Metrics holds aggregated telemetry metrics
type Metrics struct {
	TotalTasks     int     `json:"total_tasks"`
	CompletedTasks int     `json:"completed_tasks"`
	FailedTasks    int     `json:"failed_tasks"`
	AvgDurationMs  int64   `json:"avg_duration_ms"`
	AvgRAMMB       float64 `json:"avg_ram_mb"`
	RetryCount     int     `json:"retry_count"`
}

// Close closes the telemetry manager
func (m *TelemetryManager) Close() error {
	return m.logFile.Close()
}

// splitLines splits a string by newlines
func splitLines(s string) []string {
	if s == "" {
		return []string{}
	}

	result := []string{}
	current := ""

	for _, c := range s {
		if c == '\n' {
			result = append(result, current)
			current = ""
		} else {
			current += string(c)
		}
	}

	if current != "" {
		result = append(result, current)
	}

	return result
}
