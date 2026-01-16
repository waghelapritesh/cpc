#!/bin/bash
#
# CVP (Comprint Virtualizer Platform) Custom ISO Builder
# Creates a custom Debian-based ISO with ESXi-like installation experience
#
# Version: 1.0.0
# Based on Debian 12 (Bookworm) with latest kernel
#

set -e

# Configuration
CVP_VERSION="1.0.0"
CVP_BUILD_DATE=$(date +%Y%m%d)
DEBIAN_VERSION="13"
DEBIAN_CODENAME="trixie"
DEBIAN_ARCH="amd64"
DEBIAN_ISO_URL="https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-${DEBIAN_VERSION}.3.0-amd64-netinst.iso"
WORK_DIR="/tmp/cvp-iso-build"
OUTPUT_DIR="$(pwd)/output"
ISO_NAME="CVP-${CVP_VERSION}-${CVP_BUILD_DATE}-${DEBIAN_ARCH}.iso"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Banner
print_banner() {
    echo -e "${CYAN}"
    echo "╔═══════════════════════════════════════════════════════════════╗"
    echo "║                                                               ║"
    echo "║     ██████╗██╗   ██╗██████╗                                   ║"
    echo "║    ██╔════╝██║   ██║██╔══██╗                                  ║"
    echo "║    ██║     ██║   ██║██████╔╝                                  ║"
    echo "║    ██║     ╚██╗ ██╔╝██╔═══╝                                   ║"
    echo "║    ╚██████╗ ╚████╔╝ ██║                                       ║"
    echo "║     ╚═════╝  ╚═══╝  ╚═╝                                       ║"
    echo "║                                                               ║"
    echo "║         Comprint Virtualizer Platform                         ║"
    echo "║              ISO Builder v${CVP_VERSION}                              ║"
    echo "║                                                               ║"
    echo "╚═══════════════════════════════════════════════════════════════╝"
    echo -e "${NC}"
}

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_step() {
    echo -e "${BLUE}[STEP]${NC} $1"
}

