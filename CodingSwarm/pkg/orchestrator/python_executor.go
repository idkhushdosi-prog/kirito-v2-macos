package orchestrator

import (
"bufio"
"fmt"
"io"
"os"
"os/exec"
"path/filepath"
"strings"
"syscall"
)

// executePythonModel runs the MLX executor with the given parameters
func executePythonModel(modelPath, prompt, skillFile string, outputChan chan<- string) error {
// Create temporary prompt file
tmpDir := os.TempDir()
promptFile := filepath.Join(tmpDir, "swarm_prompt.txt")

if err := os.WriteFile(promptFile, []byte(prompt), 0644); err != nil {
return fmt.Errorf("failed to write prompt file: %w", err)
}
defer os.Remove(promptFile)

// Build command
cmd := exec.Command(
"python3",
"scripts/mlx_executor.py",
"--model", modelPath,
"--prompt", promptFile,
"--skill_file", skillFile,
"--output_format", "stream",
)

// Set process group for killing children
cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

// Get stdout pipe
stdout, err := cmd.StdoutPipe()
if err != nil {
return fmt.Errorf("failed to get stdout: %w", err)
}

// Get stderr pipe for logging
stderr, err := cmd.StderrPipe()
if err != nil {
return fmt.Errorf("failed to get stderr: %w", err)
}

// Start command
if err := cmd.Start(); err != nil {
return fmt.Errorf("failed to start mlx_executor: %w", err)
}

// Set PID for cleanup
SetPythonPID(cmd.Process.Pid)

// Stream stdout
go streamOutput(stdout, outputChan)

// Log stderr
go func() {
scanner := bufio.NewScanner(stderr)
for scanner.Scan() {
line := scanner.Text()
if strings.Contains(line, "ERROR") {
fmt.Fprintf(os.Stderr, "[MLX] %s\n", line)
}
}
}()

// Wait for completion
if err := cmd.Wait(); err != nil {
if exitErr, ok := err.(*exec.ExitError); ok {
if exitErr.ExitCode() == -9 || exitErr.ExitCode() == 137 {
// Process was killed (expected during cleanup)
return nil
}
return fmt.Errorf("mlx_executor exited with code %d", exitErr.ExitCode())
}
return fmt.Errorf("mlx_executor failed: %w", err)
}

return nil
}

// streamOutput reads from reader and sends lines to channel
func streamOutput(r io.Reader, outputChan chan<- string) {
scanner := bufio.NewScanner(r)
for scanner.Scan() {
line := scanner.Text()
if line == "DONE" {
break
}
select {
case outputChan <- line:
default:
// Channel full, skip
}
}
}
