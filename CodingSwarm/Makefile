.PHONY: setup test lint build run stress clean docs help

help:
@echo "CodingSwarm Makefile"
@echo ""
@echo "Targets:"
@echo "  setup   - Bootstrap all dependencies"
@echo "  test    - Run all tests with coverage"
@echo "  lint    - Run linters on Go and TypeScript"
@echo "  build   - Build Go binary and frontend"
@echo "  run     - Start the swarm orchestrator"
@echo "  stress  - Run stress tests"
@echo "  clean   - Remove build artifacts"
@echo "  docs    - Generate API documentation"

setup:
./scripts/bootstrap_all.sh

test:
go test ./tests/... -v -coverprofile=coverage.out
cd web/context-board && npm test -- --coverage

lint:
golangci-lint run ./...
cd web/context-board && npm run lint

build:
go build -o bin/swarm .
cd web/context-board && npm ci && npm run build

run:
./scripts/run_swarm.sh

stress:
go test ./tests/stress/... -v -timeout 30m

clean:
rm -rf bin/ dist/ coverage.out logs/*.log
cd web/context-board && rm -rf node_modules/ dist/

docs:
go doc ./pkg/... > docs/api.md
