# shellcheck shell=bash
# `cirrusux-setup tailscale`: installs Tailscale from its own package
# repository, logs this machine in, and publishes the panel on the tailnet.
# Sourced by cirrusux-setup; every part is skipped once it's done.
#
#   tailscale                install, log in, publish the panel (not on the
#                            server of a split setup, which has no panel)
#   tailscale --login-only   install and log in only: what init runs, since
#                            it asks about the rest itself
#
# Logging in happens in a browser, on any device: Tailscale prints a link
# (and a QR code), and setup waits until the machine has joined. Setup never
# sees an account, a password or a key.

TS_REPO=https://pkgs.tailscale.com/stable
TS_KEYRING=/usr/share/keyrings/tailscale-archive-keyring.gpg
TS_LIST=/etc/apt/sources.list.d/tailscale.list
# How long to wait for someone to open the login link.
TS_LOGIN_WAIT=${TS_LOGIN_WAIT:-15m}

# _ts_distro: this system as Tailscale's repository names it, e.g. "debian
# trixie". Debian, Ubuntu and what is built on them; nothing for others.
_ts_distro() (
	ID="" ID_LIKE="" VERSION_CODENAME="" UBUNTU_CODENAME="" DEBIAN_CODENAME=""
	# shellcheck disable=SC1091 # the system's own file
	. "$ROOT/etc/os-release" 2>/dev/null || exit 0
	local os="" code=$VERSION_CODENAME
	case "$ID" in
	debian | ubuntu) os=$ID ;;
	*)
		if [ -n "$UBUNTU_CODENAME" ]; then
			os=ubuntu code=$UBUNTU_CODENAME
		elif [[ " $ID_LIKE " == *" debian "* ]]; then
			os=debian code=${DEBIAN_CODENAME:-$VERSION_CODENAME}
		fi
		;;
	esac
	[ -n "$os" ] && [[ $code =~ ^[a-z]+$ ]] && echo "$os $code"
	exit 0
)

ts_install() {
	if command -v tailscale >/dev/null; then
		ok "Tailscale is installed"
	else
		local os code key
		read -r os code <<<"$(_ts_distro)"
		if [ -z "$code" ] || ! command -v apt-get >/dev/null; then
			die "setup installs Tailscale on Debian and Ubuntu only: install it as https://tailscale.com/download/linux says, then run this again"
		fi
		need_packages ca-certificates curl
		key=$(mktemp)
		curl -fsSL --proto '=https' --tlsv1.2 -o "$key" "$TS_REPO/$os/$code.noarmor.gpg" ||
			{ rm -f "$key"; die "couldn't fetch Tailscale's package key for $os $code from pkgs.tailscale.com"; }
		put_file "$TS_KEYRING" 644 root:root <"$key"
		rm -f "$key"
		put_file "$TS_LIST" 644 root:root <<<"# Written by cirrusux-setup: Tailscale's own packages.
deb [signed-by=$TS_KEYRING] $TS_REPO/$os $code main"
		# shellcheck disable=SC2034 # need_packages reads it
		APT_REFRESHED=no # the lists don't know the new repository yet
		need_packages tailscale
		command -v tailscale >/dev/null || die "Tailscale's package is installed, but there is no tailscale command"
	fi
	if unit_enabled tailscaled.service && unit_active tailscaled.service; then
		ok "tailscaled starts at boot"
	else
		change "start tailscaled now and at boot" "systemctl disable --now tailscaled" systemctl enable --now tailscaled.service
	fi
}

ts_log_in() {
	local state="" i
	# A tailscaled that has just started doesn't know its state yet.
	for i in $(seq 15); do
		state=$(ts_state)
		case "$state" in "" | NoState | Starting) [ "$i" = 15 ] || sleep 1 ;; *) break ;; esac
	done
	if [ "$state" = Running ]; then
		ok "logged in to Tailscale as $(ts_login)"
		return 0
	fi
	[ -n "$state" ] || die "tailscaled doesn't answer: see 'journalctl -u tailscaled'"
	if [ "$state" = Stopped ]; then
		change "connect to Tailscale (it was switched off)" "tailscale down" tailscale up --timeout=60s
	else
		say ""
		say "  Tailscale prints a link next. Open it in a browser on any device and sign in"
		say "  (or make a free account): that adds $(short_host) to your tailnet. Setup carries"
		say "  on by itself once it has joined, and waits up to $TS_LOGIN_WAIT."
		change "log in to Tailscale" "tailscale logout" _ts_up
	fi
	state=$(ts_state)
	[ "$state" = Running ] || die "this machine isn't connected to Tailscale (${state:-no answer})"
	say "  Joined as $(ts_self_dns)."
}

