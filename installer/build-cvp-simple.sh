#!/bin/bash
#
# CVP Simple ISO Builder
# Uses Debian installer with preseed but adds post-install TUI for DCUI
#

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CVP_VERSION="1.0.0"
BUILD_DATE=$(date +%Y%m%d-%H%M%S)

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

echo -e "${CYAN}"
echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║              CVP ISO Builder (Simple Mode)                    ║"
echo "║                    Version $CVP_VERSION                              ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo -e "${NC}"

if [ "$EUID" -ne 0 ]; then
    echo -e "${RED}Error: This script must be run as root${NC}"
    exit 1
fi

# Configuration
DEBIAN_ISO_URL="https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.3.0-amd64-netinst.iso"
WORK_DIR="/tmp/cvp-build-$$"
OUTPUT_DIR="${SCRIPT_DIR}/output"
ISO_NAME="CVP-${CVP_VERSION}-${BUILD_DATE}.iso"

echo -e "${GREEN}[1/8]${NC} Installing dependencies..."
apt-get update -qq
apt-get install -y -qq xorriso isolinux syslinux-common p7zip-full grub-efi-amd64-bin grub-pc-bin mtools dosfstools

echo -e "${GREEN}[2/8]${NC} Creating directories..."
mkdir -p "$WORK_DIR"/{iso-extract,iso-mount}
mkdir -p "$OUTPUT_DIR"

echo -e "${GREEN}[3/8]${NC} Getting Debian ISO..."
CACHED_ISO="/var/cache/cvp/debian-netinst.iso"
mkdir -p /var/cache/cvp

if [ -f "$CACHED_ISO" ] && [ "$(stat -c%s "$CACHED_ISO" 2>/dev/null)" -gt 700000000 ]; then
    echo "Using cached ISO..."
else
    echo "Downloading Debian 13 netinst ISO..."
    rm -f "$CACHED_ISO" 2>/dev/null
    wget --continue --tries=3 --timeout=60 --progress=bar:force -O "$CACHED_ISO" "$DEBIAN_ISO_URL"
fi

echo -e "${GREEN}[4/8]${NC} Extracting ISO..."
7z x -o"$WORK_DIR/iso-extract" "$CACHED_ISO" -y > /dev/null
chmod -R u+w "$WORK_DIR/iso-extract"

echo -e "${GREEN}[5/8]${NC} Creating preseed configuration..."
mkdir -p "$WORK_DIR/iso-extract/preseed"

# Create preseed that does minimal install, then runs setup TUI on first boot
cat > "$WORK_DIR/iso-extract/preseed/cvp.cfg" << 'PRESEED'
#### CVP Preseed - Minimal Install with First-Boot Setup ####

### Localization ###
d-i debian-installer/locale string en_US.UTF-8
d-i keyboard-configuration/xkb-keymap select us

### Network ###
d-i netcfg/choose_interface select auto
d-i netcfg/get_hostname string cvp-host
d-i netcfg/get_domain string local

### Mirror ###
d-i mirror/country string manual
d-i mirror/http/hostname string deb.debian.org
d-i mirror/http/directory string /debian
d-i mirror/http/proxy string
d-i mirror/suite string trixie

### Account Setup - Temporary, will be changed by setup wizard ###
d-i passwd/root-login boolean true
d-i passwd/make-user boolean false
d-i passwd/root-password password cvptemp123
d-i passwd/root-password-again password cvptemp123

### Clock ###
d-i clock-setup/utc boolean true
d-i time/zone string UTC
d-i clock-setup/ntp boolean true

### Partitioning - Will be redone by setup wizard if needed ###
d-i partman-auto/method string lvm
d-i partman-auto-lvm/guided_size string max
d-i partman-lvm/device_remove_lvm boolean true
d-i partman-lvm/confirm boolean true
d-i partman-lvm/confirm_nooverwrite boolean true
d-i partman-auto/choose_recipe select atomic
d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i partman-efi/non_efi_system boolean true

### Base System ###
d-i base-installer/install-recommends boolean true
d-i base-installer/kernel/image string linux-image-amd64

### APT ###
d-i apt-setup/non-free-firmware boolean true
d-i apt-setup/non-free boolean true
d-i apt-setup/contrib boolean true

### Package Selection ###
tasksel tasksel/first multiselect standard, ssh-server

