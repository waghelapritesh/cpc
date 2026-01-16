#!/bin/bash
#
# CVP Package Installation Script
# Installs all required packages for CVP virtualization platform
#

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step() { echo -e "${BLUE}[STEP]${NC} $1"; }

# Check root
if [ "$EUID" -ne 0 ]; then
    log_error "This script must be run as root"
    exit 1
fi

CVP_VERSION="1.0.0"
log_info "CVP Package Installation v$CVP_VERSION"
log_info "======================================="

# Configure APT for non-interactive
export DEBIAN_FRONTEND=noninteractive

# Update system
log_step "Updating system packages..."
apt-get update
apt-get upgrade -y

# Add required repositories
log_step "Configuring package repositories..."

# Ensure required tools are installed
apt-get install -y apt-transport-https ca-certificates curl gnupg lsb-release software-properties-common

# Get Debian codename
CODENAME=$(lsb_release -cs)

# Add Docker repository
if [ ! -f /etc/apt/sources.list.d/docker.list ]; then
    log_info "Adding Docker repository..."
    curl -fsSL https://download.docker.com/linux/debian/gpg | gpg --dearmor -o /usr/share/keyrings/docker-archive-keyring.gpg
    echo "deb [arch=amd64 signed-by=/usr/share/keyrings/docker-archive-keyring.gpg] https://download.docker.com/linux/debian $CODENAME stable" > /etc/apt/sources.list.d/docker.list
fi

# Add Ceph repository (Reef - latest stable)
if [ ! -f /etc/apt/sources.list.d/ceph.list ]; then
    log_info "Adding Ceph repository..."
    curl -fsSL https://download.ceph.com/keys/release.asc | gpg --dearmor -o /usr/share/keyrings/ceph-archive-keyring.gpg
    echo "deb [signed-by=/usr/share/keyrings/ceph-archive-keyring.gpg] https://download.ceph.com/debian-reef/ $CODENAME main" > /etc/apt/sources.list.d/ceph.list
fi

# Add Node.js repository (20.x LTS)
if [ ! -f /etc/apt/sources.list.d/nodesource.list ]; then
    log_info "Adding Node.js repository..."
    curl -fsSL https://deb.nodesource.com/setup_20.x | bash -
fi

# Add Grafana repository
if [ ! -f /etc/apt/sources.list.d/grafana.list ]; then
    log_info "Adding Grafana repository..."
    curl -fsSL https://apt.grafana.com/gpg.key | gpg --dearmor -o /usr/share/keyrings/grafana-archive-keyring.gpg
    echo "deb [signed-by=/usr/share/keyrings/grafana-archive-keyring.gpg] https://apt.grafana.com stable main" > /etc/apt/sources.list.d/grafana.list
fi

