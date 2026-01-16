# CVP - Comprint Virtualizer Platform Installer

Custom Debian-based ISO with ESXi-like installation experience for enterprise virtualization.

## Overview

CVP Installer creates a custom Debian 12 (Bookworm) ISO that provides:
- Simplified ESXi-like TUI installation wizard
- Pre-configured virtualization stack (KVM/QEMU)
- Container runtime (Docker)
- Distributed storage (Ceph)
- Advanced filesystem (ZFS)
- Software-defined networking (Open vSwitch)
- Web-based management interface

## Quick Start

### Building the ISO

```bash
# On a Debian/Ubuntu system
sudo ./quick-build.sh
```

The ISO will be created in the `output/` directory.

### Full Build (with more options)

```bash
sudo ./build-cvp-iso.sh
```

## Directory Structure

```
installer/
├── build-cvp-iso.sh      # Full ISO build script
├── quick-build.sh        # Quick build for development
├── README.md             # This file
├── branding/
│   └── boot-message.txt  # Boot screen ASCII art
├── preseed/
│   └── cvp-preseed.cfg   # Debian preseed configuration
├── scripts/
│   ├── cvp-tui-installer.sh    # ESXi-like TUI installer
│   ├── install-kernel.sh       # Kernel installation
│   └── install-packages.sh     # Package installation
└── output/               # Built ISO files
```

## Installation Process

The CVP installer provides a simplified installation experience similar to VMware ESXi:

1. **Welcome Screen** - Introduction to CVP features
2. **License Agreement** - EULA acceptance
3. **Disk Selection** - Choose installation target
4. **Root Password** - Set administrator password
5. **Network Configuration** - DHCP or static IP
6. **Hostname** - Set system hostname
7. **Summary** - Review and confirm settings
8. **Installation** - Automated installation progress
9. **Completion** - Access information

## Included Packages

### Virtualization
- QEMU/KVM
- libvirt
- virt-manager
- OVMF (UEFI support)

### Containers
- Docker CE
- Docker Compose
- containerd

### Storage
- Ceph (client)
- ZFS
- LVM2
- iSCSI
- NFS

### Networking
- Open vSwitch
- Bridge utilities
- VLAN support
- Bonding

### Management
- Cockpit
- nginx
- Node.js

## System Requirements

### Minimum
- CPU: 64-bit x86 with VT-x/AMD-V
- RAM: 4 GB
- Storage: 32 GB
- Network: 1 GbE

### Recommended
- CPU: Multi-core with VT-d/AMD-Vi
- RAM: 16+ GB
- Storage: 256+ GB SSD
- Network: 10 GbE

## Post-Installation Access

After installation, access CVP via:

| Interface | URL | Port |
|-----------|-----|------|
| CVP Web UI | https://\<ip\>:8006 | 8006 |
| Cockpit | https://\<ip\>:9090 | 9090 |
| SSH | ssh root@\<ip\> | 22 |
| libvirt | qemu+tcp://\<ip\>/system | 16509 |

## Writing ISO to USB

```bash
# Find your USB device
lsblk

# Write ISO (replace sdX with your device)
sudo dd if=output/CVP-1.0.0-*.iso of=/dev/sdX bs=4M status=progress conv=fsync
```

## Customization

### Modifying Preseed

Edit `preseed/cvp-preseed.cfg` to customize:
- Default packages
- Partition layout
- Network configuration
- Post-installation scripts

### Adding Packages

Edit the package list in the preseed file or in `scripts/install-packages.sh`.

### Custom Branding

- Modify `branding/boot-message.txt` for boot screen
- Update isolinux.cfg in build script for menu colors
- Add custom logo as `branding/splash.png` (640x480 PNG)

## Build Requirements

- Debian 11+ or Ubuntu 20.04+
- Root access
- 10+ GB free disk space
- Internet connection

### Required packages
```bash
apt-get install xorriso isolinux syslinux-common wget curl \
    genisoimage squashfs-tools rsync cpio gzip
```

## License

CVP is proprietary software. See LICENSE file for details.

## Support

- Documentation: https://docs.cvp.comprint.com
- Support Portal: https://support.comprint.com
- Email: support@comprint.com
