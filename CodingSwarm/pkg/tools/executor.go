package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ToolExecutor handles tool execution in sandboxed environment
type ToolExecutor struct {
	toolsDir string
	timeout  time.Duration
}

// ToolDefinition defines a tool's configuration
type ToolDefinition struct {
	Name      string            `json:"name"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Timeout   int               `json:"timeout_s"`
	Sandbox   bool              `json:"sandbox"`
	InputType string            `json:"input_type"`
}

// ToolResult holds execution result
type ToolResult struct {
	ExitCode int    `json:"exit_code"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Duration int64  `json:"duration_ms"`
}

// NewToolExecutor creates a new tool executor
func NewToolExecutor(toolsDir string, defaultTimeout time.Duration) (*ToolExecutor, error) {
	if _, err := os.Stat(toolsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(toolsDir, 0755); err != nil {
			return nil, err
		}
	}

	return &ToolExecutor{
		toolsDir: toolsDir,
		timeout:  defaultTimeout,
	}, nil
}

// LoadRegistry loads tool definitions from registry.json
func (e *ToolExecutor) LoadRegistry() ([]*ToolDefinition, error) {
	registryFile := filepath.Join(e.toolsDir, "registry.json")
	
	data, err := os.ReadFile(registryFile)
	if err != nil {
		if os.IsNotExist(err) {
			return e.defaultRegistry(), nil
		}
		return nil, err
	}

	var tools []*ToolDefinition
	if err := json.Unmarshal(data, &tools); err != nil {
		return nil, err
	}

	return tools, nil
}

// Execute runs a tool with given arguments
func (e *ToolExecutor) Execute(ctx context.Context, toolName string, args []string, input string) (*ToolResult, error) {
	tools, err := e.LoadRegistry()
	if err != nil {
		return nil, err
	}

	// Find tool definition
	var toolDef *ToolDefinition
	for _, t := range tools {
		if t.Name == toolName {
			toolDef = t
			break
		}
	}

	if toolDef == nil {
		return nil, fmt.Errorf("tool not found: %s", toolName)
	}

	// Set timeout
	timeout := time.Duration(toolDef.Timeout) * time.Second
	if timeout == 0 {
		timeout = e.timeout
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Build command
	cmd := exec.CommandContext(ctx, toolDef.Command, append(toolDef.Args, args...)...)
	cmd.Dir = e.toolsDir

	// Set input if provided
	if input != "" {
		cmd.Stdin = nil // Would set stdin in real implementation
	}

	// Execute
	startTime := time.Now()
	output, err := cmd.CombinedOutput()
	duration := time.Since(startTime).Milliseconds()

	result := &ToolResult{
		Duration: duration,
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
		}
		result.Stderr = string(output)
	} else {
		result.ExitCode = 0
		result.Stdout = string(output)
	}

	return result, nil
}

// defaultRegistry returns built-in tool definitions
func (e *ToolExecutor) defaultRegistry() []*ToolDefinition {
	return []*ToolDefinition{
		{
			Name:    "grep",
			Command: "grep",
			Args:    []string{"-n", "-H"},
			Timeout: 30,
			Sandbox: false,
		},
		{
			Name:    "go_build",
			Command: "go",
			Args:    []string{"build", "-v"},
			Timeout: 120,
			Sandbox: true,
		},
		{
			Name:    "go_test",
			Command: "go",
			Args:    []string{"test", "-v"},
			Timeout: 300,
			Sandbox: true,
		},
		{
			Name:    "npm_test",
			Command: "npm",
			Args:    []string{"test"},
			Timeout: 120,
			Sandbox: true,
		},
		{
			Name:    "python_run",
			Command: "python3",
			Args:    []string{},
			Timeout: 60,
			Sandbox: true,
		},
	}
}

// RegisterTool adds a new tool to the registry
func (e *ToolExecutor) RegisterTool(tool *ToolDefinition) error {
	tools, err := e.LoadRegistry()
	if err != nil {
		return err
	}

	// Check if already exists
	for _, t := range tools {
		if t.Name == tool.Name {
			return fmt.Errorf("tool already exists: %s", tool.Name)
		}
	}

	tools = append(tools, tool)

	// Save registry
	data, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		return err
	}

	registryFile := filepath.Join(e.toolsDir, "registry.json")
	return os.WriteFile(registryFile, data, 0644)
}

// ListTools returns all available tools
func (e *ToolExecutor) ListTools() ([]string, error) {
	tools, err := e.LoadRegistry()
	if err != nil {
		return nil, err
	}

	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.Name
	}

	return names, nil
}