d-i pkgsel/include string \
    linux-headers-amd64 \
    qemu-kvm qemu-system-x86 qemu-utils \
    libvirt-daemon-system libvirt-clients virtinst \
    docker.io containerd \
    openvswitch-switch bridge-utils \
    cockpit cockpit-machines \
    dialog \
    sudo curl wget git htop tmux \
    openssh-server fail2ban

d-i pkgsel/upgrade select full-upgrade

### Bootloader ###
d-i grub-installer/only_debian boolean true
d-i grub-installer/bootdev string default
d-i debian-installer/add-kernel-opts string quiet intel_iommu=on amd_iommu=on

### Finishing ###
d-i finish-install/reboot_in_progress note

### Late Commands - Install CVP components ###
d-i preseed/late_command string \
    mkdir -p /target/opt/cvp /target/etc/cvp; \
    echo "CVP_VERSION=1.0.0" > /target/etc/cvp/version; \
    cp /cdrom/cvp/cvp-dcui.sh /target/usr/local/bin/cvp-dcui; \
    chmod +x /target/usr/local/bin/cvp-dcui; \
    cp /cdrom/cvp/cvp-dcui.service /target/etc/systemd/system/; \
    cp /cdrom/cvp/cvp-setup.sh /target/opt/cvp/; \
    chmod +x /target/opt/cvp/cvp-setup.sh; \
    cp /cdrom/cvp/cvp-firstboot.service /target/etc/systemd/system/; \
    in-target systemctl enable cvp-firstboot.service; \
    in-target systemctl enable libvirtd; \
    in-target systemctl enable docker; \
    in-target systemctl enable cockpit.socket; \
    in-target systemctl enable fail2ban; \
    echo 'net.ipv4.ip_forward=1' >> /target/etc/sysctl.d/99-cvp.conf
PRESEED

echo -e "${GREEN}[6/8]${NC} Creating CVP scripts..."
mkdir -p "$WORK_DIR/iso-extract/cvp"

# Copy DCUI scripts
cp "$SCRIPT_DIR/scripts/cvp-dcui.sh" "$WORK_DIR/iso-extract/cvp/"
cp "$SCRIPT_DIR/scripts/cvp-dcui.service" "$WORK_DIR/iso-extract/cvp/"

# Create first-boot setup wizard
cat > "$WORK_DIR/iso-extract/cvp/cvp-setup.sh" << 'SETUP'
#!/bin/bash
#
# CVP First-Boot Setup Wizard
# Runs once after installation to configure the system
#

export DIALOGRC=/tmp/cvp-dialogrc
export TERM=linux

# Create theme
cat > "$DIALOGRC" << 'EOF'
use_shadow = OFF
use_colors = ON
screen_color = (WHITE,BLACK,OFF)
dialog_color = (BLACK,WHITE,OFF)
title_color = (YELLOW,WHITE,ON)
border_color = (WHITE,WHITE,ON)
button_active_color = (WHITE,BLUE,ON)
button_inactive_color = (BLACK,WHITE,OFF)
menubox_color = (BLACK,WHITE,OFF)
item_color = (BLACK,WHITE,OFF)
item_selected_color = (WHITE,BLUE,ON)
tag_color = (YELLOW,WHITE,ON)
gauge_color = (YELLOW,BLUE,ON)
EOF

show_welcome() {
    dialog --backtitle "CVP Initial Setup" \
           --title "[ Welcome to CVP ]" \
           --msgbox "\n\
    ██████╗██╗   ██╗██████╗ \n\
   ██╔════╝██║   ██║██╔══██╗\n\
   ██║     ██║   ██║██████╔╝\n\
   ██║     ╚██╗ ██╔╝██╔═══╝ \n\
   ╚██████╗ ╚████╔╝ ██║     \n\
    ╚═════╝  ╚═══╝  ╚═╝     \n\n\
   Comprint Virtualizer Platform\n\n\
   Welcome! Let's configure your system.\n\n\
   Press ENTER to continue." 20 50
}

