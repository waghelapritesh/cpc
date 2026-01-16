# CPC - Comprint Private Cloud

A complete private cloud platform with ESXi-style installation experience, microservices architecture, and Kubernetes-ready deployment.

## Features

- **ESXi-Style Installer** - Familiar installation experience with TUI wizard
- **DCUI Console** - Direct Console User Interface for local management
- **Microservices Architecture** - Scalable Go-based services
- **Kubernetes Ready** - Helm charts for container orchestration
- **Multi-tenant Support** - Isolated environments per tenant
- **Monitoring & Alerting** - Prometheus/Grafana integration
- **Storage Orchestration** - Ceph, ZFS, iSCSI support
- **Network Management** - SDN with Open vSwitch

## Installation

### Custom ISO Installation

The CPC installer provides an ESXi-like experience:

1. **Boot from ISO** - CVP branded boot menu
2. **Automated Install** - Preseed handles base system
3. **First Boot Wizard** - Configure:
   - Administrator username/password
   - System hostname
   - Network (DHCP or Static IP)
4. **DCUI Console** - Management interface on tty1

### Build the ISO

```bash
# On Debian/Ubuntu
cd installer
sudo ./build-cvp-simple.sh

# Output: installer/output/CVP-1.0.0-*.iso
```

### Write to USB

```bash
sudo dd if=CVP-1.0.0-*.iso of=/dev/sdX bs=4M status=progress
```

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     Portal / API Gateway                     │
├─────────────────────────────────────────────────────────────┤
│   Private    │  Monitoring │  Alerting  │  Storage │ Network│
│    Cloud     │   Service   │  Service   │  Service │ Service│
├─────────────────────────────────────────────────────────────┤
│                    Kubernetes / Docker                       │
├─────────────────────────────────────────────────────────────┤
│                      CVP Base System                         │
│              (KVM, libvirt, Docker, Ceph, OVS)              │
└─────────────────────────────────────────────────────────────┘
```

## Components

| Directory | Description |
|-----------|-------------|
| `installer/` | ISO builder, DCUI, setup wizard, preseed configs |
| `services/` | Go microservices (monitoring, alerting, storage, network) |
| `portal/` | API gateway service |
| `k8s/` | Helm charts for Kubernetes deployment |
| `build/` | Docker, nginx, prometheus configurations |

## DCUI Console

After installation, the DCUI provides local management:

| Key | Function |
|-----|----------|
| **F2** | Customize System (network, hostname, password, DNS, NTP) |
| **F3** | Restart Services |
| **F5** | Refresh Display |
| **F11** | Reset Network |
| **F12** | Shutdown/Restart |

## Services

### Private Cloud Service
Core cloud management - tenant provisioning, resource allocation.

### Monitoring Service
Prometheus integration for metrics collection and storage.

### Alerting Service
Alert rules, notifications, and escalation management.

### Storage Service
Storage pool management, volume provisioning, snapshots.

### Network Service
Virtual network management, firewall rules, load balancing.

## Kubernetes Deployment

```bash
# Add Helm repo (local)
helm install cpc ./k8s/charts/cpc

# With custom values
helm install cpc ./k8s/charts/cpc -f custom-values.yaml
```

## Development

### Services

```bash
cd services/private-cloud
go mod download
go run main.go
```

### API Gateway

```bash
cd portal/api-gateway
go mod download
go run main.go
```

### Docker Compose

```bash
cd build
docker-compose up -d
```

## Default Credentials

| Service | Username | Password |
|---------|----------|----------|
| System | (set during install) | (set during install) |
| Cockpit | admin | (system password) |

## Ports

| Port | Service |
|------|---------|
| 9090 | Cockpit Web UI |
| 22 | SSH |
| 8080 | API Gateway |
| 9100 | Node Exporter |
| 9090 | Prometheus |

## Requirements

### Hardware
- CPU: 4+ cores (Intel VT-x/AMD-V)
- RAM: 16GB minimum
- Storage: 100GB+ SSD
- Network: 1Gbps+

### Software
- Debian 13 (Trixie) base
- Go 1.21+ (for development)
- Docker 24+ (optional)
- Kubernetes 1.28+ (optional)

## License

Proprietary - Comprint Technologies

## Support

Contact Comprint Technologies for support and licensing.
