#!/bin/bash
#
# CVP Live Installer ISO Builder
# Creates an ESXi-style installer that boots into a custom TUI
#

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CVP_VERSION="1.0.0"
BUILD_DATE=$(date +%Y%m%d-%H%M%S)

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'

echo -e "${CYAN}"
echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║          CVP Live Installer ISO Builder                       ║"
echo "║                    Version $CVP_VERSION                              ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo -e "${NC}"

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo -e "${RED}Error: This script must be run as root${NC}"
    exit 1
fi

# Configuration
WORK_DIR="/tmp/cvp-live-build-$$"
OUTPUT_DIR="${SCRIPT_DIR}/output"
ISO_NAME="CVP-${CVP_VERSION}-${BUILD_DATE}.iso"
LIVE_DIR="$WORK_DIR/live"
ISO_DIR="$WORK_DIR/iso"

echo -e "${GREEN}[1/10]${NC} Installing build dependencies..."
apt-get update -qq
apt-get install -y -qq \
    debootstrap \
    squashfs-tools \
    xorriso \
    isolinux \
    syslinux-common \
    syslinux-efi \
    grub-efi-amd64-bin \
    grub-pc-bin \
    mtools \
    dosfstools \
    dialog

echo -e "${GREEN}[2/10]${NC} Creating work directories..."
rm -rf "$WORK_DIR"
mkdir -p "$LIVE_DIR" "$ISO_DIR"/{boot/grub,isolinux,live,cvp,EFI/boot}
mkdir -p "$OUTPUT_DIR"

echo -e "${GREEN}[3/10]${NC} Building live filesystem with debootstrap..."
debootstrap --arch=amd64 --variant=minbase --include=\
linux-image-amd64,\
live-boot,\
systemd,\
systemd-sysv,\
dialog,\
parted,\
lvm2,\
debootstrap,\
e2fsprogs,\
dosfstools,\
grub-efi-amd64,\
grub-pc-bin,\
efibootmgr,\
pciutils,\
usbutils,\
iproute2,\
iputils-ping,\
ifupdown,\
net-tools,\
wget,\
curl,\
ca-certificates,\
openssh-client,\
locales,\
console-setup,\
kbd \
    trixie "$LIVE_DIR" http://deb.debian.org/debian

echo -e "${GREEN}[4/10]${NC} Configuring live system..."

# Set hostname
echo "cvp-installer" > "$LIVE_DIR/etc/hostname"

# Configure locales
chroot "$LIVE_DIR" /bin/bash -c "echo 'en_US.UTF-8 UTF-8' > /etc/locale.gen && locale-gen"

# Set root password for live session (installer access)
chroot "$LIVE_DIR" /bin/bash -c "echo 'root:cvp' | chpasswd"

# Create CVP directory structure
mkdir -p "$LIVE_DIR/opt/cvp"
mkdir -p "$LIVE_DIR/etc/cvp"
echo "CVP_VERSION=$CVP_VERSION" > "$LIVE_DIR/etc/cvp/version"

echo -e "${GREEN}[5/10]${NC} Installing CVP installer scripts..."

# Copy installer script
cp "$SCRIPT_DIR/scripts/cvp-installer.sh" "$LIVE_DIR/opt/cvp/"
chmod +x "$LIVE_DIR/opt/cvp/cvp-installer.sh"

# Copy DCUI script and service
cp "$SCRIPT_DIR/scripts/cvp-dcui.sh" "$LIVE_DIR/opt/cvp/"
chmod +x "$LIVE_DIR/opt/cvp/cvp-dcui.sh"
cp "$SCRIPT_DIR/scripts/cvp-dcui.service" "$LIVE_DIR/opt/cvp/"

# Create auto-start for installer
cat > "$LIVE_DIR/etc/systemd/system/cvp-installer.service" << 'EOF'
[Unit]
Description=CVP Installer
After=multi-user.target
ConditionPathExists=!/opt/cvp/.installed

[Service]
Type=oneshot
ExecStart=/opt/cvp/cvp-installer.sh
StandardInput=tty
StandardOutput=tty
TTYPath=/dev/tty1
TTYReset=yes
TTYVHangup=yes

