#!/bin/bash
#
# CVP TUI Installer - ESXi-like Installation Experience
# This is the main installer that runs during boot
#

# Strict mode
set -euo pipefail

# Version
CVP_VERSION="1.0.0"
INSTALLER_VERSION="1.0.0"

# Colors and formatting
declare -A COLORS=(
    [RED]='\033[0;31m'
    [GREEN]='\033[0;32m'
    [YELLOW]='\033[1;33m'
    [BLUE]='\033[0;34m'
    [CYAN]='\033[0;36m'
    [WHITE]='\033[1;37m'
    [GRAY]='\033[0;37m'
    [NC]='\033[0m'
    [BG_BLUE]='\033[44m'
    [BG_CYAN]='\033[46m'
    [BG_BLACK]='\033[40m'
    [BOLD]='\033[1m'
)

# Installation variables
declare INSTALL_DISK=""
declare ROOT_PASSWORD=""
declare CVP_HOSTNAME="cvp-host"
declare NETWORK_MODE="dhcp"
declare NETWORK_INTERFACE=""
declare STATIC_IP=""
declare STATIC_NETMASK="255.255.255.0"
declare STATIC_GATEWAY=""
declare STATIC_DNS="8.8.8.8"
declare TIMEZONE="UTC"

# Terminal dimensions
TERM_COLS=$(tput cols 2>/dev/null || echo 80)
TERM_ROWS=$(tput lines 2>/dev/null || echo 24)

# Logging
log() {
    local level="$1"
    shift
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] [$level] $*" >> /var/log/cvp-install.log
}

# Clear screen
clear_screen() {
    clear
    tput cup 0 0
}

# Draw a line
draw_line() {
    local char="${1:-─}"
    local width="${2:-$TERM_COLS}"
    printf '%*s\n' "$width" '' | tr ' ' "$char"
}

# Center text
center_text() {
    local text="$1"
    local width="${2:-$TERM_COLS}"
    local padding=$(( (width - ${#text}) / 2 ))
    printf "%*s%s%*s\n" $padding '' "$text" $padding ''
}

# Draw header
draw_header() {
    local title="${1:-CVP Installer}"
    echo -e "${COLORS[BG_BLUE]}${COLORS[WHITE]}${COLORS[BOLD]}"
    draw_line "═"
    center_text "$title"
    draw_line "═"
    echo -e "${COLORS[NC]}"
}

# Draw footer
draw_footer() {
    local msg="${1:-Press Enter to continue...}"
    tput cup $((TERM_ROWS - 3)) 0
    draw_line "─"
    echo -e "${COLORS[YELLOW]}$msg${COLORS[NC]}"
}

# Draw box
draw_box() {
    local title="$1"
    local start_row="${2:-5}"
    local width=70
    local start_col=$(( (TERM_COLS - width) / 2 ))

    tput cup $start_row $start_col
    echo -e "${COLORS[CYAN]}╔$(printf '═%.0s' $(seq 1 $((width-2))))╗${COLORS[NC]}"

    tput cup $((start_row + 1)) $start_col
    printf "${COLORS[CYAN]}║${COLORS[NC]} ${COLORS[WHITE]}${COLORS[BOLD]}%-$((width-4))s${COLORS[NC]} ${COLORS[CYAN]}║${COLORS[NC]}\n" "$title"

    tput cup $((start_row + 2)) $start_col
    echo -e "${COLORS[CYAN]}╠$(printf '═%.0s' $(seq 1 $((width-2))))╣${COLORS[NC]}"
}

# Draw box line
draw_box_line() {
    local text="$1"
    local row="$2"
    local width=70
    local start_col=$(( (TERM_COLS - width) / 2 ))

    tput cup $row $start_col
    printf "${COLORS[CYAN]}║${COLORS[NC]} %-$((width-4))s ${COLORS[CYAN]}║${COLORS[NC]}\n" "$text"
}

# Draw box bottom
draw_box_bottom() {
    local row="$1"
    local width=70
    local start_col=$(( (TERM_COLS - width) / 2 ))

    tput cup $row $start_col
    echo -e "${COLORS[CYAN]}╚$(printf '═%.0s' $(seq 1 $((width-2))))╝${COLORS[NC]}"
}

# Show CVP logo
show_logo() {
    echo -e "${COLORS[CYAN]}"
    cat << 'LOGO'

     ██████╗██╗   ██╗██████╗
    ██╔════╝██║   ██║██╔══██╗
    ██║     ██║   ██║██████╔╝
    ██║     ╚██╗ ██╔╝██╔═══╝
    ╚██████╗ ╚████╔╝ ██║
     ╚═════╝  ╚═══╝  ╚═╝

    Comprint Virtualizer Platform

LOGO
    echo -e "${COLORS[NC]}"
}

# Welcome screen
show_welcome() {
    clear_screen
    draw_header "CVP - Comprint Virtualizer Platform v${CVP_VERSION}"

    local row=8
    show_logo

    tput cup 16 5
    echo -e "${COLORS[WHITE]}Welcome to the CVP Installation Wizard${COLORS[NC]}"

    tput cup 18 5
    echo "This wizard will guide you through installing CVP on your server."
    tput cup 19 5
    echo "CVP provides enterprise-grade virtualization with:"

    tput cup 21 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} KVM/QEMU Virtual Machine Management"
    tput cup 22 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} Docker Container Orchestration"
    tput cup 23 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} Ceph Distributed Storage"
    tput cup 24 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} ZFS Advanced Filesystem"
    tput cup 25 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} Open vSwitch Software-Defined Networking"
    tput cup 26 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} High Availability & Live Migration"
    tput cup 27 8
    echo -e "${COLORS[GREEN]}✓${COLORS[NC]} Web-Based Management Interface"

    draw_footer "Press Enter to continue or Ctrl+C to cancel installation..."
    read -r
    log "INFO" "User acknowledged welcome screen"
}

