# CPC Base Image Dockerfile
# Creates the base image for Comprint Private Cloud appliance
#
# Build stages:
# 1. Build all Go services
# 2. Build portal frontend
# 3. Create minimal runtime image

# Stage 1: Build Go services
FROM golang:1.22-alpine AS go-builder

RUN apk add --no-cache git make

WORKDIR /build

# Copy service sources
COPY services/ ./services/
COPY portal/api-gateway/ ./portal/api-gateway/

# Build each service
RUN cd services/private-cloud && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/private-cloud .

RUN cd services/storage && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/storage .

RUN cd services/network && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/network .

RUN cd services/monitoring && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/monitoring .

RUN cd services/alerting && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/alerting .

RUN cd portal/api-gateway && \
    go mod download && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/api-gateway .

# Stage 2: Build Frontend
FROM node:20-alpine AS frontend-builder

WORKDIR /build
COPY portal/frontend/ ./

RUN npm ci && npm run build

# Stage 3: Final runtime image
FROM alpine:3.19

LABEL maintainer="Comprint <support@comprint.com>"
LABEL description="Comprint Private Cloud Appliance"
LABEL version="1.0.0"

# Install runtime dependencies
RUN apk add --no-cache \
    ca-certificates \
    curl \
    bash \
    tini \
    nginx \
    supervisor \
    && rm -rf /var/cache/apk/*

# Create user
RUN addgroup -g 1000 cpc && \
    adduser -D -u 1000 -G cpc cpc

# Create directories
RUN mkdir -p /opt/cpc/bin \
             /opt/cpc/config \
             /opt/cpc/data \
             /opt/cpc/logs \
             /var/www/cpc \
             /etc/supervisor.d

# Copy binaries from builder
COPY --from=go-builder /out/* /opt/cpc/bin/

# Copy frontend from builder
COPY --from=frontend-builder /build/dist /var/www/cpc

# Copy configuration files
COPY build/config/nginx.conf /etc/nginx/nginx.conf
COPY build/config/supervisord.conf /etc/supervisord.conf
COPY build/config/supervisor.d/ /etc/supervisor.d/

# Set permissions
RUN chown -R cpc:cpc /opt/cpc /var/www/cpc && \
    chmod +x /opt/cpc/bin/*

# Expose ports
# 80 - NGINX (frontend)
# 8080 - API Gateway
EXPOSE 80 8080

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD curl -f http://localhost:8080/health || exit 1

# Entry point
ENTRYPOINT ["/sbin/tini", "--"]
CMD ["/usr/bin/supervisord", "-c", "/etc/supervisord.conf"]