[Install]
WantedBy=multi-user.target
EOF

# Enable installer service
chroot "$LIVE_DIR" systemctl enable cvp-installer.service

# Disable getty on tty1 (installer will use it)
chroot "$LIVE_DIR" systemctl mask getty@tty1.service

# Create installer wrapper that mounts cdrom
cat > "$LIVE_DIR/opt/cvp/cvp-installer.sh" << 'INSTALLER'
#!/bin/bash
#
# CVP ESXi-Style TUI Installer
# Comprint Virtualizer Platform
#

set -e

export DIALOGRC=/tmp/cvp-dialogrc
export TERM=linux
export NCURSES_NO_UTF8_ACS=1

CVP_VERSION="1.0.0"
INSTALL_DISK=""
ROOT_PASSWORD=""
ADMIN_USER=""
ADMIN_PASSWORD=""
HOSTNAME="cvp-host"
IP_CONFIG="dhcp"
IP_ADDRESS=""
NETMASK=""
GATEWAY=""
DNS=""

# Create ESXi-style dialog theme (yellow/gray)
create_dialog_theme() {
    cat > "$DIALOGRC" << 'EOF'
use_shadow = OFF
use_colors = ON
screen_color = (WHITE,BLACK,OFF)
dialog_color = (BLACK,WHITE,OFF)
title_color = (YELLOW,WHITE,ON)
border_color = (WHITE,WHITE,ON)
button_active_color = (WHITE,BLUE,ON)
button_inactive_color = (BLACK,WHITE,OFF)
button_key_active_color = (WHITE,BLUE,ON)
button_label_active_color = (YELLOW,BLUE,ON)
button_label_inactive_color = (BLACK,WHITE,ON)
inputbox_color = (BLACK,WHITE,OFF)
menubox_color = (BLACK,WHITE,OFF)
menubox_border_color = (WHITE,WHITE,ON)
item_color = (BLACK,WHITE,OFF)
item_selected_color = (WHITE,BLUE,ON)
tag_color = (YELLOW,WHITE,ON)
tag_selected_color = (YELLOW,BLUE,ON)
gauge_color = (YELLOW,BLUE,ON)
EOF
}

show_welcome() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Welcome to CVP ]" \
           --yes-label "Continue" \
           --no-label "Cancel" \
           --yesno "\n\
    ██████╗██╗   ██╗██████╗ \n\
   ██╔════╝██║   ██║██╔══██╗\n\
   ██║     ██║   ██║██████╔╝\n\
   ██║     ╚██╗ ██╔╝██╔═══╝ \n\
   ╚██████╗ ╚████╔╝ ██║     \n\
    ╚═════╝  ╚═══╝  ╚═╝     \n\
\n\
   Comprint Virtualizer Platform v${CVP_VERSION}\n\
\n\
   Welcome to the CVP Installation Wizard.\n\n\
   This installer will guide you through installing\n\
   CVP on your server.\n\n\
   Press ENTER to continue or ESC to cancel." 22 60
    return $?
}

show_eula() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ End User License Agreement ]" \
           --yes-label "Accept" \
           --no-label "Decline" \
           --yesno "\n\
COMPRINT VIRTUALIZER PLATFORM (CVP)\n\
END USER LICENSE AGREEMENT\n\n\
BY INSTALLING THIS SOFTWARE, YOU AGREE TO:\n\n\
1. LICENSE GRANT\n\
   Non-exclusive license to use CVP for\n\
   virtualization and cloud computing.\n\n\
2. RESTRICTIONS\n\
   You may not reverse engineer or decompile.\n\n\
3. DISCLAIMER\n\
   SOFTWARE PROVIDED \"AS IS\" WITHOUT WARRANTY.\n\n\
Do you accept the license agreement?" 22 60
    return $?
}

detect_disks() {
    lsblk -d -p -n -o NAME,SIZE,MODEL,TYPE 2>/dev/null | \
        grep -E "disk$" | \
        while read name size model type; do
            # Skip small disks (< 10GB)
            local size_bytes=$(lsblk -b -d -n -o SIZE "$name" 2>/dev/null)
            if [ "$size_bytes" -gt 10000000000 ] 2>/dev/null; then
                echo "$name \"$size $model\" "
            fi
        done
}