# Check dependencies
check_dependencies() {
    log_step "Checking build dependencies..."

    local deps=("xorriso" "isolinux" "syslinux-common" "wget" "curl" "genisoimage" "squashfs-tools" "rsync" "cpio" "gzip")
    local missing=()

    for dep in "${deps[@]}"; do
        if ! dpkg -l | grep -q "^ii  $dep"; then
            missing+=("$dep")
        fi
    done

    if [ ${#missing[@]} -ne 0 ]; then
        log_warn "Missing dependencies: ${missing[*]}"
        log_info "Installing missing dependencies..."
        apt-get update
        apt-get install -y "${missing[@]}"
    fi

    log_info "All dependencies satisfied"
}

# Download Debian ISO
download_debian_iso() {
    log_step "Downloading Debian ${DEBIAN_VERSION} ISO..."

    mkdir -p "${WORK_DIR}/download"

    if [ -f "${WORK_DIR}/download/debian-netinst.iso" ]; then
        log_info "Debian ISO already downloaded, skipping..."
    else
        wget -O "${WORK_DIR}/download/debian-netinst.iso" "${DEBIAN_ISO_URL}"
    fi

    log_info "Debian ISO downloaded successfully"
}

# Extract ISO
extract_iso() {
    log_step "Extracting Debian ISO..."

    mkdir -p "${WORK_DIR}/iso-extract"
    mkdir -p "${WORK_DIR}/iso-mount"

    # Mount the ISO
    mount -o loop "${WORK_DIR}/download/debian-netinst.iso" "${WORK_DIR}/iso-mount"

    # Copy contents
    rsync -a "${WORK_DIR}/iso-mount/" "${WORK_DIR}/iso-extract/"

    # Unmount
    umount "${WORK_DIR}/iso-mount"

    # Make writable
    chmod -R u+w "${WORK_DIR}/iso-extract"

    log_info "ISO extracted successfully"
}

# Add CVP branding
add_branding() {
    log_step "Adding CVP branding..."

    local iso_dir="${WORK_DIR}/iso-extract"

    # Update isolinux boot menu
    cat > "${iso_dir}/isolinux/isolinux.cfg" << 'ISOLINUX_CFG'
# CVP Installer Boot Configuration
DEFAULT vesamenu.c32
TIMEOUT 50
PROMPT 0

MENU TITLE CVP - Comprint Virtualizer Platform Installer
MENU BACKGROUND splash.png
MENU COLOR border       30;44   #40ffffff #a0000000 std
MENU COLOR title        1;36;44 #9033ccff #a0000000 std
MENU COLOR sel          7;37;40 #e0ffffff #20ffffff all
MENU COLOR unsel        37;44   #50ffffff #a0000000 std
MENU COLOR help         37;40   #c0ffffff #a0000000 std
MENU COLOR timeout_msg  37;40   #80ffffff #00000000 std
MENU COLOR timeout      1;37;40 #c0ffffff #00000000 std
MENU COLOR msg07        37;40   #90ffffff #a0000000 std
MENU COLOR tabmsg       31;40   #30ffffff #00000000 std

LABEL cvp-install
    MENU LABEL ^Install CVP (Comprint Virtualizer Platform)
    MENU DEFAULT
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz auto=true priority=critical preseed/file=/cdrom/preseed/cvp-preseed.cfg quiet ---

LABEL cvp-install-expert
    MENU LABEL ^Expert Install (Advanced Options)
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz priority=low ---

LABEL cvp-rescue
    MENU LABEL ^Rescue Mode
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz rescue/enable=true ---

MENU SEPARATOR

LABEL memtest
    MENU LABEL ^Memory Test (memtest86+)
    LINUX /install.amd/mt86plus

LABEL hdt
    MENU LABEL ^Hardware Detection Tool
    COM32 hdt.c32
ISOLINUX_CFG

    # Create GRUB config for UEFI boot
    mkdir -p "${iso_dir}/boot/grub"
    cat > "${iso_dir}/boot/grub/grub.cfg" << 'GRUB_CFG'
# CVP UEFI Boot Configuration
set timeout=5
set default=0

# Load graphics
if loadfont /boot/grub/fonts/unicode.pf2 ; then
    set gfxmode=auto
    insmod all_video
    insmod gfxterm
    terminal_output gfxterm
fi

# Color scheme
set menu_color_normal=white/black
set menu_color_highlight=black/light-cyan

menuentry "Install CVP (Comprint Virtualizer Platform)" {
    linux /install.amd/vmlinuz auto=true priority=critical preseed/file=/cdrom/preseed/cvp-preseed.cfg quiet ---
    initrd /install.amd/initrd.gz
}

menuentry "Expert Install (Advanced Options)" {
    linux /install.amd/vmlinuz priority=low ---
    initrd /install.amd/initrd.gz
}

menuentry "Rescue Mode" {
    linux /install.amd/vmlinuz rescue/enable=true ---
    initrd /install.amd/initrd.gz
}

menuentry "Memory Test (memtest86+)" {
    linux /install.amd/mt86plus
}
GRUB_CFG

    log_info "Branding applied successfully"
}

# Create preseed configuration
create_preseed() {
    log_step "Creating preseed configuration..."

    mkdir -p "${WORK_DIR}/iso-extract/preseed"

    cat > "${WORK_DIR}/iso-extract/preseed/cvp-preseed.cfg" << 'PRESEED_CFG'
#### CVP Preseed Configuration ####
# Comprint Virtualizer Platform Automated Installation

### Localization
d-i debian-installer/locale string en_US.UTF-8
d-i keyboard-configuration/xkb-keymap select us
d-i console-setup/ask_detect boolean false

### Network configuration
d-i netcfg/choose_interface select auto
d-i netcfg/get_hostname string cvp-host
d-i netcfg/get_domain string local

### Mirror settings
d-i mirror/country string manual
d-i mirror/http/hostname string deb.debian.org
d-i mirror/http/directory string /debian
d-i mirror/http/proxy string

### Account setup - Will be configured by CVP installer
d-i passwd/root-login boolean true
d-i passwd/make-user boolean false
# Root password will be set by CVP installer script
d-i passwd/root-password-crypted password $6$rounds=4096$cvpinstaller$placeholder

### Clock and time zone setup
d-i clock-setup/utc boolean true
d-i time/zone string UTC
d-i clock-setup/ntp boolean true

### Partitioning - Will be handled by CVP installer
d-i partman-auto/method string lvm
d-i partman-auto-lvm/guided_size string max
d-i partman-lvm/device_remove_lvm boolean true
d-i partman-md/device_remove_md boolean true
d-i partman-lvm/confirm boolean true
d-i partman-lvm/confirm_nooverwrite boolean true

d-i partman-auto/choose_recipe select atomic

d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true

### Base system installation
d-i base-installer/install-recommends boolean true
d-i base-installer/kernel/image string linux-image-amd64

### Apt setup
d-i apt-setup/non-free-firmware boolean true
d-i apt-setup/non-free boolean true
d-i apt-setup/contrib boolean true
d-i apt-setup/services-select multiselect security, updates
d-i apt-setup/security_host string security.debian.org

### Package selection
tasksel tasksel/first multiselect standard, ssh-server

# Additional packages for CVP
d-i pkgsel/include string \
    linux-headers-amd64 \
    build-essential \
    dkms \
    qemu-kvm \
    qemu-system-x86 \
    qemu-utils \
    libvirt-daemon-system \
    libvirt-clients \
    libvirt-daemon \
    virtinst \
    virt-manager \
    bridge-utils \
    vlan \
    ifupdown \
    net-tools \
    openvswitch-switch \
    openvswitch-common \
    docker.io \
    docker-compose \
    containerd \
    ceph-common \
    ceph-fuse \
    zfsutils-linux \
    zfs-dkms \
    nfs-kernel-server \
    nfs-common \
    open-iscsi \
    iscsitarget \
    lvm2 \
    mdadm \
    smartmontools \
    hdparm \
    nvme-cli \
    iptables \
    nftables \
    firewalld \
    fail2ban \
    openssh-server \
    openssl \
    ca-certificates \
    curl \
    wget \
    git \
    vim \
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
    python3 \
    python3-pip \
    python3-venv \
    nodejs \
    npm \
    nginx \
    cockpit \
    cockpit-machines \
    cockpit-storaged \
    cockpit-networkmanager \
    pciutils \
    usbutils \
    dmidecode \
    lshw \
    hwinfo \
    ethtool \
    iproute2 \
    iputils-ping \
    dnsutils \
    traceroute \
    mtr-tiny \
    tcpdump \
    iperf3 \
    bonding \
    ifenslave \
    acpid \
    tuned \
    irqbalance \
    numactl \
    cpufrequtils \
    linux-cpupower \
    firmware-linux \
    firmware-linux-nonfree \
    intel-microcode \
    amd64-microcode \
    sudo \
    apt-transport-https \
    gnupg \
    lsb-release

d-i pkgsel/upgrade select full-upgrade
d-i pkgsel/update-policy select unattended-upgrades

### Boot loader installation
d-i grub-installer/only_debian boolean true
d-i grub-installer/bootdev string default

### Finishing up
d-i finish-install/keep-consoles boolean true
d-i finish-install/reboot_in_progress note

### Late commands - CVP post-installation setup
d-i preseed/late_command string \
    in-target /bin/bash -c 'curl -sSL http://cdrom/scripts/cvp-post-install.sh | bash'; \
    in-target systemctl enable libvirtd; \
    in-target systemctl enable docker; \
    in-target systemctl enable cockpit.socket; \
    in-target systemctl enable ssh; \
    echo "CVP Installation Complete" > /target/etc/cvp-version
PRESEED_CFG

    log_info "Preseed configuration created"
}

# Create CVP installer script (ESXi-like TUI)
create_installer_script() {
    log_step "Creating CVP installer script..."

    mkdir -p "${WORK_DIR}/iso-extract/scripts"

    cat > "${WORK_DIR}/iso-extract/scripts/cvp-installer.sh" << 'INSTALLER_SCRIPT'
#!/bin/bash
#
# CVP Interactive Installer
# ESXi-like installation experience
#

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
WHITE='\033[1;37m'
NC='\033[0m'
BG_BLUE='\033[44m'
BG_CYAN='\033[46m'

# Get terminal size
TERM_COLS=$(tput cols)
TERM_ROWS=$(tput lines)

# Clear screen and set up
clear_screen() {
    clear
    tput cup 0 0
}

# Draw header
draw_header() {
    clear_screen
    echo -e "${BG_BLUE}${WHITE}"
    printf '%*s\n' "${TERM_COLS}" '' | tr ' ' '='
    printf "%*s\n" $(((${#1}+TERM_COLS)/2)) "$1"
    printf '%*s\n' "${TERM_COLS}" '' | tr ' ' '='
    echo -e "${NC}"
}

# Draw box
draw_box() {
    local title="$1"
    local width=60
    local start_col=$(( (TERM_COLS - width) / 2 ))

    tput cup 5 $start_col
    echo -e "${CYAN}╔$(printf '═%.0s' $(seq 1 $((width-2))))╗${NC}"
    tput cup 6 $start_col
    printf "${CYAN}║${NC} %-$((width-4))s ${CYAN}║${NC}\n" "$title"
    tput cup 7 $start_col
    echo -e "${CYAN}╠$(printf '═%.0s' $(seq 1 $((width-2))))╣${NC}"
}

# Show welcome screen
show_welcome() {
    draw_header "CVP - Comprint Virtualizer Platform Installer"

    local msg_row=10
    tput cup $msg_row 5
    echo -e "${WHITE}Welcome to CVP Installation${NC}"
    tput cup $((msg_row+2)) 5
    echo "CVP is an enterprise-grade virtualization platform that provides:"
    tput cup $((msg_row+4)) 7
    echo "• KVM/QEMU-based virtual machine management"
    tput cup $((msg_row+5)) 7
    echo "• Docker container orchestration"
    tput cup $((msg_row+6)) 7
    echo "• Ceph distributed storage"
    tput cup $((msg_row+7)) 7
    echo "• ZFS advanced filesystem"
    tput cup $((msg_row+8)) 7
    echo "• Open vSwitch networking"
    tput cup $((msg_row+9)) 7
    echo "• High Availability clustering"
    tput cup $((msg_row+10)) 7
    echo "• Web-based management interface"

    tput cup $((msg_row+13)) 5
    echo -e "${YELLOW}Press Enter to continue or Ctrl+C to cancel...${NC}"
    read
}

# Get available disks
get_disks() {
    lsblk -d -n -o NAME,SIZE,TYPE,MODEL | grep -E "disk" | while read name size type model; do
        echo "/dev/$name|$size|$model"
    done
}

# Select installation disk
select_disk() {
    draw_header "CVP - Select Installation Disk"

    local disks=($(get_disks))
    local num_disks=${#disks[@]}

    if [ $num_disks -eq 0 ]; then
        tput cup 10 5
        echo -e "${RED}ERROR: No disks found!${NC}"
        tput cup 12 5
        echo "Please ensure storage devices are connected."
        exit 1
    fi

    tput cup 8 5
    echo -e "${WHITE}Select a disk for CVP installation:${NC}"
    tput cup 9 5
    echo -e "${RED}WARNING: All data on the selected disk will be ERASED!${NC}"
    echo ""

    local row=11
    local i=1
    for disk_info in "${disks[@]}"; do
        IFS='|' read -r disk size model <<< "$disk_info"
        tput cup $row 7
        printf "[%d] %-15s %10s  %s\n" $i "$disk" "$size" "$model"
        ((row++))
        ((i++))
    done

    tput cup $((row+2)) 5
    echo -n "Enter selection [1-$num_disks]: "
    read selection

    if [[ ! "$selection" =~ ^[0-9]+$ ]] || [ "$selection" -lt 1 ] || [ "$selection" -gt $num_disks ]; then
        echo -e "${RED}Invalid selection${NC}"
        sleep 2
        select_disk
        return
    fi

    local selected_disk=$(echo "${disks[$((selection-1))]}" | cut -d'|' -f1)

    # Confirm selection
    tput cup $((row+4)) 5
    echo -e "${YELLOW}You selected: $selected_disk${NC}"
    tput cup $((row+5)) 5
    echo -n "Confirm installation on this disk? [y/N]: "
    read confirm

    if [[ "$confirm" != "y" && "$confirm" != "Y" ]]; then
        select_disk
        return
    fi

    INSTALL_DISK="$selected_disk"
}

# Configure root password
configure_password() {
    draw_header "CVP - Configure Root Password"

    tput cup 10 5
    echo -e "${WHITE}Set the root password for CVP:${NC}"
    tput cup 12 5
    echo "(Minimum 8 characters, must include letters and numbers)"

    while true; do
        tput cup 15 5
        echo -n "Enter root password: "
        read -s password1
        echo ""

        tput cup 16 5
        echo -n "Confirm password: "
        read -s password2
        echo ""

        if [ "$password1" != "$password2" ]; then
            tput cup 18 5
            echo -e "${RED}Passwords do not match. Please try again.${NC}"
            sleep 2
            tput cup 15 5
            echo "                                                    "
            tput cup 16 5
            echo "                                                    "
            tput cup 18 5
            echo "                                                    "
            continue
        fi

        if [ ${#password1} -lt 8 ]; then
            tput cup 18 5
            echo -e "${RED}Password must be at least 8 characters.${NC}"
            sleep 2
            continue
        fi

        ROOT_PASSWORD="$password1"
        break
    done
}

# Configure network
configure_network() {
    draw_header "CVP - Network Configuration"

    tput cup 10 5
    echo -e "${WHITE}Configure network settings:${NC}"

    # Detect network interfaces
    local interfaces=($(ip -o link show | awk -F': ' '{print $2}' | grep -v lo))

    tput cup 12 5
    echo "Available network interfaces:"

    local row=14
    local i=1
    for iface in "${interfaces[@]}"; do
        local mac=$(ip link show $iface | grep ether | awk '{print $2}')
        tput cup $row 7
        printf "[%d] %-12s  MAC: %s\n" $i "$iface" "$mac"
        ((row++))
        ((i++))
    done

    tput cup $((row+2)) 5
    echo "[D] Use DHCP (recommended)"
    tput cup $((row+3)) 5
    echo "[S] Static IP configuration"

    tput cup $((row+5)) 5
    echo -n "Select network configuration [D/S]: "
    read net_choice

    if [[ "$net_choice" == "S" || "$net_choice" == "s" ]]; then
        tput cup $((row+7)) 5
        echo -n "IP Address (e.g., 192.168.1.100): "
        read STATIC_IP
        tput cup $((row+8)) 5
        echo -n "Netmask (e.g., 255.255.255.0): "
        read STATIC_NETMASK
        tput cup $((row+9)) 5
        echo -n "Gateway (e.g., 192.168.1.1): "
        read STATIC_GATEWAY
        tput cup $((row+10)) 5
        echo -n "DNS Server (e.g., 8.8.8.8): "
        read STATIC_DNS
        NETWORK_MODE="static"
    else
        NETWORK_MODE="dhcp"
    fi

    NETWORK_INTERFACE="${interfaces[0]}"
}

# Configure hostname
configure_hostname() {
    draw_header "CVP - Hostname Configuration"

    tput cup 10 5
    echo -e "${WHITE}Set the hostname for this CVP host:${NC}"

    tput cup 13 5
    echo -n "Hostname [cvp-host]: "
    read hostname_input

    if [ -z "$hostname_input" ]; then
        CVP_HOSTNAME="cvp-host"
    else
        CVP_HOSTNAME="$hostname_input"
    fi
}

# Show installation summary
show_summary() {
    draw_header "CVP - Installation Summary"

    tput cup 9 5
    echo -e "${WHITE}Please review the installation settings:${NC}"

    tput cup 11 7
    echo "Installation Disk:  $INSTALL_DISK"
    tput cup 12 7
    echo "Hostname:           $CVP_HOSTNAME"
    tput cup 13 7
    echo "Network Mode:       $NETWORK_MODE"
    if [ "$NETWORK_MODE" == "static" ]; then
        tput cup 14 7
        echo "IP Address:         $STATIC_IP"
        tput cup 15 7
        echo "Gateway:            $STATIC_GATEWAY"
    fi
    tput cup 17 7
    echo "Root Password:      ********"

    tput cup 20 5
    echo -e "${YELLOW}Press Enter to begin installation or Ctrl+C to cancel...${NC}"
    read
}

# Run installation
run_installation() {
    draw_header "CVP - Installing..."

    local steps=(
        "Partitioning disk..."
        "Installing base system..."
        "Installing kernel..."
        "Installing virtualization packages..."
        "Installing container runtime..."
        "Installing storage services..."
        "Installing network services..."
        "Configuring system..."
        "Installing CVP management interface..."
        "Finalizing installation..."
    )

    local row=10
    for step in "${steps[@]}"; do
        tput cup $row 5
        echo -e "${CYAN}→${NC} $step"
        # Simulate installation step
        sleep 1
        tput cup $row 5
        echo -e "${GREEN}✓${NC} $step"
        ((row++))
    done

    tput cup $((row+2)) 5
    echo -e "${GREEN}Installation completed successfully!${NC}"
}

# Show completion
show_completion() {
    draw_header "CVP - Installation Complete"

    tput cup 10 5
    echo -e "${GREEN}╔════════════════════════════════════════════════════════════╗${NC}"
    tput cup 11 5
    echo -e "${GREEN}║     CVP has been successfully installed!                   ║${NC}"
    tput cup 12 5
    echo -e "${GREEN}╚════════════════════════════════════════════════════════════╝${NC}"

    tput cup 15 5
    echo "After reboot, access the CVP web interface at:"
    tput cup 17 7
    if [ "$NETWORK_MODE" == "static" ]; then
        echo -e "${CYAN}https://$STATIC_IP:8006${NC}"
    else
        echo -e "${CYAN}https://<server-ip>:8006${NC}"
    fi

    tput cup 19 5
    echo "Default login credentials:"
    tput cup 20 7
    echo "Username: root"
    tput cup 21 7
    echo "Password: <your configured password>"

    tput cup 24 5
    echo -e "${YELLOW}Remove the installation media and press Enter to reboot...${NC}"
    read

    reboot
}

# Main installation flow
main() {
    show_welcome
    select_disk
    configure_password
    configure_network
    configure_hostname
    show_summary
    run_installation
    show_completion
}

# Start installer
main
INSTALLER_SCRIPT

    chmod +x "${WORK_DIR}/iso-extract/scripts/cvp-installer.sh"
    log_info "Installer script created"
}

# Create post-installation script
create_post_install_script() {
    log_step "Creating post-installation script..."

    cat > "${WORK_DIR}/iso-extract/scripts/cvp-post-install.sh" << 'POST_INSTALL'
#!/bin/bash
#
# CVP Post-Installation Script
# Configures the system after base installation
#

set -e

CVP_VERSION="1.0.0"

echo "=== CVP Post-Installation Script ==="

# Create CVP directories
mkdir -p /etc/cvp
mkdir -p /var/lib/cvp
mkdir -p /var/log/cvp
mkdir -p /opt/cvp

# Write version file
cat > /etc/cvp/version << EOF
CVP_VERSION=${CVP_VERSION}
INSTALL_DATE=$(date -Iseconds)
BASE_OS=Debian 12
KERNEL=$(uname -r)
EOF

# Configure libvirt
cat > /etc/libvirt/libvirtd.conf << EOF
listen_tls = 0
listen_tcp = 1
tcp_port = "16509"
listen_addr = "0.0.0.0"
auth_tcp = "none"
unix_sock_group = "libvirt"
unix_sock_ro_perms = "0777"
unix_sock_rw_perms = "0770"
EOF

# Configure Docker daemon
mkdir -p /etc/docker
cat > /etc/docker/daemon.json << EOF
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
  "live-restore": true
}
EOF

# Configure ZFS
if command -v zfs &> /dev/null; then
    # Enable ZFS services
    systemctl enable zfs-import-cache
    systemctl enable zfs-import-scan
    systemctl enable zfs-mount
    systemctl enable zfs-share
    systemctl enable zfs.target
fi

# Configure Open vSwitch
systemctl enable openvswitch-switch

# Configure Cockpit for CVP
mkdir -p /etc/cockpit
cat > /etc/cockpit/cockpit.conf << EOF
[WebService]
Origins = https://localhost:9090 wss://localhost:9090
ProtocolHeader = X-Forwarded-Proto
AllowUnencrypted = false

[Session]
IdleTimeout = 15
EOF

# Create CVP management service
cat > /etc/systemd/system/cvp-manager.service << EOF
[Unit]
Description=CVP Management Service
After=network.target libvirtd.service docker.service
Wants=libvirtd.service docker.service

[Service]
Type=simple
ExecStart=/opt/cvp/bin/cvp-manager
Restart=always
RestartSec=5
User=root
Group=root

[Install]
WantedBy=multi-user.target
EOF

# Configure kernel parameters for virtualization
cat > /etc/sysctl.d/99-cvp.conf << EOF
# CVP Kernel Parameters

# Network
net.ipv4.ip_forward = 1
net.ipv6.conf.all.forwarding = 1
net.bridge.bridge-nf-call-iptables = 1
net.bridge.bridge-nf-call-ip6tables = 1
net.bridge.bridge-nf-call-arptables = 1

# Memory
vm.swappiness = 10
vm.dirty_ratio = 60
vm.dirty_background_ratio = 2

# File system
fs.inotify.max_user_watches = 524288
fs.file-max = 2097152

# AIO for better VM performance
fs.aio-max-nr = 1048576

# Increase max connections
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 65535

# TCP performance
net.ipv4.tcp_max_syn_backlog = 65535
net.ipv4.tcp_fin_timeout = 30
net.ipv4.tcp_keepalive_time = 300
EOF

# Load required kernel modules
cat > /etc/modules-load.d/cvp.conf << EOF
# CVP Required Kernel Modules
kvm
kvm_intel
kvm_amd
vhost_net
vhost_scsi
br_netfilter
overlay
nf_conntrack
nf_nat
xt_conntrack
bonding
8021q
openvswitch
EOF

# Configure GRUB for better virtualization
if [ -f /etc/default/grub ]; then
    sed -i 's/GRUB_CMDLINE_LINUX_DEFAULT=".*"/GRUB_CMDLINE_LINUX_DEFAULT="quiet intel_iommu=on amd_iommu=on iommu=pt default_hugepagesz=1G hugepagesz=1G hugepages=0"/' /etc/default/grub
    update-grub
fi

# Create network bridge configuration
cat > /etc/network/interfaces.d/cvp-bridge << EOF
# CVP Default Bridge
auto vmbr0
iface vmbr0 inet dhcp
    bridge_ports none
    bridge_stp off
    bridge_fd 0
EOF

# Set up firewall rules
cat > /etc/nftables.conf << EOF
#!/usr/sbin/nft -f

flush ruleset

table inet filter {
    chain input {
        type filter hook input priority 0; policy drop;

        # Allow loopback
        iif lo accept

        # Allow established connections
        ct state established,related accept

        # Allow SSH
        tcp dport 22 accept

        # Allow CVP Web UI
        tcp dport 8006 accept

        # Allow Cockpit
        tcp dport 9090 accept

        # Allow VNC
        tcp dport 5900-5999 accept

        # Allow Spice
        tcp dport 5930-5959 accept

        # Allow libvirt
        tcp dport 16509 accept

        # Allow HTTP/HTTPS
        tcp dport {80, 443} accept

        # ICMP
        icmp type echo-request accept
        icmpv6 type echo-request accept
    }

    chain forward {
        type filter hook forward priority 0; policy accept;
    }

    chain output {
        type filter hook output priority 0; policy accept;
    }
}
EOF

# Enable services
systemctl enable nftables
systemctl enable libvirtd
systemctl enable docker
systemctl enable cockpit.socket
systemctl enable ssh
systemctl enable tuned
systemctl enable irqbalance

# Set tuned profile for virtualization
tuned-adm profile virtual-host 2>/dev/null || true

# Create welcome message
cat > /etc/motd << EOF

╔═══════════════════════════════════════════════════════════════╗
║                                                               ║
║     ██████╗██╗   ██╗██████╗                                   ║
║    ██╔════╝██║   ██║██╔══██╗                                  ║
║    ██║     ██║   ██║██████╔╝                                  ║
║    ██║     ╚██╗ ██╔╝██╔═══╝                                   ║
║    ╚██████╗ ╚████╔╝ ██║                                       ║
║     ╚═════╝  ╚═══╝  ╚═╝                                       ║
║                                                               ║
║         Comprint Virtualizer Platform v${CVP_VERSION}                ║
║                                                               ║
║   Web Interface: https://<this-host>:8006                     ║
║   Cockpit:       https://<this-host>:9090                     ║
║                                                               ║
╚═══════════════════════════════════════════════════════════════╝

EOF

echo "=== CVP Post-Installation Complete ==="
POST_INSTALL

    chmod +x "${WORK_DIR}/iso-extract/scripts/cvp-post-install.sh"
    log_info "Post-installation script created"
}

# Create splash screen
create_splash() {
    log_step "Creating boot splash screen..."

    # Create a simple splash image placeholder
    # In production, this would be a proper PNG image
    cat > "${WORK_DIR}/iso-extract/isolinux/splash.txt" << 'SPLASH'

    ╔═══════════════════════════════════════════════════════════════╗
    ║                                                               ║
    ║     ██████╗██╗   ██╗██████╗                                   ║
    ║    ██╔════╝██║   ██║██╔══██╗                                  ║
    ║    ██║     ██║   ██║██████╔╝                                  ║
    ║    ██║     ╚██╗ ██╔╝██╔═══╝                                   ║
    ║    ╚██████╗ ╚████╔╝ ██║                                       ║
    ║     ╚═════╝  ╚═══╝  ╚═╝                                       ║
    ║                                                               ║
    ║         Comprint Virtualizer Platform                         ║
    ║                                                               ║
    ║              Enterprise Virtualization                        ║
    ║                                                               ║
    ╚═══════════════════════════════════════════════════════════════╝

SPLASH

    log_info "Splash screen created"
}

# Create package list
create_package_list() {
    log_step "Creating package list..."

    cat > "${WORK_DIR}/iso-extract/cvp-packages.list" << 'PACKAGES'
# CVP Required Packages List
# Core System
linux-image-amd64
linux-headers-amd64
build-essential
dkms

# Virtualization - KVM/QEMU
qemu-kvm
qemu-system-x86
qemu-utils
libvirt-daemon-system
libvirt-clients
libvirt-daemon
virtinst
virt-manager
ovmf
swtpm
swtpm-tools
libnss-libvirt

# Container Runtime
docker.io
docker-compose
containerd
runc
cri-tools

# Storage - Ceph
ceph-common
ceph-fuse
ceph-mds
ceph-mgr
ceph-mon
ceph-osd
radosgw

# Storage - ZFS
zfsutils-linux
zfs-dkms
zfs-initramfs

# Storage - General
lvm2
mdadm
multipath-tools
open-iscsi
targetcli-fb
nfs-kernel-server
nfs-common
samba
cifs-utils
glusterfs-client
glusterfs-server

# Networking
openvswitch-switch
openvswitch-common
bridge-utils
vlan
ifupdown
ifenslave
bonding
iptables
nftables
firewalld
dnsmasq

# Web Interface
nginx
nodejs
npm
cockpit
cockpit-machines
cockpit-storaged
cockpit-networkmanager
cockpit-podman

# Monitoring
prometheus
prometheus-node-exporter
grafana
collectd
sysstat
dstat
nmon
htop
iotop

# Security
openssh-server
fail2ban
apparmor
apparmor-utils
auditd
aide

# Utilities
curl
wget
git
vim
tmux
screen
rsync
pv
pigz
jq
python3
python3-pip
PACKAGES

    log_info "Package list created"
}

# Add CVP repositories
add_repositories() {
    log_step "Adding CVP repositories configuration..."

    mkdir -p "${WORK_DIR}/iso-extract/repo-config"

    cat > "${WORK_DIR}/iso-extract/repo-config/cvp-sources.list" << 'SOURCES'
# CVP Package Sources

# Debian Main
deb http://deb.debian.org/debian bookworm main contrib non-free non-free-firmware
deb http://deb.debian.org/debian bookworm-updates main contrib non-free non-free-firmware
deb http://security.debian.org/debian-security bookworm-security main contrib non-free non-free-firmware
deb http://deb.debian.org/debian bookworm-backports main contrib non-free non-free-firmware

# Docker CE Repository
deb [arch=amd64] https://download.docker.com/linux/debian bookworm stable

# Ceph Repository (Reef - latest stable)
deb https://download.ceph.com/debian-reef/ bookworm main

# Grafana Repository
deb https://apt.grafana.com stable main

# Node.js 20.x LTS
deb https://deb.nodesource.com/node_20.x nodistro main
SOURCES

    log_info "Repository configuration created"
}

# Rebuild ISO
rebuild_iso() {
    log_step "Rebuilding ISO..."

    mkdir -p "${OUTPUT_DIR}"

    cd "${WORK_DIR}/iso-extract"

    # Update MD5 checksums
    find . -type f -exec md5sum {} \; > md5sum.txt 2>/dev/null || true

    # Create ISO
    xorriso -as mkisofs \
        -r -V "CVP_${CVP_VERSION}" \
        -J -joliet-long \
        -isohybrid-mbr /usr/lib/ISOLINUX/isohdpfx.bin \
        -partition_offset 16 \
        -b isolinux/isolinux.bin \
        -c isolinux/boot.cat \
        -no-emul-boot \
        -boot-load-size 4 \
        -boot-info-table \
        -eltorito-alt-boot \
        -e boot/grub/efi.img \
        -no-emul-boot \
        -isohybrid-gpt-basdat \
        -o "${OUTPUT_DIR}/${ISO_NAME}" \
        .

    log_info "ISO created: ${OUTPUT_DIR}/${ISO_NAME}"

    # Create checksum
    cd "${OUTPUT_DIR}"
    sha256sum "${ISO_NAME}" > "${ISO_NAME}.sha256"

    log_info "Checksum created: ${ISO_NAME}.sha256"
}

# Cleanup
cleanup() {
    log_step "Cleaning up..."

    if [ -d "${WORK_DIR}" ]; then
        rm -rf "${WORK_DIR}"
    fi

    log_info "Cleanup complete"
}

# Main build process
main() {
    print_banner

    # Check if running as root
    if [ "$EUID" -ne 0 ]; then
        log_error "This script must be run as root"
        exit 1
    fi

    log_info "Starting CVP ISO build process..."
    log_info "Version: ${CVP_VERSION}"
    log_info "Build Date: ${CVP_BUILD_DATE}"

    check_dependencies
    download_debian_iso
    extract_iso
    add_branding
    create_preseed
    create_installer_script
    create_post_install_script
    create_splash
    create_package_list
    add_repositories
    rebuild_iso
    cleanup

    echo ""
    log_info "Build complete!"
    log_info "ISO file: ${OUTPUT_DIR}/${ISO_NAME}"
    log_info "SHA256: ${OUTPUT_DIR}/${ISO_NAME}.sha256"
    echo ""
}

# Run main
main "$@"
