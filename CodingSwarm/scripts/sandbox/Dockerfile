FROM alpine:3.19

# Install minimal runtime dependencies
RUN apk add --no-cache \
    bash \
    python3 \
    py3-pip \
    nodejs \
    npm \
    git \
    curl \
    ca-certificates \
    && rm -rf /var/cache/apk/*

# Create non-root user
RUN addgroup -g 1000 swarm && \
    adduser -u 1000 -G swarm -s /bin/bash -D swarm

# Set working directory
WORKDIR /tmp/work

# Default command (overridden at runtime)
CMD ["bash"]

# Security: no network by default
# Network is disabled via --network=none at runtime
