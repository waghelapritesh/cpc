#!/bin/bash
#
# CVP First-Boot Setup Wizard
# Runs once after installation to configure the system
#

export DIALOGRC=/tmp/cvp-dialogrc
export TERM=linux

# Create ESXi-style theme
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

show_welcome() {
    dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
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
    ADMIN_USER=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
           --title "[ Create Administrator Account ]" \
           --inputbox "\nEnter administrator username:\n\n(This account will have full system access)" \
           12 50 "admin" \
           3>&1 1>&2 2>&3) || return 1

    while true; do
        ADMIN_PASS=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
               --title "[ Create Administrator Account ]" \
               --insecure \
               --passwordbox "\nEnter password for '$ADMIN_USER':\n\n(Minimum 6 characters)" \
               12 55 3>&1 1>&2 2>&3) || return 1

        if [ ${#ADMIN_PASS} -lt 6 ]; then
            dialog --backtitle "CVP Setup" \
                   --title "[ Error ]" \
                   --msgbox "\nPassword must be at least 6 characters!" 8 45
            continue
        fi

        CONFIRM=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
               --title "[ Create Administrator Account ]" \
               --insecure \
               --passwordbox "\nConfirm password:" \
               10 55 3>&1 1>&2 2>&3) || return 1

        if [ "$ADMIN_PASS" != "$CONFIRM" ]; then
            dialog --backtitle "CVP Setup" \
                   --title "[ Error ]" \
                   --msgbox "\nPasswords do not match!" 8 35
            continue
        fi
        break
    done
    return 0
}

get_hostname() {
    HOSTNAME=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
           --title "[ System Hostname ]" \
           --inputbox "\nEnter hostname for this server:" \
           10 50 "$(hostname)" \
           3>&1 1>&2 2>&3)
    return $?
}