show_disk_selection() {
    local disks=$(detect_disks)
    if [ -z "$disks" ]; then
        dialog --backtitle "CVP Installer" \
               --title "[ Error ]" \
               --msgbox "\nNo suitable disks found!\n\nMinimum 10GB required." 10 45
        return 1
    fi

    INSTALL_DISK=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Select Installation Disk ]" \
           --menu "\nSelect disk for CVP installation:\n\n*** ALL DATA WILL BE ERASED ***" \
           18 65 6 \
           $disks \
           3>&1 1>&2 2>&3)
    return $?
}

confirm_disk() {
    local disk_info=$(lsblk -d -n -o SIZE,MODEL "$INSTALL_DISK" 2>/dev/null)
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Confirm Disk ]" \
           --yes-label "Yes, Erase" \
           --no-label "Go Back" \
           --yesno "\nYou selected:\n\n  $INSTALL_DISK ($disk_info)\n\n*** ALL DATA WILL BE PERMANENTLY ERASED! ***\n\nContinue?" 14 55
    return $?
}

get_credentials() {
    ADMIN_USER=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Administrator Account ]" \
           --inputbox "\nEnter administrator username:" \
           10 50 "admin" \
           3>&1 1>&2 2>&3)
    [ $? -ne 0 ] && return 1

    while true; do
        ADMIN_PASSWORD=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Administrator Account ]" \
               --insecure \
               --passwordbox "\nEnter password for '$ADMIN_USER' (min 6 chars):" \
               10 55 \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1

        if [ ${#ADMIN_PASSWORD} -lt 6 ]; then
            dialog --msgbox "Password must be at least 6 characters!" 6 45
            continue
        fi

        local confirm=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Administrator Account ]" \
               --insecure \
               --passwordbox "\nConfirm password:" \
               10 55 \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1

        if [ "$ADMIN_PASSWORD" != "$confirm" ]; then
            dialog --msgbox "Passwords do not match!" 6 35
            continue
        fi
        break
    done
    ROOT_PASSWORD="$ADMIN_PASSWORD"
    return 0
}

get_hostname() {
    HOSTNAME=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ System Hostname ]" \
           --inputbox "\nEnter hostname for this server:" \
           10 50 "$HOSTNAME" \
           3>&1 1>&2 2>&3)
    return $?
}

get_network_config() {
    IP_CONFIG=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Network Configuration ]" \
           --menu "\nSelect network configuration:" \
           12 55 2 \
           "dhcp" "Automatic (DHCP)" \
           "static" "Manual (Static IP)" \
           3>&1 1>&2 2>&3)
    [ $? -ne 0 ] && return 1

    if [ "$IP_CONFIG" = "static" ]; then
        IP_ADDRESS=$(dialog --inputbox "IP Address:" 8 45 3>&1 1>&2 2>&3) || return 1
        NETMASK=$(dialog --inputbox "Netmask:" 8 45 "255.255.255.0" 3>&1 1>&2 2>&3) || return 1
        GATEWAY=$(dialog --inputbox "Gateway:" 8 45 3>&1 1>&2 2>&3) || return 1
        DNS=$(dialog --inputbox "DNS Server:" 8 45 "8.8.8.8" 3>&1 1>&2 2>&3) || return 1
    fi
    return 0
}

show_summary() {
    local net_info="DHCP"
    [ "$IP_CONFIG" = "static" ] && net_info="Static: $IP_ADDRESS"

    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Installation Summary ]" \
           --yes-label "Install" \
           --no-label "Go Back" \
           --yesno "\n\
Review installation settings:\n\n\
  Disk:      $INSTALL_DISK\n\
  Hostname:  $HOSTNAME\n\
  Admin:     $ADMIN_USER\n\
  Network:   $net_info\n\n\
Press ENTER to begin installation." 16 50
    return $?
}

