#!/bin/bash
#
# CVP ESXi-Style TUI Installer
# Comprint Virtualizer Platform
#
# This installer provides an ESXi-like installation experience
#

set -e

# Colors and UI settings
export DIALOGRC=/tmp/cvp-dialogrc
export TERM=linux
export NCURSES_NO_UTF8_ACS=1

# Installation variables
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
TIMEZONE="UTC"

# Create ESXi-style dialog theme (yellow on gray)
create_dialog_theme() {
    cat > "$DIALOGRC" << 'EOF'
# CVP ESXi-Style Theme
use_shadow = OFF
use_colors = ON

screen_color = (WHITE,BLACK,OFF)
shadow_color = (BLACK,BLACK,ON)
dialog_color = (BLACK,WHITE,OFF)
title_color = (YELLOW,WHITE,ON)
border_color = (WHITE,WHITE,ON)
button_active_color = (WHITE,BLUE,ON)
button_inactive_color = (BLACK,WHITE,OFF)
button_key_active_color = (WHITE,BLUE,ON)
button_key_inactive_color = (RED,WHITE,OFF)
button_label_active_color = (YELLOW,BLUE,ON)
button_label_inactive_color = (BLACK,WHITE,ON)
inputbox_color = (BLACK,WHITE,OFF)
inputbox_border_color = (BLACK,WHITE,OFF)
searchbox_color = (BLACK,WHITE,OFF)
searchbox_title_color = (YELLOW,WHITE,ON)
searchbox_border_color = (WHITE,WHITE,ON)
position_indicator_color = (YELLOW,WHITE,ON)
menubox_color = (BLACK,WHITE,OFF)
menubox_border_color = (WHITE,WHITE,ON)
item_color = (BLACK,WHITE,OFF)
item_selected_color = (WHITE,BLUE,ON)
tag_color = (YELLOW,WHITE,ON)
tag_selected_color = (YELLOW,BLUE,ON)
tag_key_color = (RED,WHITE,OFF)
tag_key_selected_color = (RED,BLUE,ON)
check_color = (BLACK,WHITE,OFF)
check_selected_color = (WHITE,BLUE,ON)
uarrow_color = (GREEN,WHITE,ON)
darrow_color = (GREEN,WHITE,ON)
itemhelp_color = (WHITE,BLACK,OFF)
form_active_text_color = (WHITE,BLUE,ON)
form_text_color = (BLACK,WHITE,ON)
form_item_readonly_color = (CYAN,WHITE,ON)
gauge_color = (YELLOW,BLUE,ON)
EOF
}

# Clear screen with CVP branding
clear_screen() {
    clear
    echo -e "\033[44;37m"
    printf '%*s\n' "${COLUMNS:-$(tput cols)}" '' | tr ' ' ' '
    echo -e "\033[0m"
}

# Show welcome screen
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
   Welcome to the CVP Installation Wizard.\n\
\n\
   This installer will guide you through the process of\n\
   installing CVP on your server.\n\
\n\
   Press ENTER to continue or ESC to cancel.\n" 22 60

    return $?
}

# Show EULA
show_eula() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ End User License Agreement ]" \
           --yes-label "Accept" \
           --no-label "Decline" \
           --yesno "\n\
COMPRINT VIRTUALIZER PLATFORM (CVP)\n\
END USER LICENSE AGREEMENT\n\
\n\
Version 1.0.0\n\
\n\
BY INSTALLING THIS SOFTWARE, YOU AGREE TO THE FOLLOWING:\n\
\n\
1. LICENSE GRANT\n\
   Comprint grants you a non-exclusive license to use CVP\n\
   for virtualization and cloud computing purposes.\n\
\n\
2. RESTRICTIONS\n\
   You may not reverse engineer, decompile, or disassemble\n\
   the software except as permitted by law.\n\
\n\
3. DISCLAIMER\n\
   THE SOFTWARE IS PROVIDED \"AS IS\" WITHOUT WARRANTY.\n\
\n\
4. LIMITATION OF LIABILITY\n\
   Comprint shall not be liable for any damages arising\n\
   from the use of this software.\n\
\n\
Do you accept the terms of this license agreement?\n" 28 65

    return $?
}

# Detect available disks
detect_disks() {
    # Get list of disks (excluding loop, ram, etc.)
    lsblk -d -p -n -o NAME,SIZE,MODEL,TYPE 2>/dev/null | \
        grep -E "disk$" | \
        awk '{printf "%s \"%s %s\" ", $1, $2, $3}'
}

# Show disk selection
show_disk_selection() {
    local disks=$(detect_disks)

    if [ -z "$disks" ]; then
        dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Error ]" \
               --msgbox "\nNo suitable disks found for installation.\n\nPlease ensure you have a disk connected." 10 50
        return 1
    fi

    INSTALL_DISK=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Select Installation Disk ]" \
           --menu "\nSelect the disk where CVP will be installed.\n\n*** WARNING: ALL DATA ON THE SELECTED DISK WILL BE ERASED ***\n" \
           20 70 6 \
           $disks \
           3>&1 1>&2 2>&3)

    return $?
}

