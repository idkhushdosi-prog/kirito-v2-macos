package sandbox

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/nat"
)

// DockerManager handles sandbox container lifecycle
type DockerManager struct {
	client *client.Client
}

// SandboxConfig holds sandbox configuration
type SandboxConfig struct {
	Image          string            `json:"image"`
	NetworkMode    string            `json:"network_mode"`
	ReadonlyRootfs bool              `json:"readonly_rootfs"`
	Memory         int64             `json:"memory"`
	MemorySwap     int64             `json:"memory_swap"`
	CPUShares      int64             `json:"cpu_shares"`
	AutoRemove     bool              `json:"auto_remove"`
	Env            []string          `json:"env"`
	Cmd            []string          `json:"cmd"`
	WorkingDir     string            `json:"working_dir"`
	Binds          []string          `json:"binds"`
	Labels         map[string]string `json:"labels"`
}

// DefaultSandboxConfig returns secure default sandbox configuration
func DefaultSandboxConfig(workspacePath, taskScript string) *SandboxConfig {
	return &SandboxConfig{
		Image:          "swarm-sandbox:latest",
		NetworkMode:    "none",
		ReadonlyRootfs: true,
		Memory:         268435456, // 256MB
		MemorySwap:     268435456,
		CPUShares:      512,
		AutoRemove:     true,
		Env: []string{
			"LANG=en_US.UTF-8",
			"PYTHONDONTWRITEBYTECODE=1",
		},
		Cmd:        []string{"bash", "/tmp/run_task.sh"},
		WorkingDir: "/tmp/work",
		Binds: []string{
			fmt.Sprintf("%s:/tmp/work:ro", workspacePath),
			fmt.Sprintf("%s:/tmp/run_task.sh:ro", taskScript),
		},
		Labels: map[string]string{
			"swarm.sandbox": "true",
		},
	}
}

// NewDockerManager creates a new Docker manager
func NewDockerManager() (*DockerManager, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &DockerManager{
		client: cli,
	}, nil
}

// RunSandbox executes a task in an isolated sandbox container
func (m *DockerManager) RunSandbox(ctx context.Context, config *SandboxConfig) (*SandboxResult, error) {
	// Convert config to Docker types
	containerConfig := &container.Config{
		Image:      config.Image,
		Env:        config.Env,
		Cmd:        config.Cmd,
		WorkingDir: config.WorkingDir,
		Labels:     config.Labels,
	}

	hostConfig := &container.HostConfig{
		NetworkMode:    container.NetworkMode(config.NetworkMode),
		ReadonlyRootfs: config.ReadonlyRootfs,
		Memory:         config.Memory,
		MemorySwap:     config.MemorySwap,
		CPUShares:      config.CPUShares,
		AutoRemove:     config.AutoRemove,
		Binds:          config.Binds,
	}

	// Create container
	resp, err := m.client.ContainerCreate(ctx, containerConfig, hostConfig, nil, nil, "")
	if err != nil {
		return nil, fmt.Errorf("failed to create container: %w", err)
	}

	containerID := resp.ID

	// Ensure cleanup on error
	defer func() {
		if config.AutoRemove {
			return
		}
		m.client.ContainerRemove(ctx, containerID, types.ContainerRemoveOptions{Force: true})
	}()

	// Start container
	if err := m.client.ContainerStart(ctx, containerID, types.ContainerStartOptions{}); err != nil {
		return nil, fmt.Errorf("failed to start container: %w", err)
	}

	// Wait for completion
	resultC, errC := m.client.ContainerWait(ctx, containerID, container.WaitConditionNotRunning)

	var exitCode int64
	select {
	case result := <-resultC:
		exitCode = result.StatusCode
	case err := <-errC:
		return nil, fmt.Errorf("container wait error: %w", err)
	case <-ctx.Done():
		// Timeout - kill container
		timeout := 5
		m.client.ContainerStop(ctx, containerID, &timeout)
		return nil, fmt.Errorf("container execution timeout")
	}

	// Get logs
	logs, err := m.client.ContainerLogs(ctx, containerID, types.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get container logs: %w", err)
	}
	defer logs.Close()

	stdout, stderr, err := m.readLogs(logs)
	if err != nil {
		return nil, fmt.Errorf("failed to read logs: %w", err)
	}

	return &SandboxResult{
		ExitCode:   int(exitCode),
		Stdout:     stdout,
		Stderr:     stderr,
		ContainerID: containerID,
	}, nil
}

