# syntax=docker/dockerfile:1

# ============================================================
# Stage 1: Build Go server & Pi runtime builder helper
# ============================================================
FROM golang:1.25-bookworm AS go-builder

ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
ENV CGO_ENABLED=1

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -trimpath -ldflags="-s -w" -o /out/cyberstrike-ai ./cmd/server \
    && go build -trimpath -ldflags="-s -w" -o /out/build-runtime ./cmd/build-runtime

# ============================================================
# Stage 2: Pre-build Pi TypeScript runtime (.builds cache)
# ============================================================
FROM node:22-bookworm-slim AS pi-builder

ARG NPM_REGISTRY=
WORKDIR /src

COPY --from=go-builder /out/build-runtime /usr/local/bin/build-runtime
COPY runtime/pi ./runtime/pi

RUN if [ -n "$NPM_REGISTRY" ]; then npm config set registry "$NPM_REGISTRY"; fi \
    && /usr/local/bin/build-runtime -root /src/runtime/pi

# ============================================================
# Stage 3: Lightweight runtime image (Node 22 + Python 3 + Go binary)
# Optional: --build-arg INSTALL_TOOLS=basic to include common security tools
# ============================================================
FROM node:22-bookworm-slim AS runtime

ARG INSTALL_TOOLS=none
ARG PIP_INDEX_URL=
ARG APT_MIRROR=

ENV DEBIAN_FRONTEND=noninteractive
ENV TZ=Asia/Shanghai
ENV PATH="/app/venv/bin:${PATH}"

WORKDIR /app

# Base runtime dependencies
RUN if [ -n "$APT_MIRROR" ]; then \
        sed -i "s|deb.debian.org|${APT_MIRROR}|g; s|security.debian.org|${APT_MIRROR}|g" /etc/apt/sources.list.d/debian.sources 2>/dev/null || true; \
    fi \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        git \
        procps \
        python3 \
        python3-pip \
        python3-venv \
        sqlite3 \
        tzdata \
    && if [ "$INSTALL_TOOLS" = "basic" ]; then \
        apt-get install -y --no-install-recommends \
            nmap \
            dnsutils \
            whois \
            netcat-openbsd \
            iputils-ping \
            iproute2 \
            hydra \
            john \
            binwalk \
            libimage-exiftool-perl \
            gobuster \
            ffuf \
            nikto \
            sqlmap \
        || apt-get install -y --no-install-recommends \
            nmap \
            dnsutils \
            whois \
            netcat-openbsd \
            iputils-ping \
            iproute2 \
            hydra \
            binwalk \
            libimage-exiftool-perl; \
    fi \
    && rm -rf /var/lib/apt/lists/*

# Python virtual environment for MCP helpers and tool recipes
COPY requirements.txt ./
RUN python3 -m venv /app/venv \
    && /app/venv/bin/pip install --no-cache-dir --upgrade pip \
    && if [ -n "$PIP_INDEX_URL" ]; then \
        /app/venv/bin/pip install --no-cache-dir -i "$PIP_INDEX_URL" -r requirements.txt; \
    else \
        /app/venv/bin/pip install --no-cache-dir -r requirements.txt; \
    fi

# Copy compiled Go binary and pre-built Pi runtime
COPY --from=go-builder /out/cyberstrike-ai /app/cyberstrike-ai
COPY --from=pi-builder /src/runtime/pi /app/runtime/pi

# Copy web frontend, MCP servers, config template
COPY web /app/web
COPY mcp-servers /app/mcp-servers
COPY config.example.yaml /app/config.example.yaml

# Copy default mutable asset directories to both /app/.defaults (for volume seeding) and /app
COPY tools /app/.defaults/tools
COPY roles /app/.defaults/roles
COPY skills /app/.defaults/skills
COPY agents /app/.defaults/agents
COPY knowledge_base /app/.defaults/knowledge_base

RUN cp -a /app/.defaults/tools /app/tools \
    && cp -a /app/.defaults/roles /app/roles \
    && cp -a /app/.defaults/skills /app/skills \
    && cp -a /app/.defaults/agents /app/agents \
    && cp -a /app/.defaults/knowledge_base /app/knowledge_base \
    && mkdir -p /app/config /app/data /app/log

COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh /app/cyberstrike-ai

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD curl -skf https://127.0.0.1:8080/ >/dev/null || curl -sf http://127.0.0.1:8080/ >/dev/null

ENTRYPOINT ["docker-entrypoint.sh"]
