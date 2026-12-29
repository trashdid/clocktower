# syntax=docker/dockerfile:1

# ==============================================================================
# Stage 1: Frontend SPA Build (React + Vite + TypeScript + Tailwind CSS)
# ==============================================================================
FROM node:22-bookworm-slim AS frontend-builder

WORKDIR /src/frontend

COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY frontend/ ./
RUN npm run build

# ==============================================================================
# Stage 2: Backend Static Binary Build (Go 1.26.12+ with embedded SPA dist)
# ==============================================================================
FROM golang:1.26.12-bookworm AS backend-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64

WORKDIR /src/backend

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
COPY --from=frontend-builder /src/frontend/dist ./internal/webui/dist

RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -ldflags="-s -w" -o /out/clocktower ./cmd/clocktower

# ==============================================================================
# Optional Offsite Dev Stage: Local Mock Server (skipped by default build)
# ==============================================================================
FROM backend-builder AS mockserver-builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64

RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" \
    go build -trimpath -ldflags="-s -w" -o /out/mockserver ./cmd/mockserver

FROM gcr.io/distroless/static-debian12:nonroot AS mockserver

COPY --from=mockserver-builder /out/mockserver /usr/local/bin/mockserver

USER nonroot:nonroot
EXPOSE 18080

ENTRYPOINT ["/usr/local/bin/mockserver"]

# ==============================================================================
# Stage 3: Minimal Non-Root Production Runtime (Distroless Static)
# ==============================================================================
FROM gcr.io/distroless/static-debian12:nonroot AS runtime

LABEL org.opencontainers.image.title="Clocktower" \
      org.opencontainers.image.description="Self-hosted server homepage with server-side RBAC, live telemetry, container health, and admin observability" \
      org.opencontainers.image.source="https://github.com/trashdid/clocktower" \
      org.opencontainers.image.licenses="GPL-3.0-only"

COPY --from=backend-builder /out/clocktower /usr/local/bin/clocktower

USER nonroot:nonroot
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/usr/local/bin/clocktower", "--healthcheck"]

ENTRYPOINT ["/usr/local/bin/clocktower"]
