# shellcheck shell=bash
# `cirrusux-setup init`: a few questions, answered with what this machine
# already says where it can (time zone, Tailscale login, wired card), then
# host.env is written and, once you agree, applied. Two answers act at once,
# and say so: setting up Tailscale (the next questions need its login) and
# making a backup key (which installs age). What comes after applying is in
# init-next.sh. Sourced by cirrusux-setup. Answers are read from standard input, so it can be scripted:
#   printf '1\n\n\n...' | cirrusux-setup init -y
#
# Every setting it writes is in host.env.example and CONFIG.md; edit
# host.env afterwards and apply again to change one.

# _ask VAR QUESTION [DEFAULT]: read one answer; Enter takes the default.
_ask() {
	local __v=$1 __q=$2 __def=${3:-} __a=""
	if [ -n "$__def" ]; then __q="$__q [$__def]"; fi
	printf '%s ' "$__q" >&2
	IFS= read -r __a || true
	[ -t 0 ] || printf '%s\n' "$__a" >&2
	__a=${__a:-$__def}
	printf -v "$__v" '%s' "$__a"
}

# _yes QUESTION DEFAULT(y|n): true for yes.
_yes() {
	local __yn __hint=y/N
	[ "$2" = y ] && __hint=Y/n
	_ask __yn "$1 ($__hint)"
	__yn=${__yn:-$2}
	case "$__yn" in y | Y | yes | Yes) return 0 ;; *) return 1 ;; esac
}

# _ask_ok VAR CHECK WRONG QUESTION [DEFAULT]: ask until CHECK accepts the
# answer. A script's answers can't be asked for again, so there it stops.
_ask_ok() {
	local __check=$2 __wrong=$3
	while true; do
		_ask "$1" "$4" "${5:-}"
		"$__check" "${!1}" && return 0
		[ -t 0 ] || die "$__wrong: ${!1}"
		say "That's $__wrong. Try again."
	done
}
_ok_role() { [[ $1 =~ ^([123]|single|server|gateway)$ ]]; }
_ok_tz() { [[ $1 =~ ^[A-Za-z0-9_+/-]+$ ]] && [ -e "$ROOT/usr/share/zoneinfo/$1" ]; }
_ok_login() { [ -z "$1" ] || [[ $1 =~ ^[A-Za-z0-9._@+-]+$ ]]; }
_ok_name() { [[ $1 =~ ^[A-Za-z0-9.-]+$ ]]; }
_ok_age() { case "$1" in new | none | "") ;; *) [[ $1 =~ ^age1[0-9a-z]{58}$ ]] ;; esac; }
_ok_iface() { [ -z "$1" ] || { [[ $1 =~ ^[A-Za-z0-9._-]+$ ]] && [ -e "$ROOT/sys/class/net/$1" ]; }; }
_ok_media() { valid_path "$1" && { [ "$1" = /srv/media ] || [ -d "$ROOT$1" ]; }; }
_ok_features() {
	local f
	for f in $1; do [[ " all none $_offered " == *" $f "* ]] || return 1; done
}

