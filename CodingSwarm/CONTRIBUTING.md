# Contributing to CodingSwarm

Thank you for contributing to CodingSwarm! This document outlines the process.

## Development Workflow

1. **Fork** the repository
2. **Clone** your fork: `git clone https://github.com/YOUR_USERNAME/swarm.git`
3. **Branch**: `git checkout -b feature/your-feature-name`
4. **Develop** your changes
5. **Test** thoroughly (see Testing section)
6. **Commit** with clear messages
7. **Push** to your fork
8. **Pull Request** against `main` branch

## Code Style

### Go

```bash
# Format all Go files
gofmt -w .

# Run linter
golangci-lint run ./...
```

Guidelines:
- Use `gofmt` formatting
- Follow effective Go guidelines
- Add tests for new functionality
- Document exported functions

### TypeScript/React

```bash
cd web/context-board

# Format
npm run lint -- --fix

# Type check
npm run typecheck
```

Guidelines:
- Use strict TypeScript
- Follow React best practices
- Use Tailwind for styling
- Ensure accessibility (WCAG AA)

## Testing Requirements

All PRs must pass:

```bash
# Unit tests
go test ./tests/unit/... -v

# Integration tests  
go test ./tests/integration/... -v

# Stress tests (optional for small changes)
make stress
```

### Required Coverage

- New features: 80%+ test coverage
- Bug fixes: Regression test required
- Performance changes: Benchmark comparison

## Commit Messages

Follow Conventional Commits:

```
feat: add new agent skill loader
fix: correct memory threshold calculation
docs: update README with security model
test: add mutex deadlock prevention test
refactor: extract platform interface
chore: update dependencies
```

## DCO Sign-Off

All commits require Developer Certificate of Origin sign-off:

```bash
git commit -s -m "feat: your feature"
```

This adds: `Signed-off-by: Your Name <your.email@example.com>`

## Pull Request Process

1. **Title**: Clear and descriptive
2. **Description**: Explain what and why
3. **Link Issues**: Reference related issues
4. **Screenshots**: For UI changes
5. **Benchmarks**: For performance changes

### Review Checklist

- [ ] Tests pass
- [ ] No race conditions (`go test -race`)
- [ ] Memory safety verified
- [ ] Security implications considered
- [ ] Documentation updated

## Security Considerations

When contributing:

1. **Never** bypass sandbox restrictions
2. **Never** hardcode credentials
3. **Always** validate inputs
4. **Always** use parameterized queries
5. **Report** vulnerabilities privately first

Contact: security@codingswarm.dev

## Questions?

- Open an issue for bugs
- Use Discussions for questions
- Join our Discord for real-time chat

Thank you for making CodingSwarm better!