# Add backports for latest packages
if ! grep -q "backports" /etc/apt/sources.list /etc/apt/sources.list.d/* 2>/dev/null; then
    log_info "Adding backports repository..."
    echo "deb http://deb.debian.org/debian $CODENAME-backports main contrib non-free non-free-firmware" > /etc/apt/sources.list.d/backports.list
fi

# Update with new repositories
apt-get update

# =============================================================================
# PACKAGE INSTALLATION
# =============================================================================

# Core System Packages
log_step "Installing core system packages..."
apt-get install -y \
    linux-headers-amd64 \
    build-essential \
    dkms \
    sudo \
    curl \
    wget \
    git \
    vim \
    nano \
    htop \
    iotop \
    sysstat \
    dstat \
    nmon \
    tmux \
    screen \
    rsync \
    pv \
    pigz \
    lz4 \
    zstd \
    bzip2 \
    unzip \
    p7zip-full \
    jq \
    bc \
    tree \
    ncdu

# Virtualization - KVM/QEMU
log_step "Installing KVM/QEMU virtualization stack..."
apt-get install -y \
    qemu-kvm \
    qemu-system-x86 \
    qemu-utils \
    qemu-block-extra \
    libvirt-daemon-system \
    libvirt-clients \
    libvirt-daemon \
    libvirt-daemon-driver-qemu \
    virtinst \
    virt-manager \
    virt-viewer \
    libguestfs-tools \
    ovmf \
    swtpm \
    swtpm-tools \
    libnss-libvirt \
    libosinfo-bin \
    genisoimage

# Container Runtime - Docker
log_step "Installing Docker container runtime..."
apt-get install -y \
    docker-ce \
    docker-ce-cli \
    containerd.io \
    docker-buildx-plugin \
    docker-compose-plugin \
    2>/dev/null || apt-get install -y docker.io docker-compose containerd

# Storage - Ceph
log_step "Installing Ceph distributed storage..."
apt-get install -y \
    ceph-common \
    ceph-fuse \
    ceph-base \
    cephadm \
    2>/dev/null || apt-get install -y ceph-common ceph-fuse

# Storage - ZFS
log_step "Installing ZFS filesystem..."
apt-get install -y \
    zfsutils-linux \
    zfs-dkms \
    zfs-initramfs \
    2>/dev/null || log_warn "ZFS installation may require reboot"

# Storage - General
log_step "Installing storage utilities..."
apt-get install -y \
    lvm2 \
    mdadm \
    multipath-tools \
    open-iscsi \
    targetcli-fb \
    iscsitarget \
    nfs-kernel-server \
    nfs-common \
    samba \
    cifs-utils \
    glusterfs-client \
    glusterfs-server \
    smartmontools \
    hdparm \
    nvme-cli \
    parted \
    gdisk \
    xfsprogs \
    btrfs-progs \
    e2fsprogs \
    dosfstools

# Networking
log_step "Installing networking packages..."
apt-get install -y \
    openvswitch-switch \
    openvswitch-common \
    bridge-utils \
    vlan \
    ifupdown \
    ifenslave \
    bonding-mode \
    net-tools \
    iproute2 \
    iputils-ping \
    dnsutils \
    dnsmasq \
    traceroute \
    mtr-tiny \
    tcpdump \
    iperf3 \
    nmap \
    netcat-openbsd \
    ethtool \
    iptables \
    nftables \
    firewalld \
    wireguard \
    wireguard-tools \
    2>/dev/null || log_warn "Some networking packages may not be available"

# Security
log_step "Installing security packages..."
apt-get install -y \
    openssh-server \
    openssl \
    ca-certificates \
    gnupg \
    fail2ban \
    apparmor \
    apparmor-utils \
    auditd \
    aide \
    rkhunter \
    chkrootkit \
    acl

# Web & Management
log_step "Installing web and management tools..."
apt-get install -y \
    nginx \
    cockpit \
    cockpit-machines \
    cockpit-storaged \
    cockpit-networkmanager \
    cockpit-podman \
    2>/dev/null || apt-get install -y nginx cockpit

# Monitoring
log_step "Installing monitoring tools..."
apt-get install -y \
    prometheus \
    prometheus-node-exporter \
    grafana \
    collectd \
    2>/dev/null || log_warn "Some monitoring packages may require manual installation"

# Programming Languages & Runtimes
log_step "Installing programming languages..."
apt-get install -y \
    python3 \
    python3-pip \
    python3-venv \
    python3-dev \
    python3-libvirt \
    python3-docker \
    nodejs \
    npm

# Hardware & Firmware
log_step "Installing firmware and hardware tools..."
apt-get install -y \
    firmware-linux \
    firmware-linux-nonfree \
    firmware-misc-nonfree \
    intel-microcode \
    amd64-microcode \
    pciutils \
    usbutils \
    dmidecode \
    lshw \
    hwinfo \
    lm-sensors \
    acpid

# Performance Tuning
log_step "Installing performance tuning tools..."
apt-get install -y \
    tuned \
    irqbalance \
    numactl \
    cpufrequtils \
    linux-cpupower \
    stress \
    stress-ng \
    fio

# =============================================================================
# CONFIGURATION
# =============================================================================

log_step "Configuring installed services..."

# Configure libvirt
log_info "Configuring libvirt..."
cat > /etc/libvirt/libvirtd.conf << 'EOF'
listen_tls = 0
listen_tcp = 1
tcp_port = "16509"
listen_addr = "0.0.0.0"
auth_tcp = "none"
unix_sock_group = "libvirt"
unix_sock_ro_perms = "0777"
unix_sock_rw_perms = "0770"
log_level = 3
log_outputs = "1:file:/var/log/libvirt/libvirtd.log"
EOF

cat > /etc/libvirt/qemu.conf << 'EOF'
user = "root"
group = "root"
dynamic_ownership = 1
security_driver = "none"
EOF

# Configure Docker
log_info "Configuring Docker..."
mkdir -p /etc/docker
cat > /etc/docker/daemon.json << 'EOF'
{
  "storage-driver": "overlay2",
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "100m",
    "max-file": "3"
  },
  "default-address-pools": [
    {"base": "172.17.0.0/16", "size": 24}
  ],
  "live-restore": true,
  "exec-opts": ["native.cgroupdriver=systemd"],
  "features": {
    "buildkit": true
  }
}
EOF

# Configure Open vSwitch
log_info "Configuring Open vSwitch..."
systemctl enable openvswitch-switch

# Configure Cockpit
log_info "Configuring Cockpit..."
mkdir -p /etc/cockpit
cat > /etc/cockpit/cockpit.conf << 'EOF'
[WebService]
Origins = https://localhost:9090 wss://localhost:9090
ProtocolHeader = X-Forwarded-Proto
AllowUnencrypted = false

[Session]
IdleTimeout = 15
Banner = /etc/cvp/banner.txt
EOF

# Create CVP directories
mkdir -p /etc/cvp
mkdir -p /var/lib/cvp
mkdir -p /var/log/cvp
mkdir -p /opt/cvp/bin

# Create CVP banner
cat > /etc/cvp/banner.txt << 'EOF'
===============================================
   CVP - Comprint Virtualizer Platform
   Authorized access only
===============================================
EOF

# Enable services
log_step "Enabling services..."
systemctl enable libvirtd
systemctl enable docker
systemctl enable cockpit.socket
systemctl enable ssh
systemctl enable openvswitch-switch
systemctl enable tuned
systemctl enable irqbalance
systemctl enable fail2ban

# Start essential services
systemctl start libvirtd
systemctl start docker
systemctl start cockpit.socket
systemctl start openvswitch-switch

# Set tuned profile
tuned-adm profile virtual-host 2>/dev/null || true

# Create default network bridge
log_info "Creating default network bridge..."
if ! virsh net-info default &>/dev/null; then
    virsh net-define /usr/share/libvirt/networks/default.xml 2>/dev/null || true
    virsh net-autostart default 2>/dev/null || true
    virsh net-start default 2>/dev/null || true
fi

# Summary
log_info ""
log_info "======================================="
log_info "CVP Package Installation Complete!"
log_info "======================================="
log_info ""
log_info "Installed components:"
log_info "  - KVM/QEMU virtualization"
log_info "  - Docker container runtime"
log_info "  - Ceph storage client"
log_info "  - ZFS filesystem"
log_info "  - Open vSwitch networking"
log_info "  - Cockpit web management"
log_info "  - Monitoring tools"
log_info ""
log_info "Web interfaces:"
log_info "  - Cockpit: https://$(hostname -I | awk '{print $1}'):9090"
log_info ""
log_info "A reboot is recommended to complete the setup."