_detect_tz() {
	local tz=""
	command -v timedatectl >/dev/null && tz=$(timedatectl show -p Timezone --value 2>/dev/null || true)
	[ -n "$tz" ] || tz=$(cat "$ROOT/etc/timezone" 2>/dev/null || true)
	[ -n "$tz" ] || { tz=$(readlink "$ROOT/etc/localtime" 2>/dev/null || true); tz=${tz#*zoneinfo/}; }
	echo "${tz:-UTC}"
}

# _detect_iface: the interface of the IPv4 default route.
_detect_iface() {
	awk '$2 == "00000000" { print $1; exit }' "${PROC_NET_ROUTE:-/proc/net/route}" 2>/dev/null || true
}

setup_init() {
	local yes=no any=no a
	for a; do
		case "$a" in -y) yes=yes ;; --any-system) any=yes ;; *) die "init [-y] [--any-system]" ;; esac
	done
	if [ -z "${NO_CHOWN:-}" ] && [ "$(id -u)" -ne 0 ]; then
		die "run as root (sudo cirrusux-setup init)"
	fi
	if [ "$any" = yes ]; then system_warn; else system_need; fi
	say "Setting up CirrusUX on $(short_host). Press Enter to take the answer in [brackets]."
	if [ -f "$CONFIG" ]; then
		say "$CONFIG already exists."
		_yes "Replace it? The old one is kept as $(basename "$CONFIG").bak-$STAMP" n || { say "Left as it is."; return 0; }
	fi

	local role
	say ""
	say "How will CirrusUX run here?"
	say "  1) single: everything on this machine, which stays on (the simplest)"
	say "  2) server: this machine sleeps when idle; the panel runs on another, always-on machine"
	say "  3) gateway: that always-on machine, for a split setup"
	local def=1
	is_runit && def=3
	_ask_ok a _ok_role "not 1, 2 or 3" "Choose 1, 2 or 3:" "$def"
	case "$a" in 1 | single) role=single ;; 2 | server) role=server ;; *) role=gateway ;; esac
	if is_runit && [ "$role" != gateway ]; then
		die "without systemd only the gateway side runs (3)"
	fi

	# Running already: whatever this changes, the panel is set up and in use.
	local new=yes
	if unit_active cirrusux-gateway.service || unit_active cirrusux-agent.service; then new=no; fi

	local tz login="" server_name="" serve=no local_access=no iface="" age="" apps=no security=no
	local ts=no media="" media_ids="" media_user="" features=""
	_ask_ok tz _ok_tz "not a time zone (they look like Europe/London; 'timedatectl list-timezones' lists them)" "Time zone:" "$(_detect_tz)"

	_init_tailscale "$role"
	if [ "$role" != server ]; then
		if [ "$ts" = yes ]; then
			_ask_ok login _ok_login "not one login (letters, digits and . _ @ + - only)" \
				"Your Tailscale login, the only one that opens the panel (Enter takes the one in brackets):" "$(ts_login)"
			[ -z "$login" ] || { _yes "Publish the panel on your tailnet with tailscale serve?" y && serve=yes; }
		fi
		local def_local=n too=" too" needs=" (no Tailscale needed)"
		[ "$serve" = yes ] || def_local=y
		[ "$ts" = yes ] || too="" needs=""
		_yes "Open the panel straight from your local network$too, with a password of its own$needs?" "$def_local" && local_access=yes
		if [ "$serve" = no ] && [ "$local_access" = no ] && [ -z "$login" ]; then
			_ask_ok login _ok_login "not one login (letters, digits and . _ @ + - only)" \
				"Then your own reverse proxy signs people in. Your login there, the only one that opens the panel:"
			[ -n "$login" ] || die "someone has to be able to sign in: use Tailscale, the local network, or a reverse proxy's login"
		fi
	fi
	if [ "$role" = gateway ]; then
		_ask_ok server_name _ok_name "not a machine name" "The server's Tailscale name:" "homeserver"
	fi
	if [ "$role" != gateway ]; then
		_yes "Install apps from CirrusStore (Podman)?" y && apps=yes
		[ "$apps" = no ] || _init_media
		[ "$apps" = no ] || _init_media_user
		_yes "Add fail2ban for SSH and a weekly virus scan?" y && security=yes
		_init_backup_key
	fi
	if [ "$role" = server ]; then
		_ask_ok iface _ok_iface "not a network card here (ip link lists them)" \
			"The wired network card the server is woken on:" "$(_detect_iface)"
	fi
	_init_features "$role"

	local mods="base cirrusux network"
	[ -z "$age" ] || mods="$mods backup"
	[ "$security" = no ] || mods="$mods security"
	[ "$role" = gateway ] || mods="$mods disks"
	[ "$apps" = no ] || mods="$mods apps store" # store: the official catalogue
	[ "$role" != server ] || mods="$mods sleep"
	[ -z "$features" ] || mods="$mods features"

	local tmp
	tmp=$(mktemp)
	{
		echo "# /etc/cirrusux/host.env, written by cirrusux-setup init on $(date +%F)."
		echo "# Every setting is in host.env.example and docs/CONFIG.md. After a change:"
		echo "# sudo cirrusux-setup check, then apply. The firewall is a"
		echo "# module too: docs/INSTALL.md, \"The firewall\"."
		echo "HOST_MODULES=\"$mods\""
		echo "HOST_TZ=$tz"
		echo "CIRRUS_ROLE=$role"
		[ -z "$login" ] || echo "CIRRUS_ALLOWED_USERS=\"$login\""
		[ -z "$server_name" ] || echo "CIRRUS_SERVER_NAME=$server_name"
		[ "$serve" = no ] || echo "CIRRUS_TAILSCALE_SERVE=yes"
		[ "$local_access" = no ] || echo "CIRRUS_LOCAL=yes"
		[ "$ts" = yes ] || echo "NET_TAILSCALE=no"
		[ -z "$media" ] || [ "$media" = /srv/media ] || echo "APPS_MEDIA_ROOTS=\"$media\""
		[ -z "$media_ids" ] || printf 'APPS_MEDIA_UID=%s\nAPPS_MEDIA_GID=%s\n' "${media_ids%:*}" "${media_ids#*:}"
		[ -z "$media_user" ] || echo "APPS_MEDIA_USERS=\"$media_user\""
		[ -z "$features" ] || echo "CIRRUS_FEATURES=\"$features\""
		[ -z "$iface" ] || echo "NET_WOL_IFACE=$iface"
		[ -z "$age" ] || echo "BACKUP_AGE_RECIPIENT=$age"
	} >"$tmp"
	mkdir -p "$(dirname "$CONFIG")"
	[ ! -e "$CONFIG" ] || cp -a "$CONFIG" "$CONFIG.bak-$STAMP"
	install -m 600 "$tmp" "$CONFIG"
	[ -n "${NO_CHOWN:-}" ] || chown root:root "$CONFIG"
	rm -f "$tmp"
	MODULE=init log_line "init: wrote $CONFIG ($role: $mods) — undo: restore $CONFIG.bak-$STAMP or remove it"
	[ "$new" = no ] || MODULE=init open_window
	say ""
	say "Wrote $CONFIG:"
	sed -n '/^[A-Z]/s/^/  /p' "$CONFIG"
	say ""

	local rc=0
	"$HERE/cirrusux-setup" check || rc=$?
	[ "$rc" = 0 ] || [ "$rc" = 2 ] || die "the check failed; nothing applied"
	if [ "$rc" = 2 ]; then
		if [ "$yes" = yes ] || _yes "Apply these changes now?" y; then
			"$HERE/cirrusux-setup" apply
		else
			say "Not applied. When ready: sudo cirrusux-setup apply"
			return 0
		fi
	fi
	_init_next "$role" "$serve" "$local_access" "$ts" "$new"
}

