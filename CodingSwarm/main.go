package main

import (
"fmt"
"log"
"os"
"os/signal"
"syscall"

"github.com/codingswarm/swarm/pkg/orchestrator"
"github.com/codingswarm/swarm/pkg/platform"
)

func main() {
fmt.Println("🐝 CodingSwarm Orchestrator v1.0")
fmt.Println("=================================")

// Initialize platform
platform.InitPlatform()

// Check memory constraints
totalMem, err := platform.GetTotalMemory()
if err != nil {
log.Printf("Warning: Could not determine total memory: %v", err)
} else {
memGB := totalMem / (1024 * 1024 * 1024)
fmt.Printf("✅ System Memory: %d GB\n", memGB)
if memGB < 8 {
fmt.Println("⚠️  Warning: Less than 8GB RAM detected. Performance may be degraded.")
}
}

// Setup signal handling for graceful shutdown
sigChan := make(chan os.Signal, 1)
signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

// Create orchestrator
cfg := orchestrator.LoadConfig()
orch, err := orchestrator.New(cfg)
if err != nil {
log.Fatalf("Failed to create orchestrator: %v", err)
}

// Start orchestrator in background
go func() {
if err := orch.Run(); err != nil {
log.Printf("Orchestrator error: %v", err)
}
}()

fmt.Println("✅ Orchestrator started")
fmt.Println("Press Ctrl+C to stop...")

// Wait for shutdown signal
<-sigChan
fmt.Println("\n🛑 Shutting down...")

if err := orch.Shutdown(); err != nil {
log.Printf("Shutdown error: %v", err)
}

fmt.Println("👋 Goodbye!")
}