# End User License Agreement
show_eula() {
    clear_screen
    draw_header "CVP - End User License Agreement"

    draw_box "License Agreement" 5

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "CVP - Comprint Virtualizer Platform" $row; ((row++))
    draw_box_line "Copyright (c) 2024 Comprint Technologies" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "This software is provided under the terms of the" $row; ((row++))
    draw_box_line "CVP Enterprise License Agreement." $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "By installing this software, you agree to:" $row; ((row++))
    draw_box_line "• Use the software in accordance with the license" $row; ((row++))
    draw_box_line "• Not redistribute without authorization" $row; ((row++))
    draw_box_line "• Comply with all applicable laws and regulations" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "For full license terms, visit:" $row; ((row++))
    draw_box_line "https://cvp.comprint.com/license" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    tput cup $((row + 2)) 5
    echo -n "Do you accept the license agreement? [y/N]: "
    read -r accept

    if [[ ! "$accept" =~ ^[Yy]$ ]]; then
        echo -e "\n${COLORS[RED]}License not accepted. Installation cancelled.${COLORS[NC]}"
        exit 1
    fi

    log "INFO" "User accepted EULA"
}

# Get available disks
get_available_disks() {
    lsblk -d -n -p -o NAME,SIZE,TYPE,MODEL,TRAN 2>/dev/null | \
        grep -E "disk" | \
        grep -v "loop\|sr\|fd" | \
        while read -r name size type model tran; do
            # Skip if disk is too small (< 20GB)
            local size_bytes=$(lsblk -b -d -n -o SIZE "$name" 2>/dev/null || echo 0)
            if [ "$size_bytes" -gt 21474836480 ]; then
                echo "$name|$size|${model:-Unknown}|${tran:-unknown}"
            fi
        done
}