# The longer questions. Each sets setup_init's own variables.

# _init_tailscale ROLE: use the Tailscale that's here, or install it and log
# in, now rather than with the rest: the next questions need its login, and
# it asks first. Sets ts.
_init_tailscale() {
	local why="reach the panel privately from anywhere, over HTTPS"
	[ "$1" = single ] || why="connect the two machines, and reach the panel privately from anywhere"
	if [ "$(ts_state)" = Running ]; then
		ts=yes
		say "Tailscale is connected here, as $(ts_login)."
		return 0
	fi
	if is_runit; then
		warn "Tailscale isn't connected. Without systemd, setup leaves it to you: see docs/INSTALL.md, \"Sign-in\""
		return 0
	fi
	say ""
	say "Tailscale lets you $why."
	say "Saying yes installs it now, if it's missing, and shows a link to log in with."
	_yes "Set up Tailscale?" y || return 0
	while ! "$HERE/cirrusux-setup" tailscale --login-only; do
		[ -t 0 ] && _yes "That didn't work. Try again?" y && continue
		warn "carrying on without Tailscale. Later: sudo cirrusux-setup tailscale"
		return 0
	done
	ts=yes
}

# _init_media: the folder apps get media from, and its owner's IDs, so what
# apps write matches the rest. Sets media and media_ids.
_init_media() {
	_ask_ok media _ok_media "not a folder here (an absolute path, no spaces)" \
		"The folder your media is in, for apps (/srv/media is made if it's missing):" /srv/media
	[ -d "$ROOT$media" ] || return 0
	media_ids=$(stat -c '%u:%g' "$ROOT$media")
	[[ $media_ids =~ ^[1-9][0-9]{3,}:[1-9][0-9]{3,}$ ]] || media_ids=""
}