perform_installation() {
    (
        echo "5"; echo "XXX"; echo "Partitioning disk..."; echo "XXX"

        # Wipe and partition disk
        wipefs -a "$INSTALL_DISK" >/dev/null 2>&1 || true
        parted -s "$INSTALL_DISK" mklabel gpt
        parted -s "$INSTALL_DISK" mkpart primary fat32 1MiB 513MiB
        parted -s "$INSTALL_DISK" set 1 esp on
        parted -s "$INSTALL_DISK" mkpart primary ext4 513MiB 1537MiB
        parted -s "$INSTALL_DISK" mkpart primary 1537MiB 100%
        parted -s "$INSTALL_DISK" set 3 lvm on
        sleep 1

        # Get partition names
        if [[ "$INSTALL_DISK" =~ nvme|mmcblk ]]; then
            EFI="${INSTALL_DISK}p1"; BOOT="${INSTALL_DISK}p2"; LVM="${INSTALL_DISK}p3"
        else
            EFI="${INSTALL_DISK}1"; BOOT="${INSTALL_DISK}2"; LVM="${INSTALL_DISK}3"
        fi

        echo "10"; echo "XXX"; echo "Creating filesystems..."; echo "XXX"
        mkfs.fat -F32 "$EFI"
        mkfs.ext4 -F "$BOOT"

        # LVM setup
        pvcreate -ff -y "$LVM"
        vgcreate cvp_vg "$LVM"
        lvcreate -L 40G -n root cvp_vg
        lvcreate -L 8G -n swap cvp_vg
        lvcreate -l 100%FREE -n data cvp_vg
        mkfs.ext4 -F /dev/cvp_vg/root
        mkswap /dev/cvp_vg/swap
        mkfs.ext4 -F /dev/cvp_vg/data
        sleep 1

        echo "15"; echo "XXX"; echo "Mounting filesystems..."; echo "XXX"
        mount /dev/cvp_vg/root /mnt
        mkdir -p /mnt/{boot,boot/efi,var/lib/cvp}
        mount "$BOOT" /mnt/boot
        mount "$EFI" /mnt/boot/efi
        mount /dev/cvp_vg/data /mnt/var/lib/cvp

        echo "20"; echo "XXX"; echo "Installing base system (please wait)..."; echo "XXX"
        debootstrap --arch=amd64 trixie /mnt http://deb.debian.org/debian

        echo "50"; echo "XXX"; echo "Configuring system..."; echo "XXX"

        # fstab
        cat > /mnt/etc/fstab << FSTAB
/dev/cvp_vg/root  /             ext4  errors=remount-ro  0 1
/dev/cvp_vg/swap  none          swap  sw                 0 0
/dev/cvp_vg/data  /var/lib/cvp  ext4  defaults           0 2
UUID=$(blkid -s UUID -o value "$BOOT")  /boot      ext4  defaults  0 2
UUID=$(blkid -s UUID -o value "$EFI")   /boot/efi  vfat  umask=0077  0 1
FSTAB

        # Hostname
        echo "$HOSTNAME" > /mnt/etc/hostname
        cat > /mnt/etc/hosts << HOSTS
127.0.0.1   localhost
127.0.1.1   $HOSTNAME
HOSTS

        echo "55"; echo "XXX"; echo "Configuring network..."; echo "XXX"
        mkdir -p /mnt/etc/network
        if [ "$IP_CONFIG" = "dhcp" ]; then
            cat > /mnt/etc/network/interfaces << NET
auto lo
iface lo inet loopback

auto eth0
iface eth0 inet dhcp
NET
        else
            cat > /mnt/etc/network/interfaces << NET
auto lo
iface lo inet loopback

auto eth0
iface eth0 inet static
    address $IP_ADDRESS
    netmask $NETMASK
    gateway $GATEWAY
    dns-nameservers $DNS
NET
        fi

        echo "60"; echo "XXX"; echo "Installing kernel and packages..."; echo "XXX"
        mount --bind /dev /mnt/dev
        mount --bind /dev/pts /mnt/dev/pts
        mount --bind /proc /mnt/proc
        mount --bind /sys /mnt/sys

        chroot /mnt /bin/bash << 'CHROOTCMD'
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y linux-image-amd64 linux-headers-amd64 grub-efi-amd64 \
    lvm2 sudo openssh-server dialog locales
echo "en_US.UTF-8 UTF-8" > /etc/locale.gen
locale-gen
CHROOTCMD

        echo "75"; echo "XXX"; echo "Creating user accounts..."; echo "XXX"
        chroot /mnt /bin/bash << USERCMD
echo "root:$ROOT_PASSWORD" | chpasswd
useradd -m -s /bin/bash -G sudo,adm "$ADMIN_USER"
echo "$ADMIN_USER:$ADMIN_PASSWORD" | chpasswd
echo "$ADMIN_USER ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/cvp-admin
USERCMD

        echo "80"; echo "XXX"; echo "Installing CVP components..."; echo "XXX"
        chroot /mnt /bin/bash << 'PKGCMD'
export DEBIAN_FRONTEND=noninteractive
apt-get install -y qemu-kvm qemu-system-x86 libvirt-daemon-system \
    libvirt-clients virtinst docker.io openvswitch-switch \
    bridge-utils cockpit cockpit-machines fail2ban \
    curl wget git htop tmux ethtool
PKGCMD

        echo "90"; echo "XXX"; echo "Installing bootloader..."; echo "XXX"
        chroot /mnt /bin/bash << 'GRUBCMD'
grub-install --target=x86_64-efi --efi-directory=/boot/efi --bootloader-id=CVP --recheck
update-grub
systemctl enable libvirtd docker ssh cockpit.socket fail2ban
GRUBCMD

        echo "95"; echo "XXX"; echo "Installing DCUI console..."; echo "XXX"
        # Install DCUI
        mkdir -p /mnt/usr/local/bin /mnt/etc/cvp
        cp /opt/cvp/cvp-dcui.sh /mnt/usr/local/bin/cvp-dcui
        chmod +x /mnt/usr/local/bin/cvp-dcui
        cp /opt/cvp/cvp-dcui.service /mnt/etc/systemd/system/
        chroot /mnt systemctl enable cvp-dcui.service
        chroot /mnt systemctl mask getty@tty1.service

        echo "CVP_VERSION=$CVP_VERSION" > /mnt/etc/cvp/version
        echo "INSTALL_DATE=$(date -Iseconds)" >> /mnt/etc/cvp/version

        echo "98"; echo "XXX"; echo "Finalizing..."; echo "XXX"
        umount /mnt/sys /mnt/proc /mnt/dev/pts /mnt/dev
        sleep 2

        echo "100"; echo "XXX"; echo "Installation complete!"; echo "XXX"
        sleep 1

    ) | dialog --backtitle "CVP - Installing" \
               --title "[ Installing CVP ]" \
               --gauge "Preparing..." 8 60 0
}

