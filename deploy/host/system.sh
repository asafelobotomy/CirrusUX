# shellcheck shell=bash
# Which systems setup supports: Debian 13 and Ubuntu 24.04, or newer, and
# what is built on them. Older ones lack what apps need: they run as Quadlet
# units, which came with Podman 4.4 (Debian 12 has 4.3, Ubuntu 22.04 has 3.4).
# Everything else lacks apt or Debian's layout of settings. Sourced by
# cirrusux-setup; docs/INSTALL.md has the same list.

SYSTEMS="Debian 13, Ubuntu 24.04 and 26.04, or newer"

# system_problem: why this system isn't supported, in one line, or nothing.
system_problem() (
	ID="" VERSION_ID="" PRETTY_NAME="" UBUNTU_CODENAME="" DEBIAN_CODENAME=""
	# shellcheck disable=SC1091 # the system's own file
	. "$ROOT/etc/os-release" 2>/dev/null || true
	name=${PRETTY_NAME:-${ID:-an unknown system}}
	case "$ID" in
	debian)
		# Debian testing and unstable have no VERSION_ID.
		[[ ${VERSION_ID:-13} =~ ^([0-9]+) ]] && [ "${BASH_REMATCH[1]}" -ge 13 ] && exit 0
		echo "$name is too old"
		;;
	ubuntu)
		[[ $VERSION_ID =~ ^([0-9]+)\.[0-9]+$ ]] && [ "${BASH_REMATCH[1]}" -ge 24 ] && exit 0
		echo "$name is too old"
		;;
	*)
		# Built on one of them: these say on which release.
		case "${UBUNTU_CODENAME:-$DEBIAN_CODENAME}" in noble | resolute | trixie) exit 0 ;; esac
		echo "$name isn't one of them"
		;;
	esac
)

# system_need: stop a new setup on a system that isn't supported.
system_need() {
	local why
	why=$(system_problem)
	[ -n "$why" ] || return 0
	die "CirrusUX needs $SYSTEMS; $why. Nothing was set up. To try anyway, without support: sudo $HERE/cirrusux-setup init --any-system"
}

# system_warn: a machine that is set up already keeps working, and is told.
system_warn() {
	local why
	[ -e "$ROOT/etc/os-release" ] || return 0
	why=$(system_problem)
	[ -z "$why" ] || warn "CirrusUX supports $SYSTEMS; $why, so apps and other parts may not work"
}

# ts_status: this machine's own Tailscale status as JSON (no peers), or
# nothing. ts_self_dns and ts_login read it without a JSON tool: with
# --peers=false the first DNSName is this machine's and the only user its own.
ts_status() {
	command -v tailscale >/dev/null || return 0
	timeout 10 tailscale status --json --peers=false 2>/dev/null || true
}
ts_self_dns() { ts_status | sed -n 's/.*"DNSName": *"\([^"]*\)".*/\1/p' | head -1 | sed 's/\.$//'; }
ts_login() { ts_status | sed -n 's/.*"LoginName": *"\([^"]*\)".*/\1/p' | head -1; }
# ts_state: Running, NeedsLogin, Stopped…, or nothing without Tailscale.
ts_state() { ts_status | sed -n 's/.*"BackendState": *"\([^"]*\)".*/\1/p' | head -1; }

# ts_serving: whether this machine publishes anything with tailscale serve.
ts_serving() { tailscale serve status 2>/dev/null | grep -q proxy; }
