package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/codingswarm/swarm/pkg/ipc"
	"github.com/codingswarm/swarm/pkg/orchestrator"
	"github.com/codingswarm/swarm/pkg/validation"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Received shutdown signal, cleaning up...")
		cancel()
	}()

	// Run bootstrap validation
	validator := validation.NewValidator()
	if err := validator.ValidateAll(); err != nil {
		log.Fatalf("Bootstrap validation failed: %v", err)
	}
	log.Println("✅ Bootstrap validation passed")

	// Initialize IPC server
	ipcServer, err := ipc.NewServer(":8080")
	if err != nil {
		log.Fatalf("Failed to initialize IPC server: %v", err)
	}
	go func() {
		if err := ipcServer.Start(ctx); err != nil {
			log.Printf("IPC server error: %v", err)
		}
	}()
	log.Println("🌐 IPC server started on :8080")

	// Initialize orchestrator
	orch, err := orchestrator.NewOrchestrator()
	if err != nil {
		log.Fatalf("Failed to initialize orchestrator: %v", err)
	}
	log.Println("🤖 Orchestrator initialized with 28 agents")

	// Start task processing loop
	go orch.ProcessQueue(ctx)

	log.Println("✅ CodingSwarm V1.0 ready. Submit tasks via WebSocket or Telegram.")

	// Block until shutdown
	<-ctx.Done()
	log.Println("Shutting down gracefully...")
	orch.Shutdown()
	fmt.Println("👋 Goodbye!")
}