show_complete() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Installation Complete ]" \
           --msgbox "\n\
   Installation Complete!\n\n\
   The system will now reboot.\n\n\
   After reboot:\n\
   • DCUI console on local display\n\
   • Cockpit: https://<ip>:9090\n\
   • SSH: $ADMIN_USER@<ip>\n\n\
   Press ENTER to reboot." 17 50
}

main() {
    if [ "$(id -u)" -ne 0 ]; then
        echo "Must run as root"
        exit 1
    fi

    create_dialog_theme

    show_welcome || { clear; echo "Cancelled."; exit 0; }
    show_eula || { clear; echo "License declined."; exit 0; }

    while true; do
        show_disk_selection || { clear; exit 0; }
        confirm_disk && break
    done

    get_credentials || { clear; exit 0; }
    get_hostname || { clear; exit 0; }
    get_network_config || { clear; exit 0; }
    show_summary || { main; return; }

    perform_installation
    show_complete

    umount -R /mnt 2>/dev/null || true
    clear
    echo "Rebooting..."
    sleep 2
    reboot -f
}

main "$@"
INSTALLER

chmod +x "$LIVE_DIR/opt/cvp/cvp-installer.sh"

echo -e "${GREEN}[6/10]${NC} Copying kernel and initrd..."

# Copy kernel and initrd
cp "$LIVE_DIR/boot/vmlinuz-"* "$ISO_DIR/live/vmlinuz"
cp "$LIVE_DIR/boot/initrd.img-"* "$ISO_DIR/live/initrd"

