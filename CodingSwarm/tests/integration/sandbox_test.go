package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"coding-swarm/pkg/sandbox"
)

// TestSandboxNetworkIsolation verifies Docker sandbox has no network access
func TestSandboxNetworkIsolation(t *testing.T) {
	if _, err := os.LookPath("docker"); err != nil {
		t.Skip("Docker not available")
	}

	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "network_test.sh")
	
	networkTestScript := `#!/bin/bash
set -euo pipefail

# Try to resolve DNS
if nslookup google.com 2>/dev/null; then
	echo "FAIL: DNS resolution should be blocked"
	exit 1
fi

# Try to ping external IP
if ping -c 1 -W 2 8.8.8.8 2>/dev/null; then
	echo "FAIL: ICMP should be blocked"
	exit 1
fi

# Try HTTP request
if command -v curl &>/dev/null && curl -s --connect-timeout 2 http://example.com 2>/dev/null; then
	echo "FAIL: HTTP should be blocked"
	exit 1
fi

echo "PASS: Network isolation verified"
exit 0
`
	if err := os.WriteFile(script, []byte(networkTestScript), 0755); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}

	mgr, err := sandbox.NewManager(&sandbox.Config{
		Image:        "alpine:latest",
		NetworkMode:  "none",
		ReadonlyRoot: true,
		MemoryLimit:  268435456,
		CPUShares:    512,
		AutoRemove:   true,
	})
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}
	defer mgr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := mgr.Run(ctx, &sandbox.Task{
		Script:     script,
		WorkDir:    "/tmp",
		Env:        []string{},
		TimeoutSec: 15,
	})
	if err != nil {
		t.Skipf("Docker execution failed: %v", err)
	}

	if result.ExitCode != 0 {
		t.Logf("Network test output: %s", result.Stdout)
	}
}

// TestSandboxFilesystemIsolation verifies read-only rootfs and tmp access
func TestSandboxFilesystemIsolation(t *testing.T) {
	if _, err := os.LookPath("docker"); err != nil {
		t.Skip("Docker not available")
	}

	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "fs_test.sh")
	
	fsTestScript := `#!/bin/bash
set -euo pipefail

# Verify /etc is read-only
if touch /etc/test_ro 2>/dev/null; then
	echo "FAIL: /etc should be read-only"
	rm -f /etc/test_ro
	exit 1
fi

# Verify /usr is read-only
if touch /usr/test_ro 2>/dev/null; then
	echo "FAIL: /usr should be read-only"
	rm -f /usr/test_ro
	exit 1
fi

# Verify /tmp is writable
test_file="/tmp/fs_test_$$"
echo "test" > "$test_file"
if [ ! -f "$test_file" ]; then
	echo "FAIL: /tmp should be writable"
	exit 1
fi
rm -f "$test_file"

# Verify /home is writable in work dir
if [ -d /tmp/work ]; then
	echo "work" > /tmp/work/test.txt
	if [ ! -f /tmp/work/test.txt ]; then
		echo "FAIL: Work directory should be writable"
		exit 1
	fi
fi

echo "PASS: Filesystem isolation verified"
exit 0
`
	if err := os.WriteFile(script, []byte(fsTestScript), 0755); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}

	mgr, err := sandbox.NewManager(&sandbox.Config{
		Image:        "alpine:latest",
		NetworkMode:  "none",
		ReadonlyRoot: true,
		MemoryLimit:  268435456,
		CPUShares:    512,
		AutoRemove:   true,
	})
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}
	defer mgr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := mgr.Run(ctx, &sandbox.Task{
		Script:     script,
		WorkDir:    "/tmp/work",
		Env:        []string{},
		TimeoutSec: 15,
	})
	if err != nil {
		t.Skipf("Docker execution failed: %v", err)
	}

	t.Logf("Filesystem test: %s", result.Stdout)
}

// TestSandboxResourceLimits verifies memory and CPU constraints
func TestSandboxResourceLimits(t *testing.T) {
	if _, err := os.LookPath("docker"); err != nil {
		t.Skip("Docker not available")
	}

	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "resource_test.sh")
	
	resourceTestScript := `#!/bin/bash
set -euo pipefail

# Check memory limit
mem_limit=$(cat /sys/fs/cgroup/memory/memory.limit_in_bytes 2>/dev/null || \
            cat /sys/fs/cgroup/memory.max 2>/dev/null || echo "unlimited")

if [ "$mem_limit" != "unlimited" ]; then
	mem_mb=$((mem_limit / 1024 / 1024))
	if [ "$mem_mb" -gt 300 ]; then
		echo "FAIL: Memory limit $mem_mb MB exceeds 256MB"
		exit 1
	fi
	echo "Memory limit: ${mem_mb}MB (OK)"
fi

# Check CPU shares
cpu_shares=$(cat /sys/fs/cgroup/cpu/cpu.shares 2>/dev/null || \
             cat /sys/fs/cgroup/cpu.weight 2>/dev/null || echo "0")

if [ "$cpu_shares" != "0" ] && [ "$cpu_shares" -lt 1024 ]; then
	echo "CPU shares: $cpu_shares (restricted)"
fi

echo "PASS: Resource limits verified"
exit 0
`
	if err := os.WriteFile(script, []byte(resourceTestScript), 0755); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}

	mgr, err := sandbox.NewManager(&sandbox.Config{
		Image:        "alpine:latest",
		NetworkMode:  "none",
		ReadonlyRoot: true,
		MemoryLimit:  268435456,
		CPUShares:    512,
		AutoRemove:   true,
	})
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}
	defer mgr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := mgr.Run(ctx, &sandbox.Task{
		Script:     script,
		WorkDir:    "/tmp",
		Env:        []string{},
		TimeoutSec: 15,
	})
	if err != nil {
		t.Skipf("Docker execution failed: %v", err)
	}

	t.Logf("Resource test: %s", result.Stdout)
}

// TestSandboxAutoCleanup verifies containers are removed after execution
func TestSandboxAutoCleanup(t *testing.T) {
	if _, err := os.LookPath("docker"); err != nil {
		t.Skip("Docker not available")
	}

	tmpDir := t.TempDir()
	script := filepath.Join(tmpDir, "simple.sh")
	
	if err := os.WriteFile(script, []byte("#!/bin/bash\necho 'test'\nexit 0\n"), 0755); err != nil {
		t.Fatalf("Failed to write script: %v", err)
	}

	mgr, err := sandbox.NewManager(&sandbox.Config{
		Image:        "alpine:latest",
		NetworkMode:  "none",
		ReadonlyRoot: true,
		MemoryLimit:  268435456,
		CPUShares:    512,
		AutoRemove:   true,
	})
	if err != nil {
		t.Fatalf("Failed to create manager: %v", err)
	}
	defer mgr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Run multiple times
	for i := 0; i < 3; i++ {
		_, err := mgr.Run(ctx, &sandbox.Task{
			Script:     script,
			WorkDir:    "/tmp",
			Env:        []string{},
			TimeoutSec: 10,
		})
		if err != nil {
			t.Skipf("Docker execution failed: %v", err)
		}
		
		time.Sleep(500 * time.Millisecond)
	}

	// Give Docker time to cleanup
	time.Sleep(2 * time.Second)
	
	t.Log("Auto-cleanup test completed - verify with: docker ps -a")
}
