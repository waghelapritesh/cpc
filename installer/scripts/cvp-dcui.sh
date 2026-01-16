#!/bin/bash
#
# CVP DCUI - Direct Console User Interface
# ESXi-style management console for CVP
#
# Runs on tty1 after boot, provides system info and management menu
#

# Disable console blanking
setterm -blank 0 -powerdown 0 2>/dev/null || true
export TERM=linux

# Colors
YELLOW='\033[1;33m'
WHITE='\033[1;37m'
BLACK='\033[0;30m'
GRAY='\033[0;37m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
GREEN='\033[0;32m'
RED='\033[0;31m'
NC='\033[0m'
BG_GRAY='\033[47m'
BG_BLUE='\033[44m'
BG_BLACK='\033[40m'
BG_YELLOW='\033[43m'

# Get terminal size
COLS=$(tput cols 2>/dev/null || echo 80)
LINES=$(tput lines 2>/dev/null || echo 24)

# CVP Version
CVP_VERSION=$(cat /etc/cvp/version 2>/dev/null | grep CVP_VERSION | cut -d= -f2 || echo "1.0.0")

# Get system information
get_hostname() {
    hostname 2>/dev/null || echo "cvp-host"
}

get_ip_addresses() {
    ip -4 addr show 2>/dev/null | grep -oP '(?<=inet\s)\d+(\.\d+){3}' | grep -v '127.0.0.1' | head -3 | tr '\n' ' '
}

get_ipv6_addresses() {
    ip -6 addr show scope global 2>/dev/null | grep -oP '(?<=inet6\s)[a-f0-9:]+' | head -1
}

get_cpu_info() {
    local cpus=$(nproc 2>/dev/null || echo "?")
    local model=$(grep -m1 'model name' /proc/cpuinfo 2>/dev/null | cut -d: -f2 | xargs || echo "Unknown")
    echo "$cpus x $model"
}

get_memory_info() {
    local total=$(free -h 2>/dev/null | awk '/^Mem:/{print $2}' || echo "?")
    local used=$(free -h 2>/dev/null | awk '/^Mem:/{print $3}' || echo "?")
    echo "$used / $total"
}

get_storage_info() {
    df -h / 2>/dev/null | awk 'NR==2{printf "%s / %s (%s used)", $3, $2, $5}' || echo "Unknown"
}

get_vm_count() {
    virsh list --all 2>/dev/null | grep -c "running\|shut off\|paused" || echo "0"
}

get_uptime() {
    uptime -p 2>/dev/null | sed 's/up //' || echo "Unknown"
}

get_services_status() {
    local services="libvirtd docker ssh cockpit"
    local status=""
    for svc in $services; do
        if systemctl is-active --quiet $svc 2>/dev/null; then
            status="$status ${GREEN}●${NC}"
        else
            status="$status ${RED}●${NC}"
        fi
    done
    echo -e "$status"
}

# Draw horizontal line
draw_line() {
    local char="${1:-─}"
    printf '%*s\n' "$COLS" '' | tr ' ' "$char"
}