get_network() {
    NET_TYPE=$(dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
           --title "[ Network Configuration ]" \
           --menu "\nSelect network configuration method:" \
           14 55 2 \
           "dhcp" "Automatic IP (DHCP)" \
           "static" "Manual IP (Static)" \
           3>&1 1>&2 2>&3) || return 1

    if [ "$NET_TYPE" = "static" ]; then
        IP_ADDR=$(dialog --backtitle "CVP Setup - Static IP" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter IP address (e.g., 192.168.1.100):" \
               10 50 3>&1 1>&2 2>&3) || return 1

        NETMASK=$(dialog --backtitle "CVP Setup - Static IP" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter subnet mask:" \
               10 50 "255.255.255.0" 3>&1 1>&2 2>&3) || return 1

        GATEWAY=$(dialog --backtitle "CVP Setup - Static IP" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter default gateway:" \
               10 50 3>&1 1>&2 2>&3) || return 1

        DNS=$(dialog --backtitle "CVP Setup - Static IP" \
               --title "[ Static IP Configuration ]" \
               --inputbox "\nEnter DNS server:" \
               10 50 "8.8.8.8" 3>&1 1>&2 2>&3) || return 1
    fi
    return 0
}

show_summary() {
    local net_info="DHCP (Automatic)"
    [ "$NET_TYPE" = "static" ] && net_info="Static: $IP_ADDR"

    dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
           --title "[ Configuration Summary ]" \
           --yes-label "Apply" \
           --no-label "Go Back" \
           --yesno "\n\
Review your configuration:\n\n\
   Administrator:  $ADMIN_USER\n\
   Hostname:       $HOSTNAME\n\
   Network:        $net_info\n\n\
Press ENTER to apply these settings." 15 55
    return $?
}

apply_settings() {
    (
        echo "10"; echo "XXX"; echo "Creating administrator account..."; echo "XXX"
        # Create admin user
        useradd -m -s /bin/bash -G sudo,libvirt,docker "$ADMIN_USER" 2>/dev/null || true
        echo "$ADMIN_USER:$ADMIN_PASS" | chpasswd
        echo "root:$ADMIN_PASS" | chpasswd
        echo "$ADMIN_USER ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/cvp-admin
        chmod 440 /etc/sudoers.d/cvp-admin
        sleep 1

        echo "30"; echo "XXX"; echo "Setting hostname..."; echo "XXX"
        hostnamectl set-hostname "$HOSTNAME"
        # Update /etc/hosts
        sed -i "s/127.0.1.1.*/127.0.1.1\t$HOSTNAME/" /etc/hosts 2>/dev/null || \
            echo "127.0.1.1	$HOSTNAME" >> /etc/hosts
        sleep 1

        echo "50"; echo "XXX"; echo "Configuring network..."; echo "XXX"
        # Detect primary interface
        IFACE=$(ip route 2>/dev/null | grep default | awk '{print $5}' | head -1)
        [ -z "$IFACE" ] && IFACE=$(ls /sys/class/net | grep -v lo | head -1)
        [ -z "$IFACE" ] && IFACE="eth0"

        if [ "$NET_TYPE" = "dhcp" ]; then
            cat > /etc/network/interfaces << NETCFG
auto lo
iface lo inet loopback

auto $IFACE
iface $IFACE inet dhcp
NETCFG
        else
            cat > /etc/network/interfaces << NETCFG
auto lo
iface lo inet loopback

auto $IFACE
iface $IFACE inet static
    address $IP_ADDR
    netmask $NETMASK
    gateway $GATEWAY
    dns-nameservers $DNS
NETCFG
        fi
        sleep 1

        echo "70"; echo "XXX"; echo "Enabling DCUI console..."; echo "XXX"
        # Enable DCUI on tty1
        systemctl enable cvp-dcui.service 2>/dev/null || true
        systemctl mask getty@tty1.service 2>/dev/null || true
        sleep 1

        echo "85"; echo "XXX"; echo "Configuring services..."; echo "XXX"
        # Ensure services are enabled
        systemctl enable libvirtd 2>/dev/null || true
        systemctl enable docker 2>/dev/null || true
        systemctl enable cockpit.socket 2>/dev/null || true
        sleep 1

        echo "95"; echo "XXX"; echo "Finalizing setup..."; echo "XXX"
        # Mark setup as complete
        touch /etc/cvp/.setup-complete
        echo "SETUP_DATE=$(date -Iseconds)" >> /etc/cvp/version
        echo "ADMIN_USER=$ADMIN_USER" >> /etc/cvp/version

        # Disable firstboot service
        systemctl disable cvp-firstboot.service 2>/dev/null || true
        sleep 1

        echo "100"; echo "XXX"; echo "Setup complete!"; echo "XXX"
        sleep 1
    ) | dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
               --title "[ Applying Configuration ]" \
               --gauge "Please wait..." 8 55 0
}

show_complete() {
    local ip=$(ip -4 addr show 2>/dev/null | grep -oP '(?<=inet\s)\d+(\.\d+){3}' | grep -v '127.0.0.1' | head -1)
    [ -z "$ip" ] && ip="<pending DHCP>"

    dialog --backtitle "CVP - Comprint Virtualizer Platform Setup" \
           --title "[ Setup Complete! ]" \
           --msgbox "\n\
   ╔═══════════════════════════════════════════╗\n\
   ║         CVP Setup Complete!               ║\n\
   ╚═══════════════════════════════════════════╝\n\n\
   Your system is now configured.\n\n\
   Access your system:\n\n\
   • Console:  Log in as '$ADMIN_USER'\n\
   • Cockpit:  https://${ip}:9090\n\
   • SSH:      ssh $ADMIN_USER@${ip}\n\n\
   The system will now reboot.\n\n\
   Press ENTER to reboot." 22 55
}

main() {
    # Check if already configured
    if [ -f /etc/cvp/.setup-complete ]; then
        exit 0
    fi

    # Must run as root
    if [ "$(id -u)" -ne 0 ]; then
        echo "This script must be run as root"
        exit 1
    fi

    # Run setup wizard
    show_welcome

    while true; do
        get_admin_user || exit 1
        get_hostname || exit 1
        get_network || exit 1

        if show_summary; then
            break
        fi
    done

    apply_settings
    show_complete

    # Reboot
    reboot
}

main "$@"
