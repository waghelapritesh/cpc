#!/bin/bash
#
# CVP Quick ISO Build Script
# Simplified build for development and testing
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
echo "║                CVP Quick ISO Builder                          ║"
echo "║                    Version $CVP_VERSION                              ║"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo -e "${NC}"

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo -e "${RED}Error: This script must be run as root${NC}"
    echo "Usage: sudo $0"
    exit 1
fi

# Check OS
if [ ! -f /etc/debian_version ]; then
    echo -e "${RED}Error: This script requires Debian/Ubuntu${NC}"
    exit 1
fi

# Configuration
DEBIAN_ISO_URL="https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/debian-13.3.0-amd64-netinst.iso"
WORK_DIR="/tmp/cvp-build-$$"
OUTPUT_DIR="${SCRIPT_DIR}/output"
ISO_NAME="CVP-${CVP_VERSION}-${BUILD_DATE}.iso"

echo -e "${GREEN}[1/8]${NC} Installing build dependencies..."
apt-get update -qq
apt-get install -y -qq \
    xorriso \
    isolinux \
    syslinux-common \
    syslinux-efi \
    wget \
    curl \
    genisoimage \
    squashfs-tools \
    rsync \
    cpio \
    gzip \
    dosfstools \
    mtools \
    grub-efi-amd64-bin \
    grub-pc-bin \
    p7zip-full

echo -e "${GREEN}[2/8]${NC} Creating work directories..."
mkdir -p "$WORK_DIR"/{download,iso-extract,iso-mount}
mkdir -p "$OUTPUT_DIR"

echo -e "${GREEN}[3/8]${NC} Downloading Debian ISO (if not cached)..."
CACHED_ISO="/var/cache/cvp/debian-netinst.iso"
mkdir -p /var/cache/cvp

if [ -f "$CACHED_ISO" ] && [ "$(stat -c%s "$CACHED_ISO" 2>/dev/null)" -gt 700000000 ]; then
    echo "Using cached ISO..."
    cp "$CACHED_ISO" "$WORK_DIR/download/debian.iso"
else
    echo "Downloading Debian 13 netinst ISO..."
    rm -f "$CACHED_ISO" 2>/dev/null
    wget --continue --tries=3 --timeout=60 --progress=bar:force -O "$WORK_DIR/download/debian.iso" "$DEBIAN_ISO_URL"
    cp "$WORK_DIR/download/debian.iso" "$CACHED_ISO"
fi

echo -e "${GREEN}[4/8]${NC} Extracting ISO..."
# Use 7z or bsdtar for extraction (works in WSL where mount -o loop fails)
if command -v 7z &> /dev/null; then
    7z x -o"$WORK_DIR/iso-extract" "$WORK_DIR/download/debian.iso" -y > /dev/null
elif command -v bsdtar &> /dev/null; then
    bsdtar -xf "$WORK_DIR/download/debian.iso" -C "$WORK_DIR/iso-extract"
else
    # Fallback to mount (native Linux only)
    mount -o loop "$WORK_DIR/download/debian.iso" "$WORK_DIR/iso-mount"
    rsync -a "$WORK_DIR/iso-mount/" "$WORK_DIR/iso-extract/"
    umount "$WORK_DIR/iso-mount"
fi
chmod -R u+w "$WORK_DIR/iso-extract"

echo -e "${GREEN}[5/8]${NC} Applying CVP branding..."

# Create ISOLINUX config
cat > "$WORK_DIR/iso-extract/isolinux/isolinux.cfg" << 'EOF'
# CVP Boot Configuration
DEFAULT vesamenu.c32
TIMEOUT 50
PROMPT 0

MENU TITLE CVP - Comprint Virtualizer Platform
MENU BACKGROUND splash.png
MENU COLOR border       30;44   #40ffffff #a0000000 std
MENU COLOR title        1;36;44 #9033ccff #a0000000 std
MENU COLOR sel          7;37;40 #e0ffffff #20ffffff all
MENU COLOR unsel        37;44   #50ffffff #a0000000 std
MENU COLOR help         37;40   #c0ffffff #a0000000 std
MENU COLOR timeout_msg  37;40   #80ffffff #00000000 std
MENU COLOR timeout      1;37;40 #c0ffffff #00000000 std

LABEL cvp
    MENU LABEL ^Install CVP - Comprint Virtualizer Platform
    MENU DEFAULT
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz auto=true priority=critical preseed/file=/cdrom/preseed/cvp.cfg quiet ---

LABEL cvp-expert
    MENU LABEL ^Expert Install (Advanced)
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz priority=low ---

LABEL cvp-rescue
    MENU LABEL ^Rescue Mode
    KERNEL /install.amd/vmlinuz
    APPEND initrd=/install.amd/initrd.gz rescue/enable=true ---

MENU SEPARATOR

LABEL memtest
    MENU LABEL ^Memory Test
    LINUX /install.amd/mt86plus
EOF

# Create GRUB config for UEFI
mkdir -p "$WORK_DIR/iso-extract/boot/grub"
cat > "$WORK_DIR/iso-extract/boot/grub/grub.cfg" << 'EOF'
set timeout=5
set default=0

if loadfont /boot/grub/fonts/unicode.pf2 ; then
    set gfxmode=auto
    insmod all_video
    insmod gfxterm
    terminal_output gfxterm
fi

set menu_color_normal=white/black
set menu_color_highlight=black/light-cyan

menuentry "Install CVP - Comprint Virtualizer Platform" {
    linux /install.amd/vmlinuz auto=true priority=critical preseed/file=/cdrom/preseed/cvp.cfg quiet ---
    initrd /install.amd/initrd.gz
}

menuentry "Expert Install (Advanced)" {
    linux /install.amd/vmlinuz priority=low ---
    initrd /install.amd/initrd.gz
}

menuentry "Rescue Mode" {
    linux /install.amd/vmlinuz rescue/enable=true ---
    initrd /install.amd/initrd.gz
}
EOF

echo -e "${GREEN}[6/8]${NC} Adding preseed configuration..."
mkdir -p "$WORK_DIR/iso-extract/preseed"
cp "$SCRIPT_DIR/preseed/cvp-preseed.cfg" "$WORK_DIR/iso-extract/preseed/cvp.cfg"

echo -e "${GREEN}[7/8]${NC} Adding CVP scripts..."
mkdir -p "$WORK_DIR/iso-extract/cvp"
cp -r "$SCRIPT_DIR/scripts/"* "$WORK_DIR/iso-extract/cvp/" 2>/dev/null || true

# Create version file
cat > "$WORK_DIR/iso-extract/cvp/VERSION" << EOF
CVP_VERSION=$CVP_VERSION
BUILD_DATE=$BUILD_DATE
BASE_OS=Debian 12 (Bookworm)
EOF

echo -e "${GREEN}[8/8]${NC} Building ISO..."
cd "$WORK_DIR/iso-extract"

# Update checksums
find . -type f -exec md5sum {} \; > md5sum.txt 2>/dev/null || true

# Build ISO with both BIOS and UEFI support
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
    # Fallback without EFI if efi.img doesn't exist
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

# Generate checksums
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
echo -e "  SHA256:     ${YELLOW}$OUTPUT_DIR/$ISO_NAME.sha256${NC}"
echo ""
echo -e "  To write to USB:  ${BLUE}dd if=$OUTPUT_DIR/$ISO_NAME of=/dev/sdX bs=4M status=progress${NC}"
echo ""