# Center text
center_text() {
    local text="$1"
    local width=${2:-$COLS}
    local text_len=${#text}
    local padding=$(( (width - text_len) / 2 ))
    printf "%*s%s%*s" $padding "" "$text" $padding ""
}

# Draw the main DCUI screen
draw_dcui() {
    clear

    # Top banner - Yellow on Black (ESXi style)
    echo -e "${BG_BLACK}${YELLOW}"
    draw_line "═"
    echo -e "${BG_BLACK}${YELLOW}"
    center_text "CVP - Comprint Virtualizer Platform v${CVP_VERSION}"
    echo
    draw_line "═"
    echo -e "${NC}"

    # System info section
    echo -e "${WHITE}"
    echo
    echo -e "  ${CYAN}System Information${NC}"
    echo -e "  ${GRAY}─────────────────────────────────────────────────────────────${NC}"
    echo
    printf "  ${WHITE}%-20s${NC} %s\n" "Hostname:" "$(get_hostname)"
    printf "  ${WHITE}%-20s${NC} %s\n" "IPv4 Address:" "$(get_ip_addresses)"

    local ipv6=$(get_ipv6_addresses)
    if [ -n "$ipv6" ]; then
        printf "  ${WHITE}%-20s${NC} %s\n" "IPv6 Address:" "$ipv6"
    fi
    echo
    printf "  ${WHITE}%-20s${NC} %s\n" "Processor:" "$(get_cpu_info)"
    printf "  ${WHITE}%-20s${NC} %s\n" "Memory:" "$(get_memory_info)"
    printf "  ${WHITE}%-20s${NC} %s\n" "Storage (/):" "$(get_storage_info)"
    echo
    printf "  ${WHITE}%-20s${NC} %s\n" "Virtual Machines:" "$(get_vm_count)"
    printf "  ${WHITE}%-20s${NC} %s\n" "Uptime:" "$(get_uptime)"
    echo
    echo -e "  ${WHITE}Services:${NC} libvirtd docker ssh cockpit $(get_services_status)"
    echo

    # URLs section
    echo -e "  ${CYAN}Management URLs${NC}"
    echo -e "  ${GRAY}─────────────────────────────────────────────────────────────${NC}"
    echo
    local ip=$(get_ip_addresses | awk '{print $1}')
    if [ -n "$ip" ]; then
        echo -e "  ${WHITE}Cockpit Web UI:${NC}     https://${ip}:9090"
        echo -e "  ${WHITE}SSH Access:${NC}         ssh admin@${ip}"
    else
        echo -e "  ${YELLOW}Network not configured - connect via console${NC}"
    fi
    echo

    # Bottom menu
    echo -e "  ${GRAY}─────────────────────────────────────────────────────────────${NC}"
    echo
    echo -e "  ${BG_YELLOW}${BLACK} F2 ${NC} Customize System      ${BG_YELLOW}${BLACK} F11 ${NC} Reset Network"
    echo -e "  ${BG_YELLOW}${BLACK} F3 ${NC} Restart Services       ${BG_YELLOW}${BLACK} F12 ${NC} Shutdown/Restart"
    echo -e "  ${BG_YELLOW}${BLACK} F5 ${NC} Refresh Display        ${BG_YELLOW}${BLACK} ALT+F1 ${NC} Shell Access"
    echo

    # Footer
    echo -e "${BG_BLACK}${YELLOW}"
    draw_line "═"
    center_text "Press F2 to customize system settings"
    echo
    draw_line "═"
    echo -e "${NC}"
}

# Customize system menu (F2)
show_customize_menu() {
    while true; do
        local choice=$(dialog --backtitle "CVP System Customization" \
            --title "[ Customize System ]" \
            --menu "\nSelect an option:" 18 60 8 \
            1 "Configure Network" \
            2 "Change Hostname" \
            3 "Change Admin Password" \
            4 "Configure DNS" \
            5 "Configure NTP" \
            6 "View System Logs" \
            7 "Test Network" \
            8 "Return to DCUI" \
            3>&1 1>&2 2>&3)

        case $choice in
            1) configure_network ;;
            2) change_hostname ;;
            3) change_password ;;
            4) configure_dns ;;
            5) configure_ntp ;;
            6) view_logs ;;
            7) test_network ;;
            8|"") break ;;
        esac
    done
}

# Configure network
configure_network() {
    local iface=$(ip route | grep default | awk '{print $5}' | head -1)
    [ -z "$iface" ] && iface="eth0"

    local method=$(dialog --backtitle "CVP Network Configuration" \
        --title "[ Network Configuration ]" \
        --menu "\nSelect configuration method:" 12 50 2 \
        1 "DHCP (Automatic)" \
        2 "Static IP" \
        3>&1 1>&2 2>&3)

    case $method in
        1)
            cat > /etc/network/interfaces.d/$iface << EOF
auto $iface
iface $iface inet dhcp
EOF
            dialog --msgbox "Network configured for DHCP.\nRestart networking to apply." 8 50
            ;;
        2)
            local ip=$(dialog --inputbox "Enter IP address:" 8 50 3>&1 1>&2 2>&3)
            local mask=$(dialog --inputbox "Enter netmask:" 8 50 "255.255.255.0" 3>&1 1>&2 2>&3)
            local gw=$(dialog --inputbox "Enter gateway:" 8 50 3>&1 1>&2 2>&3)

            cat > /etc/network/interfaces.d/$iface << EOF
auto $iface
iface $iface inet static
    address $ip
    netmask $mask
    gateway $gw
EOF
            dialog --msgbox "Static IP configured.\nRestart networking to apply." 8 50
            ;;
    esac
}

# Change hostname
change_hostname() {
    local new_hostname=$(dialog --inputbox "Enter new hostname:" 8 50 "$(hostname)" 3>&1 1>&2 2>&3)
    if [ -n "$new_hostname" ]; then
        hostnamectl set-hostname "$new_hostname"
        dialog --msgbox "Hostname changed to: $new_hostname" 6 50
    fi
}

# Change admin password
change_password() {
    local user=$(dialog --inputbox "Enter username:" 8 50 "admin" 3>&1 1>&2 2>&3)
    if [ -n "$user" ]; then
        local pass1=$(dialog --insecure --passwordbox "Enter new password:" 8 50 3>&1 1>&2 2>&3)
        local pass2=$(dialog --insecure --passwordbox "Confirm password:" 8 50 3>&1 1>&2 2>&3)

        if [ "$pass1" = "$pass2" ] && [ -n "$pass1" ]; then
            echo "$user:$pass1" | chpasswd
            dialog --msgbox "Password changed for $user" 6 40
        else
            dialog --msgbox "Passwords do not match!" 6 40
        fi
    fi
}