# Show disk confirmation
confirm_disk() {
    local disk_info=$(lsblk -d -n -o NAME,SIZE,MODEL "$INSTALL_DISK" 2>/dev/null)

    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Confirm Disk Selection ]" \
           --yes-label "Continue" \
           --no-label "Go Back" \
           --yesno "\n\
You have selected the following disk for installation:\n\n\
   Disk: $INSTALL_DISK\n\
   Info: $disk_info\n\n\
*** WARNING ***\n\
All data on this disk will be permanently erased!\n\n\
Are you sure you want to continue?" 16 60

    return $?
}

# Get admin credentials
get_credentials() {
    # Get username
    ADMIN_USER=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Create Administrator Account ]" \
           --inputbox "\nEnter the administrator username:\n\n(This will be used for system login and CVP management)" \
           12 60 "admin" \
           3>&1 1>&2 2>&3)

    [ $? -ne 0 ] && return 1

    # Get password
    while true; do
        ADMIN_PASSWORD=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Create Administrator Account ]" \
               --insecure \
               --passwordbox "\nEnter password for '$ADMIN_USER':\n\n(Minimum 8 characters)" \
               12 60 \
               3>&1 1>&2 2>&3)

        [ $? -ne 0 ] && return 1

        if [ ${#ADMIN_PASSWORD} -lt 8 ]; then
            dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
                   --title "[ Error ]" \
                   --msgbox "\nPassword must be at least 8 characters long." 8 50
            continue
        fi

        # Confirm password
        local confirm_pass=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Create Administrator Account ]" \
               --insecure \
               --passwordbox "\nConfirm password for '$ADMIN_USER':" \
               10 60 \
               3>&1 1>&2 2>&3)

        [ $? -ne 0 ] && return 1

        if [ "$ADMIN_PASSWORD" != "$confirm_pass" ]; then
            dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
                   --title "[ Error ]" \
                   --msgbox "\nPasswords do not match. Please try again." 8 50
            continue
        fi

        break
    done

    # Also set root password
    ROOT_PASSWORD="$ADMIN_PASSWORD"

    return 0
}

# Get hostname
get_hostname() {
    HOSTNAME=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ System Hostname ]" \
           --inputbox "\nEnter the hostname for this CVP server:" \
           10 60 "$HOSTNAME" \
           3>&1 1>&2 2>&3)

    return $?
}

# Get network configuration
get_network_config() {
    IP_CONFIG=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Network Configuration ]" \
           --menu "\nSelect network configuration method:" \
           14 60 4 \
           "dhcp" "Obtain IP address automatically (DHCP)" \
           "static" "Configure static IP address" \
           3>&1 1>&2 2>&3)

    [ $? -ne 0 ] && return 1

    if [ "$IP_CONFIG" = "static" ]; then
        # Get static IP settings
        IP_ADDRESS=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter IP address (e.g., 192.168.1.100):" \
               10 60 \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1

        NETMASK=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter subnet mask (e.g., 255.255.255.0):" \
               10 60 "255.255.255.0" \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1

        GATEWAY=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter default gateway (e.g., 192.168.1.1):" \
               10 60 \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1

        DNS=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter DNS server (e.g., 8.8.8.8):" \
               10 60 "8.8.8.8" \
               3>&1 1>&2 2>&3)
        [ $? -ne 0 ] && return 1
    fi

    return 0
}

# Show installation summary
show_summary() {
    local net_info="DHCP (automatic)"
    if [ "$IP_CONFIG" = "static" ]; then
        net_info="Static: $IP_ADDRESS"
    fi

    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Installation Summary ]" \
           --yes-label "Install" \
           --no-label "Go Back" \
           --yesno "\n\
Please review the installation settings:\n\n\
   Installation Disk:  $INSTALL_DISK\n\
   Hostname:           $HOSTNAME\n\
   Admin User:         $ADMIN_USER\n\
   Network:            $net_info\n\
   Timezone:           $TIMEZONE\n\n\
Press ENTER to begin installation or ESC to go back.\n" 18 60

    return $?
}

