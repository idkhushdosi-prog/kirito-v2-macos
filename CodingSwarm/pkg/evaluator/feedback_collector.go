package evaluator

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// FeedbackCollector captures execution feedback from agent runs
type FeedbackCollector struct {
	logDir string
}

// ExecutionFeedback represents structured feedback from a task execution
type ExecutionFeedback struct {
	TaskID        string    `json:"task_id"`
	AgentID       string    `json:"agent_id"`
	Timestamp     time.Time `json:"timestamp"`
	ExitCode      int       `json:"exit_code"`
	Stdout        string    `json:"stdout"`
	Stderr        string    `json:"stderr"`
	TestPassRate  float64   `json:"test_pass_rate"`
	LintErrors    []string  `json:"lint_errors"`
	SecurityScore float64   `json:"security_score"`
	ExecTimeMs    int64     `json:"exec_time_ms"`
	PeakRAMMB     float64   `json:"peak_ram_mb"`
	Status        string    `json:"status"`
	ErrorHash     string    `json:"error_hash,omitempty"`
}

// NewFeedbackCollector creates a new feedback collector
func NewFeedbackCollector(logDir string) (*FeedbackCollector, error) {
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return nil, err
		}
	}

	return &FeedbackCollector{
		logDir: logDir,
	}, nil
}

// Collect stores execution feedback to disk
func (c *FeedbackCollector) Collect(feedback *ExecutionFeedback) error {
	data, err := json.Marshal(feedback)
	if err != nil {
		return err
	}

	// Append to JSONL file
	logFile := filepath.Join(c.logDir, "feedback.jsonl")
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(append(data, '\n'))
	return err
}

// GetRecentFeedback retrieves recent feedback entries
func (c *FeedbackCollector) GetRecentFeedback(limit int) ([]*ExecutionFeedback, error) {
	logFile := filepath.Join(c.logDir, "feedback.jsonl")
	
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		return []*ExecutionFeedback{}, nil
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		return nil, err
	}

	lines := splitLines(string(data))
	start := len(lines) - limit
	if start < 0 {
		start = 0
	}

	var feedbacks []*ExecutionFeedback
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			continue
		}

		var fb ExecutionFeedback
		if err := json.Unmarshal([]byte(line), &fb); err != nil {
			continue
		}
		feedbacks = append(feedbacks, &fb)
	}

	return feedbacks, nil
}

// GetFeedbackByTaskID retrieves feedback for a specific task
func (c *FeedbackCollector) GetFeedbackByTaskID(taskID string) (*ExecutionFeedback, error) {
	logFile := filepath.Join(c.logDir, "feedback.jsonl")
	
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		return nil, os.ErrNotExist
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		return nil, err
	}

	lines := splitLines(string(data))
	for _, line := range lines {
		if line == "" {
			continue
		}

		var fb ExecutionFeedback
		if err := json.Unmarshal([]byte(line), &fb); err != nil {
			continue
		}

		if fb.TaskID == taskID {
			return &fb, nil
		}
	}

	return nil, os.ErrNotExist
}

// GetFeedbackByAgentID retrieves all feedback for a specific agent
func (c *FeedbackCollector) GetFeedbackByAgentID(agentID string) ([]*ExecutionFeedback, error) {
	logFile := filepath.Join(c.logDir, "feedback.jsonl")
	
	if _, err := os.Stat(logFile); os.IsNotExist(err) {
		return []*ExecutionFeedback{}, nil
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		return nil, err
	}

	lines := splitLines(string(data))
	var feedbacks []*ExecutionFeedback
	
	for _, line := range lines {
		if line == "" {
			continue
		}

		var fb ExecutionFeedback
		if err := json.Unmarshal([]byte(line), &fb); err != nil {
			continue
		}

		if fb.AgentID == agentID {
			feedbacks = append(feedbacks, &fb)
		}
	}

	return feedbacks, nil
}

// CalculateAgentStats calculates statistics for an agent
func (c *FeedbackCollector) CalculateAgentStats(agentID string) (*AgentStats, error) {
	feedbacks, err := c.GetFeedbackByAgentID(agentID)
	if err != nil {
		return nil, err
	}

	if len(feedbacks) == 0 {
		return &AgentStats{}, nil
	}

	stats := &AgentStats{
		TotalRuns:      len(feedbacks),
		SuccessfulRuns: 0,
		FailedRuns:     0,
		AvgExecTimeMs:  0,
		AvgPeakRAMMB:   0,
		AvgTestPassRate: 0,
	}

	totalExecTime := int64(0)
	totalRAM := 0.0
	totalTestPass := 0.0

	for _, fb := range feedbacks {
		if fb.ExitCode == 0 {
			stats.SuccessfulRuns++
		} else {
			stats.FailedRuns++
		}

		totalExecTime += fb.ExecTimeMs
		totalRAM += fb.PeakRAMMB
		totalTestPass += fb.TestPassRate
	}

	n := float64(len(feedbacks))
	stats.AvgExecTimeMs = totalExecTime / int64(n)
	stats.AvgPeakRAMMB = totalRAM / n
	stats.AvgTestPassRate = totalTestPass / n
	stats.SuccessRate = float64(stats.SuccessfulRuns) / n

	return stats, nil
}

// AgentStats holds aggregated statistics for an agent
type AgentStats struct {
	TotalRuns       int     `json:"total_runs"`
	SuccessfulRuns  int     `json:"successful_runs"`
	FailedRuns      int     `json:"failed_runs"`
	SuccessRate     float64 `json:"success_rate"`
	AvgExecTimeMs   int64   `json:"avg_exec_time_ms"`
	AvgPeakRAMMB    float64 `json:"avg_peak_ram_mb"`
	AvgTestPassRate float64 `json:"avg_test_pass_rate"`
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
