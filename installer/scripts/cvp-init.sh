#!/bin/bash
#
# CVP Init Script
# Launches the CVP installer from initramfs
#

export PATH=/sbin:/bin:/usr/sbin:/usr/bin

# Mount essential filesystems
mount -t proc proc /proc
mount -t sysfs sys /sys
mount -t devtmpfs dev /dev
mkdir -p /dev/pts
mount -t devpts devpts /dev/pts

# Set up console
exec 0</dev/console
exec 1>/dev/console
exec 2>/dev/console

# Clear screen
clear

echo "Starting CVP Installer..."

# Find and mount the CDROM
mkdir -p /cdrom
for dev in /dev/sr0 /dev/cdrom /dev/scd0; do
    if [ -b "$dev" ]; then
        mount -t iso9660 -o ro "$dev" /cdrom 2>/dev/null && break
    fi
done

# Also try USB devices
if [ ! -f /cdrom/cvp/cvp-installer.sh ]; then
    for dev in /dev/sd[a-z] /dev/sd[a-z][0-9]; do
        if [ -b "$dev" ]; then
            mount -o ro "$dev" /cdrom 2>/dev/null
            if [ -f /cdrom/cvp/cvp-installer.sh ]; then
                break
            fi
            umount /cdrom 2>/dev/null
        fi
    done
fi

# Check if installer exists
if [ ! -f /cdrom/cvp/cvp-installer.sh ]; then
    echo "ERROR: Cannot find CVP installer on boot media!"
    echo "Press any key to drop to shell..."
    read -n 1
    exec /bin/bash
fi

# Launch the CVP installer
chmod +x /cdrom/cvp/cvp-installer.sh
exec /cdrom/cvp/cvp-installer.sh