# _init_media_user: the account that runs setup with sudo is the one that
# adds files to the media, over SFTP for one. Sets media_user for the
# /srv/media setup makes; a folder with an owner of its own is left to them.
_init_media_user() {
	local u=${SUDO_USER:-}
	[ "$media" = /srv/media ] && [ -z "$media_ids" ] || return 0
	[[ $u =~ ^[a-z_][a-z0-9_-]*$ ]] && [ "$(id -u "$u" 2>/dev/null || echo 0)" -ge 1000 ] || return 0
	media_user=$u
	say "$u will be able to add files to $media, over SFTP too (APPS_MEDIA_USERS in host.env)."
}

# _init_backup_key: a public key to encrypt backups to. Sets age.
_init_backup_key() {
	local def=none
	[ -t 0 ] && def=new
	say "Back up the system every night, encrypted? That needs an age key. Type new to make one"
	say "here (you're shown the private half once, to keep), paste a public key of your own (age1…),"
	_ask_ok age _ok_age "not an age public key" "or type none for no backups:" "$def"
	case "$age" in
	none) age="" ;;
	new)
		age=""
		_new_backup_key || warn "no backups for now. Later: put a public key in BACKUP_AGE_RECIPIENT, add backup to HOST_MODULES, and apply"
		;;
	esac
}

# _new_backup_key makes the key pair in memory and shows the private half on
# a screen of its own, which leaves nothing in the scrollback. It's never
# written to a file, a log or a command line, and backups are only switched
# on once its end is typed back, as proof that it was kept: without it they
# could never be opened.
_new_backup_key() {
	local pair secret public typed i
	[ -t 0 ] || { warn "a new backup key can only be shown in a terminal"; return 1; }
	MODE=apply MODULE=backup need_packages age
	pair=$(age-keygen 2>/dev/null) || { warn "age-keygen didn't make a key"; return 1; }
	secret=$(grep -o '^AGE-SECRET-KEY-1[0-9A-Z]*' <<<"$pair") || return 1
	public=$(sed -n 's/^# public key: //p' <<<"$pair")
	[[ $public =~ ^age1[0-9a-z]{58}$ ]] || return 1
	printf '\033[?1049h\033[H' >&2
	printf '%s\n' "The private key for this machine's backups:" "" "  $secret" "" \
		"Save it in your password manager now, not on this machine. It is shown only once:" \
		"nobody can open the backups without it, and setup doesn't keep it." "" >&2
	for i in 1 2 3; do
		IFS= read -r -p "Once it's saved, type its last 6 characters: " typed || typed=""
		[ "${typed^^}" != "${secret: -6}" ] || break
		typed=""
		[ "$i" = 3 ] || echo "Those aren't its last 6 characters." >&2
	done
	printf '\033[?1049l' >&2
	[ -n "$typed" ] || { warn "the key wasn't confirmed, so it was thrown away"; return 1; }
	age=$public
	say "Backups will be encrypted to $public"
}

# _init_features ROLE: the pages that are off unless someone wants them.
# Sets features.
_init_features() {
	local _offered f all=""
	case "$1" in
	single) _offered="git builds terminal accounts files network" ;;
	server) _offered="builds accounts files network" ;;
	gateway) _offered="git terminal" ;;
	esac
	[ "$apps" != no ] || _offered=${_offered/builds /} # builds run in the apps' containers
	say ""
	say "Optional pages, off unless you name them:"
	for f in $_offered; do
		case "$f" in
		git) say "  git       keep Git repositories here" ;;
		builds) say "  builds    build and test those repositories in containers" ;;
		terminal) say "  terminal  SSH and SFTP to the server in the browser" ;;
		accounts) say "  accounts  manage login accounts, SSH keys and file transfer" ;;
		files) say "  files     the file manager: browse, upload, move and delete files" ;;
		network) say "  network   change DNS and Tailscale settings" ;;
		esac
	done
	_ask_ok features _ok_features "not a list of those names" "Which ones (space-separated, or all; Enter for none)?"
	[[ " $features " != *" all "* ]] || features=$_offered
	if [ "$1" = single ] && [[ " $features " == *" builds "* && " $features " != *" git "* ]]; then
		features="git $features" # builds needs the repositories
	fi
	# In a fixed order, each once ("none" is no page's name).
	for f in git builds terminal accounts files network; do
		[[ " $features " != *" $f "* ]] || all="$all $f"
	done
	features=${all# }
}
