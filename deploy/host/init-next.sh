# shellcheck shell=bash
# What `cirrusux-setup init` does once everything is applied: the panel's
# password, the firewall, and connecting the two machines of a split setup.
# Each is a command of its own, so whatever is skipped here can be run
# later. Sourced by cirrusux-setup.

# _init_next ROLE SERVE LOCAL TS NEW
_init_next() {
	local role=$1 serve=$2 local_access=$3 ts=$4 dns=""
	say ""
	if [ "$role" != server ] && [ "$local_access" = yes ]; then _next_password; fi
	case "$role" in
	gateway) _next_pair ;;
	server) _next_join ;;
	esac
	_next_firewall "$ts"

	say ""
	say "Done."
	if [ "$role" != server ] && [ "$serve" = yes ]; then
		if ts_serving; then dns=$(ts_self_dns); fi
		[ -z "$dns" ] || say "Open https://$dns/ from a device on your tailnet."
	fi
	if [ "$role" != server ] && [ "$local_access" = yes ]; then
		dns=$(hostname -I 2>/dev/null | awk '{print $1}')
		say "Open https://${dns:-$(short_host)}:$(_env_get "$ROOT/etc/cirrusux/gateway.env" CIRRUS_LOCAL_LISTEN | sed 's/.*://')/ from a device on your local network."
	elif [ "$role" != server ] && [ "$serve" != yes ]; then
		say "Put a front end that signs people in before http://127.0.0.1:8064 (docs/INSTALL.md, \"Sign-in\")."
	fi
	if [ "$role" != server ] && [ "$5" = yes ]; then
		say "The panel takes you through the rest: who may use it, backups, pages and first apps."
		say "For $SETUP_WINDOW_DAYS days it can switch optional pages on (sudo cirrusux-setup panel-setup --close ends that)."
	fi
	if [ "$ts" = yes ]; then
		say "Tailscale logs a machine out after some months unless you switch that off for it:"
		say "  https://login.tailscale.com/admin/machines, this machine's menu, \"Disable key expiry\"."
	fi
	[ "$role" != server ] || say "To be woken, the server also needs Wake-on-LAN switched on in its BIOS or UEFI."
}

_next_password() {
	local again="When ready: sudo cirrusux-setup panel-passwd"
	say "The panel's local address needs a password: the home network password."
	if [ ! -t 0 ]; then
		say "Choose it with: sudo cirrusux-setup panel-passwd"
		return 0
	fi
	until "$HERE/cirrusux-setup" panel-passwd; do
		_yes "Try again?" y || { say "Not set. $again"; return 0; }
	done
}

_next_pair() {
	say "Next, the server: install CirrusUX there and answer 2. It asks for this join code."
	"$HERE/cirrusux-setup" pair || say "No join code yet. When ready: sudo cirrusux-setup pair"
}

_next_join() {
	if [ ! -t 0 ]; then
		say "Next, connect the gateway: run  sudo cirrusux-setup pair  on the gateway machine,"
		say "then  sudo cirrusux-setup join  here, and enter its code."
		return 0
	fi
	say "The gateway machine's setup ends with a join code (sudo cirrusux-setup pair prints it again)."
	while _yes "Do you have it, to connect the two now?" y; do
		"$HERE/cirrusux-setup" join && return 0
	done
	say "When ready: sudo cirrusux-setup join"
}

# _detect_lan: the private networks this machine's default card is on.
_detect_lan() {
	local ifc net out=""
	ifc=$(_detect_iface)
	[ -n "$ifc" ] || return 0
	while read -r net _; do
		case "$net" in
		10.*/* | 192.168.*/* | 172.1[6-9].*/* | 172.2[0-9].*/* | 172.3[01].*/*) out="$out $net" ;;
		esac
	done < <(ip -4 route show dev "$ifc" scope link 2>/dev/null)
	echo "${out# }"
}

_ok_nets() {
	local n
	for n in $1; do [[ $n =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+(/[0-9]+)?$ || $n =~ ^[0-9a-fA-F:]*:[0-9a-fA-F:]*(/[0-9]+)?$ ]] || return 1; done
}

# _next_firewall TS: offer the firewall, once the rest works. It's kept only
# if you say you still get in; otherwise the rules and host.env go back, and
# with no answer at all the rules go back by themselves.
_next_firewall() {
	local nets before mods
	if is_runit; then return 0; fi
	if [ ! -t 0 ]; then
		say "The firewall is off: see docs/INSTALL.md, \"The firewall\"."
		return 0
	fi
	say ""
	say "A firewall can close this machine to everything but your local network$([ "$1" != yes ] || echo " and your tailnet")."
	say "Anything here that the internet reaches directly, such as a public website, would be closed too."
	_yes "Turn it on now? It undoes itself after two minutes unless you say it works." y || {
		say "Left off. Later: docs/INSTALL.md, \"The firewall\"."
		return 0
	}
	_ask_ok nets _ok_nets "not a list of networks" "Your local network (space-separated if several):" "$(_detect_lan)"
	if [ -z "$nets" ] && [ "$1" != yes ]; then
		warn "with no network to allow, nothing could reach this machine: the firewall stays off"
		return 0
	fi
	# IPv6 neighbours on the same network, which names often resolve to.
	[ -z "$nets" ] || nets="$nets fe80::/10"

	before=$(mktemp)
	cat "$CONFIG" >"$before"
	mods=$(_env_get "$CONFIG" HOST_MODULES)
	mods=${mods//\"/}
	_env_apply "$CONFIG" "HOST_MODULES=\"$mods firewall\"" "FIREWALL_ALLOW=\"$nets\"" "FIREWALL_TAILSCALE=$1"
	if ! "$HERE/cirrusux-setup" apply firewall; then
		say "The firewall stays off."
	else
		say ""
		say "Now open the panel, or a new SSH session, from another device."
		if _yes "Did that work? No, or no answer in time, puts everything back." n; then
			if "$HERE/cirrusux-setup" firewall-confirm; then
				rm -f "$before"
				MODULE=init log_line "init: added firewall to HOST_MODULES in $CONFIG — undo: take it out, and cirrusux-setup firewall-rollback"
				return 0
			fi
			say "That was too late: the old rules are already back. Try again with 'sudo cirrusux-setup init' or docs/INSTALL.md."
		else
			"$HERE/cirrusux-setup" firewall-rollback || true
		fi
	fi
	cat "$before" >"$CONFIG"
	rm -f "$before"
}