# Perform the actual installation
perform_installation() {
    local progress=0

    (
        echo "XXX"
        echo $progress
        echo "Preparing installation environment..."
        echo "XXX"
        sleep 1

        # Partition the disk
        progress=5
        echo "XXX"
        echo $progress
        echo "Partitioning disk $INSTALL_DISK..."
        echo "XXX"

        # Create partitions: EFI (512MB), Boot (1GB), LVM (rest)
        parted -s "$INSTALL_DISK" mklabel gpt
        parted -s "$INSTALL_DISK" mkpart primary fat32 1MiB 513MiB
        parted -s "$INSTALL_DISK" set 1 esp on
        parted -s "$INSTALL_DISK" mkpart primary ext4 513MiB 1537MiB
        parted -s "$INSTALL_DISK" mkpart primary 1537MiB 100%
        parted -s "$INSTALL_DISK" set 3 lvm on
        sleep 1

        # Determine partition names
        if [[ "$INSTALL_DISK" == *"nvme"* ]]; then
            EFI_PART="${INSTALL_DISK}p1"
            BOOT_PART="${INSTALL_DISK}p2"
            LVM_PART="${INSTALL_DISK}p3"
        else
            EFI_PART="${INSTALL_DISK}1"
            BOOT_PART="${INSTALL_DISK}2"
            LVM_PART="${INSTALL_DISK}3"
        fi

        progress=10
        echo "XXX"
        echo $progress
        echo "Creating filesystems..."
        echo "XXX"

        # Format partitions
        mkfs.fat -F32 "$EFI_PART"
        mkfs.ext4 -F "$BOOT_PART"

        # Setup LVM
        pvcreate -ff -y "$LVM_PART"
        vgcreate cvp_vg "$LVM_PART"
        lvcreate -L 50G -n root cvp_vg
        lvcreate -L 8G -n swap cvp_vg
        lvcreate -l 100%FREE -n data cvp_vg

        mkfs.ext4 -F /dev/cvp_vg/root
        mkswap /dev/cvp_vg/swap
        mkfs.ext4 -F /dev/cvp_vg/data
        sleep 1

        progress=20
        echo "XXX"
        echo $progress
        echo "Mounting filesystems..."
        echo "XXX"

        # Mount filesystems
        mount /dev/cvp_vg/root /mnt
        mkdir -p /mnt/boot /mnt/boot/efi /mnt/var/lib/cvp
        mount "$BOOT_PART" /mnt/boot
        mount "$EFI_PART" /mnt/boot/efi
        mount /dev/cvp_vg/data /mnt/var/lib/cvp
        sleep 1

        progress=25
        echo "XXX"
        echo $progress
        echo "Installing base system (this may take a while)..."
        echo "XXX"

        # Install base system using debootstrap
        debootstrap --arch=amd64 trixie /mnt http://deb.debian.org/debian

        progress=50
        echo "XXX"
        echo $progress
        echo "Configuring system..."
        echo "XXX"

        # Generate fstab
        cat > /mnt/etc/fstab << FSTAB
# CVP Filesystem Table
/dev/cvp_vg/root    /               ext4    errors=remount-ro   0 1
/dev/cvp_vg/swap    none            swap    sw                  0 0
/dev/cvp_vg/data    /var/lib/cvp    ext4    defaults            0 2
UUID=$(blkid -s UUID -o value "$BOOT_PART")  /boot  ext4  defaults  0 2
UUID=$(blkid -s UUID -o value "$EFI_PART")   /boot/efi  vfat  umask=0077  0 1
FSTAB

        # Set hostname
        echo "$HOSTNAME" > /mnt/etc/hostname
        cat > /mnt/etc/hosts << HOSTS
127.0.0.1   localhost
127.0.1.1   $HOSTNAME

::1         localhost ip6-localhost ip6-loopback
ff02::1     ip6-allnodes
ff02::2     ip6-allrouters
HOSTS

        progress=55
        echo "XXX"
        echo $progress
        echo "Configuring network..."
        echo "XXX"

        # Configure network
        mkdir -p /mnt/etc/network
        if [ "$IP_CONFIG" = "dhcp" ]; then
            cat > /mnt/etc/network/interfaces << NETCFG
auto lo
iface lo inet loopback

auto eth0
iface eth0 inet dhcp
NETCFG
        else
            cat > /mnt/etc/network/interfaces << NETCFG
auto lo
iface lo inet loopback

auto eth0
iface eth0 inet static
    address $IP_ADDRESS
    netmask $NETMASK
    gateway $GATEWAY
    dns-nameservers $DNS
NETCFG
        fi
        sleep 1

        progress=60
        echo "XXX"
        echo $progress
        echo "Installing kernel and bootloader..."
        echo "XXX"

        # Chroot and install packages
        mount --bind /dev /mnt/dev
        mount --bind /dev/pts /mnt/dev/pts
        mount --bind /proc /mnt/proc
        mount --bind /sys /mnt/sys

        chroot /mnt /bin/bash << CHROOT
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y linux-image-amd64 linux-headers-amd64 grub-efi-amd64 \
    lvm2 sudo openssh-server dialog
CHROOT

        progress=75
        echo "XXX"
        echo $progress
        echo "Creating user accounts..."
        echo "XXX"

        # Create admin user and set passwords
        chroot /mnt /bin/bash << CHROOT
# Set root password
echo "root:$ROOT_PASSWORD" | chpasswd

# Create admin user
useradd -m -s /bin/bash -G sudo,adm "$ADMIN_USER"
echo "$ADMIN_USER:$ADMIN_PASSWORD" | chpasswd

# Allow sudo without password for admin
echo "$ADMIN_USER ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/cvp-admin
CHROOT
        sleep 1

        progress=80
        echo "XXX"
        echo $progress
        echo "Installing CVP packages..."
        echo "XXX"

        # Install virtualization packages
        chroot /mnt /bin/bash << CHROOT
export DEBIAN_FRONTEND=noninteractive
apt-get install -y qemu-kvm qemu-system-x86 libvirt-daemon-system \
    libvirt-clients virtinst docker.io containerd openvswitch-switch \
    bridge-utils cockpit cockpit-machines fail2ban curl wget git \
    htop tmux pciutils ethtool acpid
CHROOT

        progress=90
        echo "XXX"
        echo $progress
        echo "Installing bootloader..."
        echo "XXX"

        # Install GRUB
        chroot /mnt /bin/bash << CHROOT
grub-install --target=x86_64-efi --efi-directory=/boot/efi --bootloader-id=CVP
update-grub

# Enable services
systemctl enable libvirtd
systemctl enable docker
systemctl enable ssh
systemctl enable cockpit.socket
systemctl enable fail2ban
CHROOT

        progress=95
        echo "XXX"
        echo $progress
        echo "Installing DCUI console..."
        echo "XXX"

        # Copy DCUI script and service
        cp /cdrom/cvp/cvp-dcui.sh /mnt/usr/local/bin/cvp-dcui
        chmod +x /mnt/usr/local/bin/cvp-dcui
        cp /cdrom/cvp/cvp-dcui.service /mnt/etc/systemd/system/
        chroot /mnt systemctl enable cvp-dcui.service

        # Create CVP directories
        mkdir -p /mnt/etc/cvp /mnt/var/log/cvp /mnt/opt/cvp
        echo "CVP_VERSION=$CVP_VERSION" > /mnt/etc/cvp/version
        echo "INSTALL_DATE=$(date -Iseconds)" >> /mnt/etc/cvp/version

        progress=98
        echo "XXX"
        echo $progress
        echo "Finalizing installation..."
        echo "XXX"

        # Cleanup
        umount /mnt/sys
        umount /mnt/proc
        umount /mnt/dev/pts
        umount /mnt/dev

        sleep 2

        progress=100
        echo "XXX"
        echo $progress
        echo "Installation complete!"
        echo "XXX"
        sleep 1

    ) | dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
               --title "[ Installing CVP ]" \
               --gauge "\nPreparing installation..." 10 70 0

    return 0
}