_ts_up() {
	local args=(--timeout="$TS_LOGIN_WAIT")
	# The QR code is for a phone, when this is typed at the machine itself.
	if [ -t 2 ] && tailscale up --help 2>&1 | grep -q -- '--qr'; then args+=(--qr); fi
	tailscale up "${args[@]}" ||
		die "not logged in to Tailscale. Try again with: sudo cirrusux-setup tailscale"
}

# ts_settings brings host.env in line on a machine that was set up without
# Tailscale. The firewall's change waits for its own confirmation.
ts_settings() {
	[ -f "$CONFIG" ] || return 0
	if [ "${NET_TAILSCALE:-yes}" = no ]; then
		_env_change "$CONFIG" "set NET_TAILSCALE=yes in host.env" NET_TAILSCALE=yes
	fi
	if [ "${FIREWALL_TAILSCALE:-yes}" = no ] && [[ " $HOST_MODULES " == *" firewall "* ]]; then
		_env_change "$CONFIG" "set FIREWALL_TAILSCALE=yes in host.env" FIREWALL_TAILSCALE=yes
		warn "the firewall still keeps your tailnet out. Let it in with: sudo cirrusux-setup apply firewall, then sudo cirrusux-setup firewall-confirm"
	fi
}

# ts_publish turns on `tailscale serve` for a machine that is already set
# up, and lets the login this machine joined with into the panel when no login
# does yet: the panel is for one person, so a second is never added.
ts_publish() {
	local env=$ROOT/etc/cirrusux/gateway.env login users
	if [ ! -f "$CONFIG" ] || [ ! -f "$env" ]; then
		say "CirrusUX isn't set up here yet: run sudo cirrusux-setup init"
		return 0
	fi
	if [ "$(_env_get "$env" CIRRUS_AUTH)" = header ]; then
		say "The panel signs people in through your reverse proxy (CIRRUS_AUTH=header), so it isn't published on the tailnet."
		return 0
	fi
	if [ "${CIRRUS_TAILSCALE_SERVE:-no}" != yes ]; then
		_env_change "$CONFIG" "set CIRRUS_TAILSCALE_SERVE=yes in host.env" CIRRUS_TAILSCALE_SERVE=yes
	fi
	login=$(ts_login)
	users=$(_env_get "$env" CIRRUS_ALLOWED_USERS)
	[[ $users != *"<"* ]] || users=""
	# A machine that joined with a tag has no person's login to let in.
	if [ -n "${users//[ ,]/}" ]; then
		if [[ $login == *@* ]] && [[ ",${users// /,}," != *",$login,"* ]]; then
			warn "this machine is on Tailscale as $login, but the panel is for one person and opens for ${users%%[ ,]*}. If you are $login, put that login in CIRRUS_ALLOWED_USERS in $env instead and restart cirrusux-gateway"
		fi
	elif [[ $login == *@* ]]; then
		_env_change "$env" "let $login sign in to the panel (CIRRUS_ALLOWED_USERS in gateway.env)" \
			"CIRRUS_ALLOWED_USERS=$login"
		if unit_active cirrusux-gateway.service; then
			change "restart cirrusux-gateway (new sign-in)" "—" restart_unit cirrusux-gateway.service
		fi
	fi
	"$HERE/cirrusux-setup" apply cirrusux
	if ts_serving; then say "The panel's address on your tailnet: https://$(ts_self_dns)/"; fi
}

setup_tailscale() {
	local only=no a
	for a; do
		case "$a" in --login-only) only=yes ;; *) die "tailscale [--login-only]" ;; esac
	done
	if is_runit; then
		die "without systemd, setup leaves Tailscale to you: install and start it the way this machine starts its services"
	fi
	ts_install
	ts_log_in
	[ "$only" = no ] || return 0
	ts_settings
	[ "${CIRRUS_ROLE:-single}" = server ] || ts_publish
}