get_admin_user() {
    ADMIN_USER=$(dialog --backtitle "CVP Initial Setup" \
           --title "[ Create Administrator ]" \
           --inputbox "\nEnter administrator username:" \
           10 50 "admin" \
           3>&1 1>&2 2>&3) || return 1

    while true; do
        ADMIN_PASS=$(dialog --backtitle "CVP Initial Setup" \
               --title "[ Create Administrator ]" \
               --insecure \
               --passwordbox "\nEnter password for '$ADMIN_USER' (min 6 chars):" \
               10 55 3>&1 1>&2 2>&3) || return 1

        [ ${#ADMIN_PASS} -lt 6 ] && { dialog --msgbox "Password too short!" 6 30; continue; }

        CONFIRM=$(dialog --backtitle "CVP Initial Setup" \
               --insecure \
               --passwordbox "\nConfirm password:" \
               10 55 3>&1 1>&2 2>&3) || return 1

        [ "$ADMIN_PASS" = "$CONFIRM" ] && break
        dialog --msgbox "Passwords don't match!" 6 30
    done
    return 0
}

get_hostname() {
    HOSTNAME=$(dialog --backtitle "CVP Initial Setup" \
           --title "[ System Hostname ]" \
           --inputbox "\nEnter system hostname:" \
           10 50 "$(hostname)" \
           3>&1 1>&2 2>&3)
    return $?
}

get_network() {
    NET_TYPE=$(dialog --backtitle "CVP Initial Setup" \
           --title "[ Network Configuration ]" \
           --menu "\nSelect network configuration:" \
           12 50 2 \
           "dhcp" "Automatic (DHCP)" \
           "static" "Manual (Static IP)" \
           3>&1 1>&2 2>&3) || return 1

    if [ "$NET_TYPE" = "static" ]; then
        IP_ADDR=$(dialog --inputbox "IP Address:" 8 45 3>&1 1>&2 2>&3) || return 1
        NETMASK=$(dialog --inputbox "Netmask:" 8 45 "255.255.255.0" 3>&1 1>&2 2>&3) || return 1
        GATEWAY=$(dialog --inputbox "Gateway:" 8 45 3>&1 1>&2 2>&3) || return 1
        DNS=$(dialog --inputbox "DNS:" 8 45 "8.8.8.8" 3>&1 1>&2 2>&3) || return 1
    fi
    return 0
}

apply_settings() {
    (
        echo "10"; echo "XXX"; echo "Creating admin user..."; echo "XXX"
        useradd -m -s /bin/bash -G sudo,libvirt,docker "$ADMIN_USER" 2>/dev/null || true
        echo "$ADMIN_USER:$ADMIN_PASS" | chpasswd
        echo "root:$ADMIN_PASS" | chpasswd
        echo "$ADMIN_USER ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/cvp-admin

        echo "30"; echo "XXX"; echo "Setting hostname..."; echo "XXX"
        hostnamectl set-hostname "$HOSTNAME"
        echo "127.0.1.1 $HOSTNAME" >> /etc/hosts

        echo "50"; echo "XXX"; echo "Configuring network..."; echo "XXX"
        IFACE=$(ip route | grep default | awk '{print $5}' | head -1)
        [ -z "$IFACE" ] && IFACE="eth0"

        if [ "$NET_TYPE" = "dhcp" ]; then
            cat > /etc/network/interfaces << NET
auto lo
iface lo inet loopback

auto $IFACE
iface $IFACE inet dhcp
NET
        else
            cat > /etc/network/interfaces << NET
auto lo
iface lo inet loopback

auto $IFACE
iface $IFACE inet static
    address $IP_ADDR
    netmask $NETMASK
    gateway $GATEWAY
    dns-nameservers $DNS
NET
        fi

        echo "70"; echo "XXX"; echo "Enabling services..."; echo "XXX"
        systemctl enable cvp-dcui.service
        systemctl mask getty@tty1.service

        echo "90"; echo "XXX"; echo "Finalizing..."; echo "XXX"
        # Mark setup as complete
        touch /etc/cvp/.setup-complete
        systemctl disable cvp-firstboot.service

        echo "100"; echo "XXX"; echo "Done!"; echo "XXX"
        sleep 1
    ) | dialog --backtitle "CVP Initial Setup" \
               --title "[ Applying Settings ]" \
               --gauge "Please wait..." 8 50 0
}

show_complete() {
    local ip=$(ip -4 addr show | grep -oP '(?<=inet\s)\d+(\.\d+){3}' | grep -v '127.0.0.1' | head -1)
    dialog --backtitle "CVP Initial Setup" \
           --title "[ Setup Complete ]" \
           --msgbox "\n\
   Setup Complete!\n\n\
   Your CVP system is ready.\n\n\
   Login:     $ADMIN_USER\n\
   Cockpit:   https://${ip:-<ip>}:9090\n\
   SSH:       ssh $ADMIN_USER@${ip:-<ip>}\n\n\
   The system will now restart.\n\n\
   Press ENTER to reboot." 18 50
}

main() {
    # Check if already configured
    [ -f /etc/cvp/.setup-complete ] && exit 0

    show_welcome
    get_admin_user || exit 1
    get_hostname || exit 1
    get_network || exit 1
    apply_settings
    show_complete

    reboot
}

main "$@"
SETUP
chmod +x "$WORK_DIR/iso-extract/cvp/cvp-setup.sh"

# Create first-boot service
cat > "$WORK_DIR/iso-extract/cvp/cvp-firstboot.service" << 'SERVICE'
[Unit]
Description=CVP First Boot Setup
After=multi-user.target
ConditionPathExists=!/etc/cvp/.setup-complete

[Service]
Type=oneshot
ExecStart=/opt/cvp/cvp-setup.sh
StandardInput=tty
StandardOutput=tty
TTYPath=/dev/tty1
TTYReset=yes
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
SERVICE

echo -e "${GREEN}[7/8]${NC} Configuring boot menu..."

# ISOLINUX config
cat > "$WORK_DIR/iso-extract/isolinux/isolinux.cfg" << 'EOF'
DEFAULT vesamenu.c32
TIMEOUT 50
PROMPT 0

MENU TITLE CVP - Comprint Virtualizer Platform
MENU BACKGROUND #000000
MENU COLOR border       30;44   #40ffffff #00000000 std
MENU COLOR title        1;33;40 #ffff9900 #00000000 std
MENU COLOR sel          7;37;40 #ffffffff #ff000000 all
MENU COLOR unsel        37;40   #ffffffff #00000000 std

LABEL cvp
    MENU LABEL ^Install CVP - Comprint Virtualizer Platform
    MENU DEFAULT
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz auto=true priority=critical preseed/file=/cdrom/preseed/cvp.cfg quiet ---

LABEL cvp-expert
    MENU LABEL ^Expert Install (Manual)
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz priority=low ---
EOF

# GRUB config for UEFI
mkdir -p "$WORK_DIR/iso-extract/boot/grub"
cat > "$WORK_DIR/iso-extract/boot/grub/grub.cfg" << 'EOF'
set timeout=5
set default=0

menuentry "Install CVP - Comprint Virtualizer Platform" {
    linux /install.amd/vmlinuz auto=true priority=critical preseed/file=/cdrom/preseed/cvp.cfg quiet ---
    initrd /install.amd/initrd.gz
}

menuentry "Expert Install (Manual)" {
    linux /install.amd/vmlinuz priority=low ---
    initrd /install.amd/initrd.gz
}
EOF

echo -e "${GREEN}[8/8]${NC} Building ISO..."
cd "$WORK_DIR/iso-extract"

xorriso -as mkisofs \
    -r -V "CVP_${CVP_VERSION}" \
    -o "$OUTPUT_DIR/$ISO_NAME" \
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
    . 2>/dev/null || {
    # Fallback without EFI
    xorriso -as mkisofs \
        -r -V "CVP_${CVP_VERSION}" \
        -o "$OUTPUT_DIR/$ISO_NAME" \
        -J -joliet-long \
        -isohybrid-mbr /usr/lib/ISOLINUX/isohdpfx.bin \
        -b isolinux/isolinux.bin \
        -c isolinux/boot.cat \
        -no-emul-boot \
        -boot-load-size 4 \
        -boot-info-table \
        .
}

# Checksums
cd "$OUTPUT_DIR"
sha256sum "$ISO_NAME" > "$ISO_NAME.sha256"

# Cleanup
rm -rf "$WORK_DIR"

ISO_SIZE=$(du -h "$OUTPUT_DIR/$ISO_NAME" | cut -f1)
echo ""
echo -e "${CYAN}════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}Build Complete!${NC}"
echo -e "${CYAN}════════════════════════════════════════════════════════════════${NC}"
echo ""
echo -e "  ISO:    ${YELLOW}$OUTPUT_DIR/$ISO_NAME${NC}"
echo -e "  Size:   ${YELLOW}$ISO_SIZE${NC}"
echo ""
echo -e "  Installation Flow:"
echo -e "    1. Boot ISO -> Automated Debian install"
echo -e "    2. First boot -> Setup wizard (username, password, network)"
echo -e "    3. Reboot -> DCUI console ready"
echo ""
