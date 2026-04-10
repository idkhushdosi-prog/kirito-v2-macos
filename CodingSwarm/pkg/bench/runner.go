package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// BenchmarkResult stores results from a benchmark run
type BenchmarkResult struct {
	Timestamp    time.Time         `json:"timestamp"`
	Benchmark    string            `json:"benchmark"`
	PassRate     float64           `json:"pass_rate"`
	PassAt1      float64           `json:"pass_at_1"`
	ErrorDist    map[string]int    `json:"error_distribution"`
	RetryCount   int               `json:"retry_count"`
	DurationSecs float64           `json:"duration_secs"`
	Metrics      map[string]float64 `json:"metrics"`
}

// Runner executes benchmarks against the swarm
type Runner struct {
	mu          sync.Mutex
	resultsDir  string
	history     []BenchmarkResult
	threshold   float64 // Minimum pass rate to trigger optimization
}

// NewRunner creates a new benchmark runner
func NewRunner(resultsDir string, threshold float64) *Runner {
	if resultsDir == "" {
		resultsDir = "./bench/results"
	}
	if threshold <= 0 {
		threshold = 0.85 // Default 85% pass rate threshold
	}
	
	return &Runner{
		resultsDir: resultsDir,
		history:    make([]BenchmarkResult, 0),
		threshold:  threshold,
	}
}

// RunHumanEval executes HumanEval benchmark subset
func (r *Runner) RunHumanEval(agentID string) (*BenchmarkResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	start := time.Now()
	
	// HumanEval test cases (subset for 8GB RAM constraint)
	testCases := []struct {
		ID       string
		Prompt   string
		Expected string
	}{
		{"he-1", "def add(a: int, b: int) -> int:", "return a + b"},
		{"he-2", "def fibonacci(n: int) -> int:", "if n <= 1: return n\nreturn fibonacci(n-1) + fibonacci(n-2)"},
		{"he-3", "def is_prime(n: int) -> bool:", "if n < 2: return False\nfor i in range(2, int(n**0.5)+1):\n    if n % i == 0: return False\nreturn True"},
		{"he-4", "def reverse_string(s: str) -> str:", "return s[::-1]"},
		{"he-5", "def find_max(lst: list) -> int:", "return max(lst) if lst else None"},
	}
	
	passed := 0
	errorDist := make(map[string]int)
	
	for _, tc := range testCases {
		// Simulate agent execution (in real impl, this calls the agent)
		success, errType := r.executeTest(agentID, tc.Prompt, tc.Expected)
		if success {
			passed++
		} else {
			errorDist[errType]++
		}
	}
	
	duration := time.Since(start).Seconds()
	passRate := float64(passed) / float64(len(testCases))
	
	result := &BenchmarkResult{
		Timestamp:    start,
		Benchmark:    "HumanEval",
		PassRate:     passRate,
		PassAt1:      passRate,
		ErrorDist:    errorDist,
		DurationSecs: duration,
		Metrics: map[string]float64{
			"total_cases": float64(len(testCases)),
			"passed":      float64(passed),
		},
	}
	
	r.history = append(r.history, *result)
	
	if err := r.saveResults(result); err != nil {
		return result, fmt.Errorf("failed to save results: %w", err)
	}
	
	return result, nil
}

// RunSWEbench executes SWE-bench-lite subset
func (r *Runner) RunSWEbench(agentID string) (*BenchmarkResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	start := time.Now()
	
	// SWE-bench test scenarios (simplified subset)
	scenarios := []struct {
		ID          string
		Description string
		TestScript  string
	}{
		{"swe-1", "Fix off-by-one error", "assert arr[i] == expected"},
		{"swe-2", "Handle null pointer", "assert result is not None"},
		{"swe-3", "Memory leak fix", "assert memory_usage < threshold"},
	}
	
	passed := 0
	errorDist := make(map[string]int)
	
	for _, sc := range scenarios {
		success, errType := r.executeSWETest(agentID, sc.TestScript)
		if success {
			passed++
		} else {
			errorDist[errType]++
		}
	}
	
	duration := time.Since(start).Seconds()
	passRate := float64(passed) / float64(len(scenarios))
	
	result := &BenchmarkResult{
		Timestamp:    start,
		Benchmark:    "SWE-bench-lite",
		PassRate:     passRate,
		PassAt1:      passRate,
		ErrorDist:    errorDist,
		DurationSecs: duration,
		Metrics: map[string]float64{
			"total_scenarios": float64(len(scenarios)),
			"passed":          float64(passed),
		},
	}
	
	r.history = append(r.history, *result)
	
	if err := r.saveResults(result); err != nil {
		return result, fmt.Errorf("failed to save results: %w", err)
	}
	
	return result, nil
}

// executeTest runs a single HumanEval test case
func (r *Runner) executeTest(agentID, prompt, expected string) (bool, string) {
	// In real implementation, this would:
	// 1. Call the agent with the prompt
	// 2. Execute the generated code in sandbox
	// 3. Compare output with expected
	// For now, simulate with placeholder logic
	
	// Placeholder: assume 80% pass rate for testing
	if len(prompt)%3 != 0 {
		return true, ""
	}
	return false, "syntax_error"
}

// executeSWETest runs a single SWE-bench test scenario
func (r *Runner) executeSWETest(agentID, testScript string) (bool, string) {
	// In real implementation, this would:
	// 1. Apply the agent's patch to the codebase
	// 2. Run the test script in sandbox
	// 3. Check if tests pass
	
	// Placeholder: assume 70% pass rate for testing
	if len(testScript)%2 != 0 {
		return true, ""
	}
	return false, "test_failure"
}

// ShouldOptimize checks if pass rate is below threshold
func (r *Runner) ShouldOptimize(result *BenchmarkResult) bool {
	return result.PassRate < r.threshold
}

// GetHistory returns all benchmark results
func (r *Runner) GetHistory() []BenchmarkResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.history
}

// saveResults persists benchmark results to disk
func (r *Runner) saveResults(result *BenchmarkResult) error {
	if err := os.MkdirAll(r.resultsDir, 0755); err != nil {
		return err
	}
	
	filename := filepath.Join(r.resultsDir, fmt.Sprintf("%s_%s.json", 
		result.Benchmark, result.Timestamp.Format("20060102_150405")))
	
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	
	return os.WriteFile(filename, data, 0644)
}

// LoadHistory loads all historical results from disk
func (r *Runner) LoadHistory() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	files, err := filepath.Glob(filepath.Join(r.resultsDir, "*.json"))
	if err != nil {
		return err
	}
	
	r.history = make([]BenchmarkResult, 0)
	
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		
		var result BenchmarkResult
		if err := json.Unmarshal(data, &result); err != nil {
			continue
		}
		
		r.history = append(r.history, result)
	}
	
	return nil
}