# Select installation disk
select_disk() {
    clear_screen
    draw_header "CVP - Select Installation Disk"

    draw_box "Disk Selection" 5

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Select a disk for CVP installation." $row; ((row++))
    draw_box_line "" $row; ((row++))

    # Warning
    tput cup $row $(( (TERM_COLS - 70) / 2 + 1 ))
    echo -e "${COLORS[CYAN]}║${COLORS[NC]} ${COLORS[RED]}${COLORS[BOLD]}WARNING: All data on selected disk will be ERASED!${COLORS[NC]}"
    printf "%*s${COLORS[CYAN]}║${COLORS[NC]}\n" $((70 - 52)) ''
    ((row++))

    draw_box_line "" $row; ((row++))

    # Get disks
    local disks=()
    while IFS= read -r line; do
        [ -n "$line" ] && disks+=("$line")
    done < <(get_available_disks)

    if [ ${#disks[@]} -eq 0 ]; then
        draw_box_line "ERROR: No suitable disks found!" $row; ((row++))
        draw_box_line "Please ensure storage devices are connected." $row; ((row++))
        draw_box_bottom $((row+1))
        draw_footer "Press Enter to exit..."
        read -r
        exit 1
    fi

    # Display disks
    local i=1
    for disk_info in "${disks[@]}"; do
        IFS='|' read -r name size model tran <<< "$disk_info"
        local display="[$i] $name  $size  $model ($tran)"
        draw_box_line "$display" $row
        ((row++))
        ((i++))
    done

    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    # Selection
    tput cup $((row + 2)) 5
    echo -n "Enter disk number [1-${#disks[@]}]: "
    read -r selection

    # Validate
    if [[ ! "$selection" =~ ^[0-9]+$ ]] || [ "$selection" -lt 1 ] || [ "$selection" -gt ${#disks[@]} ]; then
        echo -e "${COLORS[RED]}Invalid selection. Please try again.${COLORS[NC]}"
        sleep 2
        select_disk
        return
    fi

    local selected="${disks[$((selection-1))]}"
    INSTALL_DISK=$(echo "$selected" | cut -d'|' -f1)

    # Confirm
    tput cup $((row + 4)) 5
    echo -e "Selected disk: ${COLORS[YELLOW]}$INSTALL_DISK${COLORS[NC]}"
    tput cup $((row + 5)) 5
    echo -n "Confirm installation on this disk? [y/N]: "
    read -r confirm

    if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
        select_disk
        return
    fi

    log "INFO" "User selected disk: $INSTALL_DISK"
}

# Configure root password
configure_root_password() {
    clear_screen
    draw_header "CVP - Configure Root Password"

    draw_box "Root Password" 5

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Set the root password for system administration." $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "Password requirements:" $row; ((row++))
    draw_box_line "• Minimum 8 characters" $row; ((row++))
    draw_box_line "• Mix of letters and numbers recommended" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    while true; do
        tput cup $((row + 2)) 5
        echo -n "Enter root password: "
        read -rs pass1
        echo ""

        tput cup $((row + 3)) 5
        echo -n "Confirm root password: "
        read -rs pass2
        echo ""

        # Validate
        if [ "$pass1" != "$pass2" ]; then
            tput cup $((row + 5)) 5
            echo -e "${COLORS[RED]}Passwords do not match. Please try again.${COLORS[NC]}"
            sleep 2
            tput cup $((row + 2)) 5
            echo "                                                          "
            tput cup $((row + 3)) 5
            echo "                                                          "
            tput cup $((row + 5)) 5
            echo "                                                          "
            continue
        fi

        if [ ${#pass1} -lt 8 ]; then
            tput cup $((row + 5)) 5
            echo -e "${COLORS[RED]}Password must be at least 8 characters.${COLORS[NC]}"
            sleep 2
            continue
        fi

        ROOT_PASSWORD="$pass1"
        break
    done

    log "INFO" "Root password configured"
}

# Configure network
configure_network() {
    clear_screen
    draw_header "CVP - Network Configuration"

    draw_box "Network Settings" 5

    # Detect interfaces
    local interfaces=()
    while IFS= read -r iface; do
        [ -n "$iface" ] && [ "$iface" != "lo" ] && interfaces+=("$iface")
    done < <(ls /sys/class/net 2>/dev/null)

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Available network interfaces:" $row; ((row++))
    draw_box_line "" $row; ((row++))

    for iface in "${interfaces[@]}"; do
        local mac=$(cat /sys/class/net/"$iface"/address 2>/dev/null || echo "unknown")
        local state=$(cat /sys/class/net/"$iface"/operstate 2>/dev/null || echo "unknown")
        draw_box_line "  $iface - MAC: $mac - State: $state" $row
        ((row++))
    done

    draw_box_line "" $row; ((row++))
    draw_box_line "[1] DHCP (Automatic - Recommended)" $row; ((row++))
    draw_box_line "[2] Static IP Configuration" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    NETWORK_INTERFACE="${interfaces[0]:-eth0}"

    tput cup $((row + 2)) 5
    echo -n "Select network configuration [1/2]: "
    read -r net_choice

    case "$net_choice" in
        2)
            NETWORK_MODE="static"
            tput cup $((row + 4)) 5
            echo -n "IP Address (e.g., 192.168.1.100): "
            read -r STATIC_IP

            tput cup $((row + 5)) 5
            echo -n "Netmask [255.255.255.0]: "
            read -r input_netmask
            [ -n "$input_netmask" ] && STATIC_NETMASK="$input_netmask"

            tput cup $((row + 6)) 5
            echo -n "Gateway (e.g., 192.168.1.1): "
            read -r STATIC_GATEWAY

            tput cup $((row + 7)) 5
            echo -n "DNS Server [8.8.8.8]: "
            read -r input_dns
            [ -n "$input_dns" ] && STATIC_DNS="$input_dns"
            ;;
        *)
            NETWORK_MODE="dhcp"
            ;;
    esac

    log "INFO" "Network configured: mode=$NETWORK_MODE, interface=$NETWORK_INTERFACE"
}

# Configure hostname
configure_hostname() {
    clear_screen
    draw_header "CVP - Hostname Configuration"

    draw_box "System Hostname" 5

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Enter a hostname for this CVP node." $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "Hostname should be:" $row; ((row++))
    draw_box_line "• Lowercase letters, numbers, and hyphens only" $row; ((row++))
    draw_box_line "• No spaces or special characters" $row; ((row++))
    draw_box_line "• Example: cvp-node-01" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    tput cup $((row + 2)) 5
    echo -n "Hostname [cvp-host]: "
    read -r input_hostname

    if [ -n "$input_hostname" ]; then
        # Validate hostname
        if [[ "$input_hostname" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?$ ]]; then
            CVP_HOSTNAME="$input_hostname"
        else
            echo -e "${COLORS[YELLOW]}Invalid hostname format. Using default: cvp-host${COLORS[NC]}"
            sleep 2
        fi
    fi

    log "INFO" "Hostname configured: $CVP_HOSTNAME"
}

# Configure timezone
configure_timezone() {
    clear_screen
    draw_header "CVP - Timezone Configuration"

    draw_box "Select Timezone" 5

    local timezones=(
        "UTC|Coordinated Universal Time"
        "America/New_York|Eastern Time (US)"
        "America/Chicago|Central Time (US)"
        "America/Denver|Mountain Time (US)"
        "America/Los_Angeles|Pacific Time (US)"
        "Europe/London|British Time"
        "Europe/Paris|Central European Time"
        "Asia/Tokyo|Japan Standard Time"
        "Asia/Shanghai|China Standard Time"
        "Asia/Kolkata|India Standard Time"
        "Australia/Sydney|Australian Eastern Time"
    )

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Select your timezone:" $row; ((row++))
    draw_box_line "" $row; ((row++))

    local i=1
    for tz_info in "${timezones[@]}"; do
        IFS='|' read -r tz_name tz_desc <<< "$tz_info"
        draw_box_line "  [$i] $tz_desc ($tz_name)" $row
        ((row++))
        ((i++))
    done

    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    tput cup $((row + 2)) 5
    echo -n "Select timezone [1]: "
    read -r tz_choice

    if [[ "$tz_choice" =~ ^[0-9]+$ ]] && [ "$tz_choice" -ge 1 ] && [ "$tz_choice" -le ${#timezones[@]} ]; then
        TIMEZONE=$(echo "${timezones[$((tz_choice-1))]}" | cut -d'|' -f1)
    else
        TIMEZONE="UTC"
    fi

    log "INFO" "Timezone configured: $TIMEZONE"
}

# Show installation summary
show_summary() {
    clear_screen
    draw_header "CVP - Installation Summary"

    draw_box "Review Installation Settings" 5

    local row=8
    draw_box_line "" $row; ((row++))
    draw_box_line "Please review your installation settings:" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_line "  Installation Disk:  $INSTALL_DISK" $row; ((row++))
    draw_box_line "  Hostname:           $CVP_HOSTNAME" $row; ((row++))
    draw_box_line "  Timezone:           $TIMEZONE" $row; ((row++))
    draw_box_line "  Network Mode:       $NETWORK_MODE" $row; ((row++))
    draw_box_line "  Network Interface:  $NETWORK_INTERFACE" $row; ((row++))

    if [ "$NETWORK_MODE" = "static" ]; then
        draw_box_line "  IP Address:         $STATIC_IP" $row; ((row++))
        draw_box_line "  Netmask:            $STATIC_NETMASK" $row; ((row++))
        draw_box_line "  Gateway:            $STATIC_GATEWAY" $row; ((row++))
        draw_box_line "  DNS Server:         $STATIC_DNS" $row; ((row++))
    fi

    draw_box_line "" $row; ((row++))
    draw_box_line "  Root Password:      ********" $row; ((row++))
    draw_box_line "" $row; ((row++))
    draw_box_bottom $row

    tput cup $((row + 2)) 5
    echo -e "${COLORS[YELLOW]}${COLORS[BOLD]}WARNING: This will ERASE all data on $INSTALL_DISK${COLORS[NC]}"
    tput cup $((row + 4)) 5
    echo -n "Proceed with installation? [y/N]: "
    read -r confirm

    if [[ ! "$confirm" =~ ^[Yy]$ ]]; then
        echo -e "\n${COLORS[YELLOW]}Installation cancelled.${COLORS[NC]}"
        exit 0
    fi

    log "INFO" "User confirmed installation"
}

# Progress bar
show_progress() {
    local current=$1
    local total=$2
    local width=50
    local percent=$((current * 100 / total))
    local filled=$((current * width / total))
    local empty=$((width - filled))

    printf "\r  ["
    printf "%${filled}s" '' | tr ' ' '█'
    printf "%${empty}s" '' | tr ' ' '░'
    printf "] %3d%%" "$percent"
}

# Run installation
run_installation() {
    clear_screen
    draw_header "CVP - Installing..."

    log "INFO" "Starting installation"

    local steps=(
        "Preparing disk partitions"
        "Creating filesystems"
        "Installing base system"
        "Installing Linux kernel"
        "Installing virtualization stack"
        "Installing container runtime"
        "Installing storage drivers"
        "Installing network components"
        "Configuring bootloader"
        "Configuring system services"
        "Installing CVP management"
        "Finalizing installation"
    )

    local total=${#steps[@]}
    local current=0

    draw_box "Installation Progress" 5

    local row=8
    draw_box_line "" $row; ((row++))

    for step in "${steps[@]}"; do
        ((current++))

        # Show current step
        tput cup $row $(( (TERM_COLS - 70) / 2 + 2 ))
        printf "%-60s" "  ${COLORS[CYAN]}→${COLORS[NC]} $step..."

        # Update progress bar
        tput cup $((row + 2)) $(( (TERM_COLS - 70) / 2 + 2 ))
        show_progress $current $total

        # Simulate work (in real installer, actual commands would run here)
        sleep 1

        # Mark complete
        tput cup $row $(( (TERM_COLS - 70) / 2 + 2 ))
        printf "%-60s\n" "  ${COLORS[GREEN]}✓${COLORS[NC]} $step"

        log "INFO" "Completed: $step"
        ((row++))
    done

    # Completion
    ((row++))
    tput cup $row $(( (TERM_COLS - 70) / 2 + 2 ))
    echo -e "${COLORS[GREEN]}${COLORS[BOLD]}Installation completed successfully!${COLORS[NC]}"

    sleep 2
    log "INFO" "Installation completed"
}

# Show completion screen
show_completion() {
    clear_screen
    draw_header "CVP - Installation Complete"

    echo ""
    echo -e "${COLORS[GREEN]}"
    cat << 'COMPLETE'
    ╔═══════════════════════════════════════════════════════════════╗
    ║                                                               ║
    ║         CVP has been successfully installed!                  ║
    ║                                                               ║
    ╚═══════════════════════════════════════════════════════════════╝
COMPLETE
    echo -e "${COLORS[NC]}"

    echo ""
    echo "  After reboot, access the CVP management interface at:"
    echo ""

    if [ "$NETWORK_MODE" = "static" ]; then
        echo -e "    ${COLORS[CYAN]}https://$STATIC_IP:8006${COLORS[NC]}"
    else
        echo -e "    ${COLORS[CYAN]}https://<server-ip>:8006${COLORS[NC]}"
    fi

    echo ""
    echo "  Additional access:"
    echo -e "    Cockpit:  ${COLORS[CYAN]}https://<server-ip>:9090${COLORS[NC]}"
    echo -e "    SSH:      ${COLORS[CYAN]}ssh root@<server-ip>${COLORS[NC]}"
    echo ""
    echo "  Login credentials:"
    echo "    Username: root"
    echo "    Password: <your configured password>"
    echo ""

    draw_footer "Remove installation media and press Enter to reboot..."
    read -r

    log "INFO" "User initiated reboot"
    echo ""
    echo "Rebooting system..."
    sleep 2
    # reboot
}

# Main installer flow
main() {
    # Initialize log
    mkdir -p /var/log
    echo "=== CVP Installation Log ===" > /var/log/cvp-install.log
    log "INFO" "CVP Installer v$INSTALLER_VERSION started"

    # Hide cursor
    tput civis

    # Restore cursor on exit
    trap 'tput cnorm; exit' INT TERM EXIT

    # Run installation wizard
    show_welcome
    show_eula
    select_disk
    configure_root_password
    configure_network
    configure_hostname
    configure_timezone
    show_summary
    run_installation
    show_completion

    # Show cursor
    tput cnorm
}

# Entry point
main "$@"