# Configure DNS
configure_dns() {
    local dns=$(dialog --inputbox "Enter DNS server:" 8 50 "8.8.8.8" 3>&1 1>&2 2>&3)
    if [ -n "$dns" ]; then
        echo "nameserver $dns" > /etc/resolv.conf
        dialog --msgbox "DNS configured: $dns" 6 40
    fi
}

# Configure NTP
configure_ntp() {
    local ntp=$(dialog --inputbox "Enter NTP server:" 8 50 "pool.ntp.org" 3>&1 1>&2 2>&3)
    if [ -n "$ntp" ]; then
        timedatectl set-ntp true
        dialog --msgbox "NTP configured: $ntp" 6 40
    fi
}

# View logs
view_logs() {
    dialog --title "System Logs (last 50 lines)" \
        --textbox <(journalctl -n 50 --no-pager 2>/dev/null || dmesg | tail -50) 24 78
}

# Test network
test_network() {
    local result=$(ping -c 3 8.8.8.8 2>&1)
    dialog --title "Network Test" --msgbox "$result" 15 60
}

# Restart services menu (F3)
restart_services() {
    local svc=$(dialog --backtitle "CVP Service Management" \
        --title "[ Restart Services ]" \
        --menu "\nSelect service to restart:" 15 50 6 \
        1 "libvirtd (Virtualization)" \
        2 "docker (Containers)" \
        3 "ssh (Remote Access)" \
        4 "cockpit (Web UI)" \
        5 "networking" \
        6 "ALL Services" \
        3>&1 1>&2 2>&3)

    case $svc in
        1) systemctl restart libvirtd && dialog --msgbox "libvirtd restarted" 6 30 ;;
        2) systemctl restart docker && dialog --msgbox "docker restarted" 6 30 ;;
        3) systemctl restart ssh && dialog --msgbox "ssh restarted" 6 30 ;;
        4) systemctl restart cockpit && dialog --msgbox "cockpit restarted" 6 30 ;;
        5) systemctl restart networking && dialog --msgbox "networking restarted" 6 30 ;;
        6)
            systemctl restart libvirtd docker ssh cockpit networking
            dialog --msgbox "All services restarted" 6 30
            ;;
    esac
}

# Reset network (F11)
reset_network() {
    dialog --yesno "Reset network configuration to DHCP?" 6 45
    if [ $? -eq 0 ]; then
        local iface=$(ip route | grep default | awk '{print $5}' | head -1)
        [ -z "$iface" ] && iface="eth0"

        cat > /etc/network/interfaces << EOF
auto lo
iface lo inet loopback

auto $iface
iface $iface inet dhcp
EOF
        systemctl restart networking
        dialog --msgbox "Network reset to DHCP" 6 30
    fi
}

# Shutdown menu (F12)
show_shutdown_menu() {
    local choice=$(dialog --backtitle "CVP Power Options" \
        --title "[ Shutdown/Restart ]" \
        --menu "\nSelect an option:" 12 40 3 \
        1 "Restart System" \
        2 "Shutdown System" \
        3 "Cancel" \
        3>&1 1>&2 2>&3)

    case $choice in
        1)
            dialog --yesno "Are you sure you want to restart?" 6 40
            [ $? -eq 0 ] && reboot
            ;;
        2)
            dialog --yesno "Are you sure you want to shutdown?" 6 40
            [ $? -eq 0 ] && poweroff
            ;;
    esac
}

# Main loop
main() {
    # Trap to handle exit
    trap "clear; exit 0" SIGINT SIGTERM

    while true; do
        draw_dcui

        # Read key with timeout for auto-refresh
        read -t 30 -n 1 key 2>/dev/null

        case "$key" in
            $'\x1b')  # Escape sequence (function keys)
                read -t 0.1 -n 2 key2 2>/dev/null
                case "$key2" in
                    "OQ"|"[12") show_customize_menu ;;   # F2
                    "OR"|"[13") restart_services ;;      # F3
                    "[15") draw_dcui ;;                   # F5 - refresh
                    "[23") reset_network ;;               # F11
                    "[24") show_shutdown_menu ;;          # F12
                esac
                ;;
            "2") show_customize_menu ;;
            "3") restart_services ;;
            "5") draw_dcui ;;
            "q"|"Q")
                dialog --yesno "Exit DCUI and go to shell?" 6 40
                [ $? -eq 0 ] && break
                ;;
        esac
    done

    clear
    echo "Type 'cvp-dcui' to return to DCUI console"
    exec /bin/bash
}

# Run main
main "$@"
