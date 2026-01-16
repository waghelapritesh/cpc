# CPC Build System Makefile
# Comprint Private Cloud

VERSION := 1.0.0
REGISTRY := comprint
BUILD_DIR := $(CURDIR)/output

.PHONY: all build push clean docker-build helm-package

all: build

# Build all service binaries
build:
	@echo "=== Building CPC Services ==="
	cd ../services/private-cloud && go build -ldflags="-s -w" -o $(BUILD_DIR)/private-cloud .
	cd ../services/storage && go build -ldflags="-s -w" -o $(BUILD_DIR)/storage .
	cd ../services/network && go build -ldflags="-s -w" -o $(BUILD_DIR)/network .
	cd ../services/monitoring && go build -ldflags="-s -w" -o $(BUILD_DIR)/monitoring .
	cd ../services/alerting && go build -ldflags="-s -w" -o $(BUILD_DIR)/alerting .
	cd ../portal/api-gateway && go build -ldflags="-s -w" -o $(BUILD_DIR)/api-gateway .
	@echo "=== Build Complete ==="

# Build Docker image
docker-build:
	@echo "=== Building CPC Docker Image ==="
	docker build -t $(REGISTRY)/cpc:$(VERSION) -f Dockerfile ..
	@echo "=== Docker Build Complete ==="

# Push Docker image
docker-push: docker-build
	docker push $(REGISTRY)/cpc:$(VERSION)

# Build individual service images
docker-services:
	@echo "=== Building Service Images ==="
	docker build -t $(REGISTRY)/cpc-api-gateway:$(VERSION) -f dockerfiles/api-gateway.Dockerfile ..
	docker build -t $(REGISTRY)/cpc-private-cloud:$(VERSION) -f dockerfiles/private-cloud.Dockerfile ..
	docker build -t $(REGISTRY)/cpc-storage:$(VERSION) -f dockerfiles/storage.Dockerfile ..
	docker build -t $(REGISTRY)/cpc-network:$(VERSION) -f dockerfiles/network.Dockerfile ..
	docker build -t $(REGISTRY)/cpc-monitoring:$(VERSION) -f dockerfiles/monitoring.Dockerfile ..
	docker build -t $(REGISTRY)/cpc-alerting:$(VERSION) -f dockerfiles/alerting.Dockerfile ..

# Package Helm chart
helm-package:
	@echo "=== Packaging Helm Chart ==="
	cd ../k8s/charts && helm package cpc --version $(VERSION) --app-version $(VERSION)
	@echo "=== Helm Package Complete ==="

# Start development environment
dev:
	docker-compose up --build

# Start development environment (detached)
dev-up:
	docker-compose up -d --build

# Stop development environment
dev-down:
	docker-compose down

# View logs
logs:
	docker-compose logs -f

# Run tests
test:
	@echo "=== Running Tests ==="
	cd ../services/private-cloud && go test -v ./...
	cd ../services/storage && go test -v ./...
	cd ../services/network && go test -v ./...
	cd ../services/monitoring && go test -v ./...
	cd ../services/alerting && go test -v ./...
	cd ../portal/api-gateway && go test -v ./...

# Clean build artifacts
clean:
	rm -rf $(BUILD_DIR)
	docker-compose down -v --rmi local

# Generate OVA (requires qemu-img and VirtualBox)
ova: docker-build
	@echo "=== Creating OVA ==="
	mkdir -p $(BUILD_DIR)/ova
	# Export Docker image to tar
	docker save $(REGISTRY)/cpc:$(VERSION) -o $(BUILD_DIR)/ova/cpc.tar
	# Create OVA using Packer (if available)
	@if command -v packer &> /dev/null; then \
		packer build -var "version=$(VERSION)" packer/cpc.pkr.hcl; \
	else \
		echo "Packer not installed. Skipping OVA generation."; \
	fi

# Help
help:
	@echo "CPC Build System"
	@echo ""
	@echo "Targets:"
	@echo "  all           - Build all services (default)"
	@echo "  build         - Build service binaries"
	@echo "  docker-build  - Build Docker image"
	@echo "  docker-push   - Push Docker image to registry"
	@echo "  helm-package  - Package Helm chart"
	@echo "  dev           - Start development environment"
	@echo "  dev-up        - Start development environment (detached)"
	@echo "  dev-down      - Stop development environment"
	@echo "  logs          - View development logs"
	@echo "  test          - Run tests"
	@echo "  clean         - Clean build artifacts"
	@echo "  ova           - Generate OVA appliance"
	@echo ""
	@echo "Variables:"
	@echo "  VERSION=$(VERSION)"
	@echo "  REGISTRY=$(REGISTRY)"
