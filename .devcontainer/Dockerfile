# syntax=docker/dockerfile:1
FROM mcr.microsoft.com/devcontainers/go:1.26-bookworm

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

ENV DEBIAN_FRONTEND=noninteractive \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

ARG HADOLINT_VERSION=v2.12.0
ARG PLAYWRIGHT_VERSION=1.52.0

# 1. Core CLI utilities, Node.js 22 LTS, and Trivy (official Aqua Security APT repo)
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        apt-transport-https \
        ca-certificates \
        curl \
        fd-find \
        gnupg \
        jq \
        lsb-release \
        make \
        ripgrep \
        unzip \
    && curl -fsSL https://deb.nodesource.com/setup_22.x | bash - \
    && curl -fsSL https://aquasecurity.github.io/trivy-repo/deb/public.key | gpg --dearmor -o /usr/share/keyrings/trivy.gpg \
    && echo "deb [signed-by=/usr/share/keyrings/trivy.gpg] https://aquasecurity.github.io/trivy-repo/deb bookworm main" > /etc/apt/sources.list.d/trivy.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends nodejs trivy \
    && rm -rf /var/lib/apt/lists/*

# 2. Hadolint (Dockerfile linter, multi-arch amd64/arm64)
RUN ARCH="$(dpkg --print-architecture)" \
    && case "${ARCH}" in \
        amd64) HADOLINT_ARCH="x86_64" ;; \
        arm64) HADOLINT_ARCH="arm64" ;; \
        *) echo "Unsupported architecture: ${ARCH}" && exit 1 ;; \
    esac \
    && curl -fsSL "https://github.com/hadolint/hadolint/releases/download/${HADOLINT_VERSION}/hadolint-Linux-${HADOLINT_ARCH}" -o /usr/local/bin/hadolint \
    && chmod +x /usr/local/bin/hadolint

# 3. Go quality, security, OpenAPI codegen, and GitHub Actions linting tools
RUN curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b /usr/local/bin \
    && GOBIN=/usr/local/bin go install golang.org/x/vuln/cmd/govulncheck@latest \
    && GOBIN=/usr/local/bin go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest \
    && GOBIN=/usr/local/bin go install github.com/rhysd/actionlint/cmd/actionlint@latest \
    && go clean -cache -modcache

# 4. Playwright Chromium & OS libraries for headless E2E UI/RBAC tests
RUN mkdir -p "${PLAYWRIGHT_BROWSERS_PATH}" \
    && npx --yes "playwright@${PLAYWRIGHT_VERSION}" install --with-deps chromium \
    && chown -R vscode:vscode "${PLAYWRIGHT_BROWSERS_PATH}" \
    && rm -rf /root/.npm /var/lib/apt/lists/*

# Ensure non-root vscode user has writable Go workspace directories
RUN mkdir -p /home/vscode/go/bin /home/vscode/go/pkg \
    && chown -R vscode:vscode /home/vscode/go