echo -e "${GREEN}[7/10]${NC} Creating squashfs filesystem..."

# Create squashfs
mksquashfs "$LIVE_DIR" "$ISO_DIR/live/filesystem.squashfs" -comp xz -e boot

echo -e "${GREEN}[8/10]${NC} Creating boot configuration..."

# ISOLINUX config (BIOS)
cp /usr/lib/ISOLINUX/isolinux.bin "$ISO_DIR/isolinux/"
cp /usr/lib/syslinux/modules/bios/{ldlinux.c32,libutil.c32,libcom32.c32,vesamenu.c32} "$ISO_DIR/isolinux/"

cat > "$ISO_DIR/isolinux/isolinux.cfg" << 'EOF'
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
    MENU LABEL Install CVP - Comprint Virtualizer Platform
    MENU DEFAULT
    KERNEL /live/vmlinuz
    APPEND initrd=/live/initrd boot=live components quiet splash

LABEL cvp-text
    MENU LABEL Install CVP (Text Mode)
    KERNEL /live/vmlinuz
    APPEND initrd=/live/initrd boot=live components
EOF

# GRUB config (UEFI)
cat > "$ISO_DIR/boot/grub/grub.cfg" << 'EOF'
set timeout=5
set default=0

menuentry "Install CVP - Comprint Virtualizer Platform" {
    linux /live/vmlinuz boot=live components quiet splash
    initrd /live/initrd
}

menuentry "Install CVP (Text Mode)" {
    linux /live/vmlinuz boot=live components
    initrd /live/initrd
}
EOF

# Create EFI boot image
echo -e "${GREEN}[9/10]${NC} Creating EFI boot image..."

dd if=/dev/zero of="$ISO_DIR/boot/grub/efi.img" bs=1M count=10
mkfs.vfat "$ISO_DIR/boot/grub/efi.img"
mmd -i "$ISO_DIR/boot/grub/efi.img" ::/EFI ::/EFI/boot
grub-mkimage -O x86_64-efi -o /tmp/bootx64.efi -p /boot/grub \
    part_gpt part_msdos fat ext2 normal chain boot linux ls search search_fs_uuid search_fs_file iso9660
mcopy -i "$ISO_DIR/boot/grub/efi.img" /tmp/bootx64.efi ::/EFI/boot/
mcopy -i "$ISO_DIR/boot/grub/efi.img" "$ISO_DIR/boot/grub/grub.cfg" ::/EFI/boot/

echo -e "${GREEN}[10/10]${NC} Building ISO..."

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
    "$ISO_DIR"

# Checksums
cd "$OUTPUT_DIR"
sha256sum "$ISO_NAME" > "$ISO_NAME.sha256"
md5sum "$ISO_NAME" > "$ISO_NAME.md5"

# Cleanup
rm -rf "$WORK_DIR"

# Summary
ISO_SIZE=$(du -h "$OUTPUT_DIR/$ISO_NAME" | cut -f1)
echo ""
echo -e "${CYAN}════════════════════════════════════════════════════════════════${NC}"
echo -e "${GREEN}Build Complete!${NC}"
echo -e "${CYAN}════════════════════════════════════════════════════════════════${NC}"
echo ""
echo -e "  ISO File:   ${YELLOW}$OUTPUT_DIR/$ISO_NAME${NC}"
echo -e "  Size:       ${YELLOW}$ISO_SIZE${NC}"
echo ""
echo -e "  Features:"
echo -e "    • ESXi-style TUI installer"
echo -e "    • Interactive disk selection"
echo -e "    • Username/password setup"
echo -e "    • DCUI console after reboot"
echo ""
echo -e "  To write to USB: ${BLUE}dd if=$OUTPUT_DIR/$ISO_NAME of=/dev/sdX bs=4M status=progress${NC}"
echo ""