# Show completion screen
show_completion() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Installer" \
           --title "[ Installation Complete ]" \
           --msgbox "\n\
   ╔═══════════════════════════════════════════╗\n\
   ║      CVP Installation Complete!           ║\n\
   ╚═══════════════════════════════════════════╝\n\n\
   The system will now reboot.\n\n\
   After reboot, you can:\n\n\
   • Log in as '$ADMIN_USER' with your password\n\
   • Access DCUI console on the local display\n\
   • Access Cockpit at https://<ip>:9090\n\
   • SSH to the server as '$ADMIN_USER'\n\n\
   Press ENTER to reboot..." 20 55

    return 0
}

# Main installation flow
main() {
    # Check if running as root
    if [ "$(id -u)" -ne 0 ]; then
        echo "This installer must be run as root"
        exit 1
    fi

    # Create dialog theme
    create_dialog_theme

    # Welcome screen
    if ! show_welcome; then
        clear
        echo "Installation cancelled."
        exit 0
    fi

    # EULA
    if ! show_eula; then
        clear
        echo "License agreement declined. Installation cancelled."
        exit 0
    fi

    # Disk selection
    while true; do
        if ! show_disk_selection; then
            clear
            echo "Installation cancelled."
            exit 0
        fi

        if confirm_disk; then
            break
        fi
    done

    # Get credentials
    if ! get_credentials; then
        clear
        echo "Installation cancelled."
        exit 0
    fi

    # Get hostname
    if ! get_hostname; then
        clear
        echo "Installation cancelled."
        exit 0
    fi

    # Get network config
    if ! get_network_config; then
        clear
        echo "Installation cancelled."
        exit 0
    fi

    # Show summary and confirm
    if ! show_summary; then
        # Go back - restart from disk selection
        main
        return
    fi

    # Perform installation
    perform_installation

    # Show completion
    show_completion

    # Unmount and reboot
    umount -R /mnt 2>/dev/null || true

    clear
    echo "Rebooting system..."
    sleep 2
    reboot
}

# Run main
main "$@"
