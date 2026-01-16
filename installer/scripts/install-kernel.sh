#!/bin/bash
#
# CVP Kernel Installation Script
# Installs the latest stable kernel with virtualization optimizations
#

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log_info() { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }

# Check root
if [ "$EUID" -ne 0 ]; then
    log_error "This script must be run as root"
    exit 1
fi

log_info "CVP Kernel Installation Script"
log_info "==============================="

# Detect distribution
if [ -f /etc/debian_version ]; then
    DISTRO="debian"
    CODENAME=$(lsb_release -cs 2>/dev/null || echo "bookworm")
elif [ -f /etc/redhat-release ]; then
    DISTRO="rhel"
else
    log_error "Unsupported distribution"
    exit 1
fi

log_info "Detected: $DISTRO ($CODENAME)"

# Update package lists
log_info "Updating package lists..."
apt-get update

# Install prerequisites
log_info "Installing prerequisites..."
apt-get install -y \
    linux-headers-amd64 \
    build-essential \
    dkms \
    bc \
    bison \
    flex \
    libssl-dev \
    libelf-dev \
    libncurses-dev

# Install latest kernel from backports if available
log_info "Checking for latest kernel..."

# Enable backports repository
if ! grep -q "bookworm-backports" /etc/apt/sources.list /etc/apt/sources.list.d/* 2>/dev/null; then
    log_info "Adding backports repository..."
    echo "deb http://deb.debian.org/debian bookworm-backports main contrib non-free non-free-firmware" >> /etc/apt/sources.list.d/backports.list
    apt-get update
fi

# Get available kernel versions
CURRENT_KERNEL=$(uname -r)
log_info "Current kernel: $CURRENT_KERNEL"

# Install latest kernel from backports
log_info "Installing latest kernel from backports..."
apt-get install -y -t bookworm-backports \
    linux-image-amd64 \
    linux-headers-amd64 \
    2>/dev/null || apt-get install -y linux-image-amd64 linux-headers-amd64

# Install firmware
log_info "Installing firmware packages..."
apt-get install -y \
    firmware-linux \
    firmware-linux-nonfree \
    firmware-misc-nonfree \
    intel-microcode \
    amd64-microcode \
    2>/dev/null || true

# Configure kernel parameters for virtualization
log_info "Configuring kernel parameters..."

cat > /etc/sysctl.d/99-cvp-kernel.conf << 'EOF'
# CVP Kernel Parameters for Virtualization

# Enable IP forwarding
net.ipv4.ip_forward = 1
net.ipv6.conf.all.forwarding = 1

# Bridge settings
net.bridge.bridge-nf-call-iptables = 1
net.bridge.bridge-nf-call-ip6tables = 1
net.bridge.bridge-nf-call-arptables = 1

# Memory management
vm.swappiness = 10
vm.dirty_ratio = 60
vm.dirty_background_ratio = 2
vm.overcommit_memory = 1
vm.overcommit_ratio = 50

# Huge pages (adjust based on available memory)
# vm.nr_hugepages = 1024

# File descriptors
fs.file-max = 2097152
fs.inotify.max_user_watches = 524288
fs.inotify.max_user_instances = 1024
fs.aio-max-nr = 1048576

# Network performance
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 65535
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.ipv4.tcp_rmem = 4096 12582912 16777216
net.ipv4.tcp_wmem = 4096 12582912 16777216
net.ipv4.tcp_max_syn_backlog = 65535
net.ipv4.tcp_fin_timeout = 30
net.ipv4.tcp_keepalive_time = 300
net.ipv4.tcp_keepalive_probes = 5
net.ipv4.tcp_keepalive_intvl = 15

# NUMA balancing
kernel.numa_balancing = 1

# Kernel security
kernel.dmesg_restrict = 0
kernel.kptr_restrict = 1

# Process limits
kernel.pid_max = 4194304
kernel.threads-max = 4194304
EOF

# Apply sysctl settings
sysctl --system

# Configure kernel modules
log_info "Configuring kernel modules..."

cat > /etc/modules-load.d/cvp-virtualization.conf << 'EOF'
# CVP Virtualization Modules

# KVM
kvm
kvm_intel
kvm_amd

# Networking
br_netfilter
overlay
vxlan
bonding
8021q

# Storage
nbd
loop

# VFIO for GPU passthrough
vfio
vfio_iommu_type1
vfio_pci

# Virtio
virtio
virtio_pci
virtio_net
virtio_blk
virtio_scsi
virtio_balloon
virtio_console
virtio_rng

# vhost
vhost_net
vhost_scsi
vhost_vsock

# Open vSwitch
openvswitch

# iSCSI
iscsi_tcp
libiscsi
scsi_transport_iscsi

# NFS
nfs
nfsd

# Connection tracking
nf_conntrack
nf_nat
EOF

# Load modules now
for module in kvm kvm_intel kvm_amd br_netfilter overlay vhost_net; do
    modprobe "$module" 2>/dev/null || true
done

# Configure GRUB for virtualization
log_info "Configuring GRUB..."

# Backup original
cp /etc/default/grub /etc/default/grub.backup

# Update GRUB configuration
sed -i 's/GRUB_CMDLINE_LINUX_DEFAULT="[^"]*"/GRUB_CMDLINE_LINUX_DEFAULT="quiet intel_iommu=on amd_iommu=on iommu=pt kvm.ignore_msrs=1 kvm.report_ignored_msrs=0 mitigations=off"/' /etc/default/grub

# Update GRUB
update-grub

# Verify KVM support
log_info "Verifying KVM support..."
if [ -e /dev/kvm ]; then
    log_info "KVM is available"
    if [ -r /dev/kvm ]; then
        log_info "KVM is accessible"
    else
        log_warn "KVM is not accessible, fixing permissions..."
        chmod 666 /dev/kvm
    fi
else
    log_warn "KVM device not found. Hardware virtualization may not be enabled in BIOS."
fi

# Check CPU virtualization support
if grep -E "(vmx|svm)" /proc/cpuinfo > /dev/null; then
    log_info "CPU virtualization extensions detected"
else
    log_warn "CPU virtualization extensions not detected. Enable VT-x/AMD-V in BIOS."
fi

# Install latest kernel version info
INSTALLED_KERNEL=$(dpkg -l | grep linux-image | grep -v meta | tail -1 | awk '{print $3}')
log_info "Installed kernel version: $INSTALLED_KERNEL"

# Summary
log_info ""
log_info "Kernel installation complete!"
log_info "=============================="
log_info "Current kernel: $CURRENT_KERNEL"
log_info "Installed kernel: $INSTALLED_KERNEL"
log_info ""
log_info "A reboot is required to use the new kernel."
log_info "Run 'reboot' when ready."
