package debug

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Session represents an interactive debugging session
type Session struct {
	mu        sync.Mutex
	id        string
	language  string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderr    io.ReadCloser
	outputCh  chan string
	done      chan struct{}
	timeout   time.Duration
	startedAt time.Time
}

// Action represents a debug action
type Action string

const (
	ActionInspect  Action = "inspect"
	ActionStep     Action = "step"
	ActionContinue Action = "continue"
	ActionBreak    Action = "break"
	ActionPrint    Action = "print"
	ActionStack    Action = "stack"
)

// DebugRequest contains a debug command
type DebugRequest struct {
	Tool     string            `json:"tool"`
	Language string            `json:"lang"`
	Action   Action            `json:"action"`
	Target   string            `json:"target,omitempty"` // file:line or variable name
	Options  map[string]string `json:"options,omitempty"`
}

// NewSession creates a new debugging session
func NewSession(id, language string, timeout time.Duration) *Session {
	if timeout <= 0 {
		timeout = 30 * time.Second // Default 30s timeout
	}
	
	return &Session{
		id:       id,
		language: language,
		outputCh: make(chan string, 100),
		done:     make(chan struct{}),
		timeout:  timeout,
	}
}

// Start launches the debugger for the specified language
func (s *Session) Start(ctx context.Context, workDir string, args []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	var debugger string
	var debuggerArgs []string
	
	switch s.language {
	case "go":
		debugger = "dlv"
		debuggerArgs = append([]string{"debug", "--headless", "--listen=:2345", "--api-version=2"}, args...)
	case "python":
		debugger = "python"
		debuggerArgs = append([]string{"-m", "pdb"}, args...)
	case "typescript", "javascript":
		debugger = "node"
		debuggerArgs = append([]string{"--inspect-brk"}, args...)
	default:
		return fmt.Errorf("unsupported language: %s", s.language)
	}
	
	s.cmd = exec.CommandContext(ctx, debugger, debuggerArgs...)
	s.cmd.Dir = workDir
	s.cmd.Env = append(s.cmd.Environ(), "DEBUG=true")
	
	var err error
	s.stdin, err = s.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}
	
	s.stdout, err = s.cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}
	
	s.stderr, err = s.cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("failed to create stderr pipe: %w", err)
	}
	
	if err := s.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start debugger: %w", err)
	}
	
	s.startedAt = time.Now()
	
	// Start output streaming goroutines
	go s.streamOutput(s.stdout, "stdout")
	go s.streamOutput(s.stderr, "stderr")
	
	// Start timeout watcher
	go s.watchTimeout()
	
	return nil
}

// Execute sends a command to the debugger and returns the output
func (s *Session) Execute(action Action, target string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if s.cmd == nil || s.cmd.Process == nil {
		return "", fmt.Errorf("debugger not started")
	}
	
	var command string
	switch action {
	case ActionInspect:
		command = fmt.Sprintf("print %s\n", target)
	case ActionStep:
		command = "step\n"
	case ActionContinue:
		command = "continue\n"
	case ActionBreak:
		command = fmt.Sprintf("break %s\n", target)
	case ActionPrint:
		command = fmt.Sprintf("p %s\n", target)
	case ActionStack:
		command = "bt\n" // backtrace
	default:
		command = fmt.Sprintf("%s\n", target)
	}
	
	if _, err := s.stdin.Write([]byte(command)); err != nil {
		return "", fmt.Errorf("failed to send command: %w", err)
	}
	
	// Wait for output with timeout
	select {
	case output := <-s.outputCh:
		return output, nil
	case <-time.After(5 * time.Second):
		return "", fmt.Errorf("timeout waiting for debugger response")
	}
}

// GetState retrieves current debugger state
func (s *Session) GetState() (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	state := map[string]interface{}{
		"id":         s.id,
		"language":   s.language,
		"running":    s.cmd != nil && s.cmd.Process != nil,
		"started_at": s.startedAt,
		"uptime_sec": time.Since(s.startedAt).Seconds(),
	}
	
	if s.cmd != nil && s.cmd.Process != nil {
		state["pid"] = s.cmd.Process.Pid
	}
	
	return state, nil
}

// Close terminates the debugging session
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	close(s.done)
	
	if s.stdin != nil {
		s.stdin.Close()
	}
	
	if s.cmd != nil && s.cmd.Process != nil {
		// Try graceful shutdown first
		s.cmd.Process.Signal(syscall.SIGTERM)
		
		// Force kill after 2 seconds
		time.Sleep(2 * time.Second)
		if s.cmd.Process != nil {
			s.cmd.Process.Kill()
		}
	}
	
	close(s.outputCh)
	
	return nil
}

// streamOutput reads from a pipe and sends to output channel
func (s *Session) streamOutput(r io.Reader, streamType string) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		select {
		case s.outputCh <- fmt.Sprintf("[%s] %s", streamType, line):
		case <-s.done:
			return
		}
	}
}

// watchTimeout kills the session if it exceeds the timeout
func (s *Session) watchTimeout() {
	timer := time.NewTimer(s.timeout)
	defer timer.Stop()
	
	select {
	case <-timer.C:
		s.Close()
	case <-s.done:
		return
	}
}

// GetOutputChannel returns the output channel for streaming
func (s *Session) GetOutputChannel() <-chan string {
	return s.outputCh
}

// IsRunning checks if the session is still active
func (s *Session) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cmd != nil && s.cmd.Process != nil
}
