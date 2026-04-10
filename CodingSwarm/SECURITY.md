# Security Policy

## Supported Versions

| Version | Supported          |
| ------- | ------------------ |
| 1.0.x   | :white_check_mark: |
| < 1.0   | :x:                |

## Reporting a Vulnerability

We take security vulnerabilities seriously. If you discover a security issue, please report it responsibly.

### How to Report

**DO NOT** create a public GitHub issue for security vulnerabilities.

Instead, email us at: **security@codingswarm.dev**

Include in your report:
- Description of the vulnerability
- Steps to reproduce
- Potential impact
- Suggested fix (if any)
- Your contact information

### Response Timeline

- **Initial Response**: Within 48 hours
- **Status Update**: Within 5 business days
- **Resolution Target**: 90 days from disclosure

## Security Architecture

### Zero-Trust Model

CodingSwarm implements zero-trust security:

1. **Input Sanitization**: All inputs are sanitized before processing
2. **Sandboxed Execution**: Code runs in isolated Docker containers
3. **Network Isolation**: Default `NetworkMode: none` for all sandboxes
4. **Read-Only RootFS**: Containers cannot modify their filesystem
5. **Memory Constraints**: Strict RAM limits prevent resource exhaustion

### Sandbox Guarantees

```yaml
NetworkMode: "none"        # No network access by default
ReadonlyRootfs: true       # Filesystem is read-only
AutoRemove: true           # Containers destroyed after execution
Memory: 256MB              # Hard memory limit
CPUShares: 512             # CPU throttling
```

### Input Validation

All user inputs pass through sanitization:

```go
// pkg/security/sanitizer.go
func Sanitize(input string, inCodeBlock bool) string {
    if inCodeBlock { 
        return input  // Preserve code inside blocks
    }
    // Strip dangerous characters outside code blocks
    return regexp.MustCompile(`[&|;` + "`" + `\$\(]`).ReplaceAllString(input, "")
}
```

### Rate Limiting

- **Messages**: 1 per 3 seconds
- **Prompt Length**: Max 4000 characters
- **File Uploads**: Max 5MB

### Authentication

- **Telegram Bot**: Admin-only via `ADMIN_CHAT_ID`
- **Web UI**: Localhost only by default
- **API Keys**: Required for remote access

## CVE Handling Process

1. **Receipt**: Vulnerability reported via security email
2. **Triage**: Security team assesses severity (CVSS scoring)
3. **Fix Development**: Patch developed in private branch
4. **Testing**: Fix validated against regression tests
5. **Release**: Security patch released with advisory
6. **Disclosure**: Public disclosure after 90-day window

## Security Best Practices for Users

### Deployment

1. **Never** expose the orchestrator to public internet without authentication
2. **Always** use Docker sandbox for code execution
3. **Configure** rate limiting for your use case
4. **Monitor** logs for suspicious activity

### Configuration

```bash
# Recommended production settings
export ALLOW_EXTERNAL_TESTING=false
export AUDIT_LOG_LEVEL=detailed
export RATE_LIMIT_MSG_PER_SEC=0.33
```

### Updates

Keep CodingSwarm updated:

```bash
git pull origin main
make build
```

## Known Limitations

1. **Thermal Side-Channels**: M1 thermal patterns could theoretically leak information
2. **Timing Attacks**: Inference timing may reveal model characteristics
3. **Memory Forensics**: Residual data in swap (mitigated by RAM constraints)

## Acknowledgments

Security researchers who responsibly disclose vulnerabilities will be acknowledged (with permission) in our security advisories.

## Contact

- **Security Email**: security@codingswarm.dev
- **PGP Key**: Available on request
- **Response Time**: 48 hours maximum

---

*Last Updated: January 2024*
