package memory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LedgerManager handles persistent project memory
type LedgerManager struct {
	logFile   string
	maxSizeMB int
	mu        sync.RWMutex
}

// LedgerEntry represents a single memory entry
type LedgerEntry struct {
	Timestamp   time.Time `json:"ts"`
	Decision    string    `json:"decision"`
	AgentID     string    `json:"agent_id"`
	ContextHash string    `json:"context_hash"`
	Rationale   string    `json:"rationale"`
	TaskID      string    `json:"task_id,omitempty"`
}

// NewLedgerManager creates a new ledger manager
func NewLedgerManager(logDir string, maxSizeMB int) (*LedgerManager, error) {
	if _, err := os.Stat(logDir); os.IsNotExist(err) {
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return nil, err
		}
	}

	return &LedgerManager{
		logFile:   filepath.Join(logDir, "ledger.jsonl"),
		maxSizeMB: maxSizeMB,
	}, nil
}

// Append adds a new entry to the ledger
func (m *LedgerManager) Append(entry *LedgerEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	f, err := os.OpenFile(m.logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(append(data, '\n'))
	return err
}

// GetEntries retrieves entries matching criteria
func (m *LedgerManager) GetEntries(agentID string, limit int) ([]*LedgerEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := os.ReadFile(m.logFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []*LedgerEntry{}, nil
		}
		return nil, err
	}

	lines := splitLines(string(data))
	var entries []*LedgerEntry

	for i := len(lines) - 1; i >= 0 && len(entries) < limit; i-- {
		line := lines[i]
		if line == "" {
			continue
		}

		var entry LedgerEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		if agentID == "" || entry.AgentID == agentID {
			entries = append(entries, &entry)
		}
	}

	return entries, nil
}

// GetByContextHash retrieves entries with matching context hash
func (m *LedgerManager) GetByContextHash(contextHash string) ([]*LedgerEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := os.ReadFile(m.logFile)
	if err != nil {
		if os.IsNotExist(err) {
			return []*LedgerEntry{}, nil
		}
		return nil, err
	}

	lines := splitLines(string(data))
	var entries []*LedgerEntry

	for _, line := range lines {
		if line == "" {
			continue
		}

		var entry LedgerEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		if entry.ContextHash == contextHash {
			entries = append(entries, &entry)
		}
	}

	return entries, nil
}

// GetRecentDecisions retrieves recent decisions across all agents
func (m *LedgerManager) GetRecentDecisions(limit int) ([]*LedgerEntry, error) {
	return m.GetEntries("", limit)
}

// Cleanup rotates log if it exceeds max size
func (m *LedgerManager) Cleanup() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	info, err := os.Stat(m.logFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	maxSizeBytes := int64(m.maxSizeMB * 1024 * 1024)
	if info.Size() <= maxSizeBytes {
		return nil
	}

	// Rotate log
	backupFile := m.logFile + ".old"
	os.Remove(backupFile) // Remove old backup
	if err := os.Rename(m.logFile, backupFile); err != nil {
		return err
	}

	// Keep last N entries from old log
	data, err := os.ReadFile(backupFile)
	if err != nil {
		return nil // Start fresh if can't read
	}

	lines := splitLines(string(data))
	start := len(lines) - 1000 // Keep last 1000 entries
	if start < 0 {
		start = 0
	}

	f, err := os.Create(m.logFile)
	if err != nil {
		return err
	}
	defer f.Close()

	for _, line := range lines[start:] {
		if line != "" {
			f.WriteString(line + "\n")
		}
	}

	return nil
}

// GetStats returns ledger statistics
func (m *LedgerManager) GetStats() (*LedgerStats, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	info, err := os.Stat(m.logFile)
	if err != nil {
		if os.IsNotExist(err) {
			return &LedgerStats{}, nil
		}
		return nil, err
	}

	data, err := os.ReadFile(m.logFile)
	if err != nil {
		return nil, err
	}

	lines := splitLines(string(data))
	totalEntries := 0
	agentCounts := make(map[string]int)

	for _, line := range lines {
		if line == "" {
			continue
		}

		var entry LedgerEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		totalEntries++
		agentCounts[entry.AgentID]++
	}

	return &LedgerStats{
		TotalEntries:  totalEntries,
		FileSizeBytes: info.Size(),
		AgentCounts:   agentCounts,
	}, nil
}

// LedgerStats holds ledger statistics
type LedgerStats struct {
	TotalEntries  int            `json:"total_entries"`
	FileSizeBytes int64          `json:"file_size_bytes"`
	AgentCounts   map[string]int `json:"agent_counts"`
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