// SandboxResult holds the result of sandbox execution
type SandboxResult struct {
	ExitCode    int    `json:"exit_code"`
	Stdout      string `json:"stdout"`
	Stderr      string `json:"stderr"`
	ContainerID string `json:"container_id"`
	Duration    int64  `json:"duration_ms"`
}

// readLogs reads and separates stdout/stderr from Docker logs
func (m *DockerManager) readLogs(reader io.Reader) (string, string, error) {
	var stdout, stderr string
	
	// Docker logs have a header format: [8 bytes][payload]
	// First byte indicates stream: 1=stdout, 2=stderr
	header := make([]byte, 8)
	
	for {
		n, err := reader.Read(header)
		if err == io.EOF {
			break
		}
		if err != nil {
			return stdout, stderr, err
		}
		if n < 8 {
			break
		}
		
		streamType := header[0]
		payloadSize := int(header[4])<<24 | int(header[5])<<16 | int(header[6])<<8 | int(header[7])
		
		payload := make([]byte, payloadSize)
		_, err = io.ReadFull(reader, payload)
		if err != nil {
			return stdout, stderr, err
		}
		
		if streamType == 1 {
			stdout += string(payload)
		} else if streamType == 2 {
			stderr += string(payload)
		}
	}
	
	return stdout, stderr, nil
}

// PullImage pulls a Docker image if not present
func (m *DockerManager) PullImage(ctx context.Context, imageName string) error {
	// Check if image exists
	_, _, err := m.client.ImageInspectWithRaw(ctx, imageName)
	if err == nil {
		return nil // Image already exists
	}

	// Pull image
	reader, err := m.client.ImagePull(ctx, imageName, types.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("failed to pull image: %w", err)
	}
	defer reader.Close()

	// Read pull output (discard)
	io.Copy(io.Discard, reader)
	return nil
}

// BuildImage builds a Docker image from a Dockerfile
func (m *DockerManager) BuildImage(ctx context.Context, contextDir, dockerfile, tagName string) error {
	opts := types.ImageBuildOptions{
		Dockerfile: dockerfile,
		Tags:       []string{tagName},
		Remove:     true,
		NoCache:    false,
	}

	reader, err := m.client.ImageBuild(ctx, os.DirFS(contextDir), opts)
	if err != nil {
		return fmt.Errorf("failed to build image: %w", err)
	}
	defer reader.Close()

	// Read build output (discard)
	io.Copy(io.Discard, reader)
	return nil
}

// Cleanup removes all swarm sandbox containers
func (m *DockerManager) Cleanup(ctx context.Context) error {
	containers, err := m.client.ContainerList(ctx, types.ContainerListOptions{All: true})
	if err != nil {
		return err
	}

	for _, c := range containers {
		if label, exists := c.Labels["swarm.sandbox"]; exists && label == "true" {
			timeout := 5
			m.client.ContainerStop(ctx, c.ID, &timeout)
			m.client.ContainerRemove(ctx, c.ID, types.ContainerRemoveOptions{Force: true})
		}
	}

	return nil
}

// HealthCheck verifies Docker daemon is running
func (m *DockerManager) HealthCheck(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	_, err := m.client.Info(ctx)
	if err != nil {
		return fmt.Errorf("Docker daemon not responding: %w", err)
	}

	return nil
}

// GetContainerStats returns resource usage stats
func (m *DockerManager) GetContainerStats(ctx context.Context, containerID string) (*ContainerStats, error) {
	stats, err := m.client.ContainerStats(ctx, containerID, false)
	if err != nil {
		return nil, err
	}
	defer stats.Body.Close()

	// Parse stats JSON (simplified)
	return &ContainerStats{
		ContainerID: containerID,
		Timestamp:   time.Now(),
	}, nil
}

// ContainerStats holds container resource statistics
type ContainerStats struct {
	ContainerID string    `json:"container_id"`
	Timestamp   time.Time `json:"timestamp"`
	MemoryUsage uint64    `json:"memory_usage"`
	CPUUsage    float64   `json:"cpu_usage"`
	NetworkRX   uint64    `json:"network_rx"`
	NetworkTX   uint64    `json:"network_tx"`
}
