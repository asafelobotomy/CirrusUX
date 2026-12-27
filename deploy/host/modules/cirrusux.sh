# shellcheck shell=bash
# CirrusUX itself: binaries, units, sudoers rule and config files.
#
# Settings (host.env):
#   CIRRUS_ROLE=single        single: gateway and agent here; server: the agent
#                             side of a split setup; gateway: the gateway side
#   CIRRUS_ACTIONS=yes        no: the sudoers rule allows reads only, and the
#                             panel can't upgrade CirrusUX on a gateway machine
#   CIRRUS_SERVER_NAME=       written into a new gateway.env (default: host name)
#   CIRRUS_ALLOWED_USERS=     written into a new gateway.env
#   CIRRUS_RELEASE=           folder holding bin/ and deploy/ (default: this checkout)
#   CIRRUS_TAILSCALE_SERVE=no yes: publish the panel on the tailnet with
#                             `tailscale serve` (https://<this machine>.<tailnet>.ts.net/)
#   CIRRUS_LOCAL=no           yes: also open the panel straight from the local
#                             network, https://<this machine>:CIRRUS_LOCAL_PORT/,
#                             with a password of its own (no Tailscale needed).
#                             Set it with `sudo cirrusux-setup panel-passwd`
#   CIRRUS_LOCAL_PORT=8443    the port for that
#
# Without systemd (runit, see lib.sh's init_system) only the gateway role
# runs: it installs the runit service in /etc/sv/cirrusux-gateway and links
# it into /etc/service ($SVDIR), where runsvdir starts it.
#
# Config files are created once and then left alone: edit them by hand.
# Services start only when no placeholder (<…>) is left in their config.

module_cirrusux() {
	local role=${CIRRUS_ROLE:-single} rel
	rel=$(release_dir)
	case "$role" in single | server | gateway) ;; *) die "CIRRUS_ROLE must be single, server or gateway" ;; esac
	if is_runit && [ "$role" != gateway ]; then
		die "CIRRUS_ROLE=$role needs systemd (the agent's side uses its sockets and jobs); without it only CIRRUS_ROLE=gateway runs"
	fi
	[ -d "$rel/bin" ] || die "no binaries in $rel/bin: run make build, or set CIRRUS_RELEASE"
	id cirrusux >/dev/null 2>&1 || [ "$MODE" = check ] || die "the cirrusux user is missing: apply the base module first"

	local token=""
	if [ "$role" = single ] && [ ! -e "$ROOT/etc/cirrusux/gateway.env" ] && [ ! -e "$ROOT/etc/cirrusux/agent.env" ]; then
		# Both sides are new here: they share a fresh token.
		token=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
	fi

	local before=$CHANGES units_before
	if [ "$role" != gateway ]; then
		put_file /usr/local/bin/cirrusux-agent 755 root:root <"$rel/bin/cirrusux-agent"
		put_file /usr/local/sbin/cirrusux-helper 755 root:root <"$rel/bin/cirrusux-helper"
		put_file /usr/local/sbin/cirrusux-dockerfilter 755 root:root <"$rel/bin/cirrusux-dockerfilter"
	fi
	if [ "$role" != server ]; then
		put_file /usr/local/bin/cirrusux-gateway 755 root:root <"$rel/bin/cirrusux-gateway"
	fi
	local binaries_changed=$((CHANGES - before))
	# The command line tool (docs/CLI.md). No service runs it, so a new one
	# restarts nothing. A release before it, put back by a rollback, has none.
	if [ -f "$rel/bin/cirrusux" ]; then
		put_file /usr/local/bin/cirrusux 755 root:root <"$rel/bin/cirrusux"
	fi
	if [ "$role" = gateway ]; then
		# Also without the rule below: root's own scripts here (the router
		# check, a backup) open stored secrets with it.
		put_file /usr/local/sbin/cirrusux-helper 755 root:root <"$rel/bin/cirrusux-helper"
		is_runit || _cx_gateway_upgrade "$rel"
	fi
	# So `sudo cirrusux-setup …`, as setup's own messages say, works anywhere.
	put_link /usr/local/sbin/cirrusux-setup "$rel/deploy/host/cirrusux-setup"

	keys_make root
	[ "$role" = server ] || keys_make gateway
	[ "$role" = gateway ] || keys_make agent

	units_before=$CHANGES
	local u
	local filter_units=$CHANGES
	if [ "$role" != gateway ]; then
		for u in cirrusux-agent.service cirrusux-dockerfilter.service cirrusux-dockerfilter.socket; do
			put_file "/etc/systemd/system/$u" 644 root:root <"$rel/deploy/server/$u"
		done
		filter_units=$((CHANGES - filter_units))
		_cx_sudoers "$rel/deploy/server/sudoers-cirrusux"
	fi
	if [ "$role" != server ] && is_runit; then
		local svc_before=$CHANGES
		put_file "$SV_DIR/cirrusux-gateway/run" 755 root:root <"$rel/deploy/gateway/runit/run"
		put_file "$SV_DIR/cirrusux-gateway/log/run" 755 root:root <"$rel/deploy/gateway/runit/log/run"
		# runsv reads run afresh at each start; a changed one counts on restart.
		if [ "$CHANGES" -ne "$svc_before" ] && unit_active cirrusux-gateway.service; then
			change "restart cirrusux-gateway (new run script)" "—" restart_unit cirrusux-gateway.service
		fi
	elif [ "$role" != server ]; then
		put_file /etc/systemd/system/cirrusux-gateway.service 644 root:root <"$rel/deploy/gateway/cirrusux-gateway.service"
	fi
	if [ $((CHANGES - units_before)) -gt 0 ] && ! is_runit; then
		change "reload systemd units" "—" systemctl daemon-reload
	fi
	# Changed filter units take effect, and a failed socket recovers, only
	# when the socket restarts.
	if [ "$role" != gateway ] && [ "$filter_units" -gt 0 ] && unit_enabled cirrusux-dockerfilter.socket; then
		change "restart cirrusux-dockerfilter.socket" "—" systemctl restart cirrusux-dockerfilter.socket
	fi

	_cx_configs "$role" "$rel" "$token"
	_cx_keys "$role" "$binaries_changed"

	if [ "$role" != gateway ]; then
		_cx_service /etc/cirrusux/agent.env cirrusux-dockerfilter.socket cirrusux-agent.service
	fi
	if [ "$role" != server ]; then
		[ "${CIRRUS_LOCAL:-no}" != yes ] || _cx_local
		_cx_service /etc/cirrusux/gateway.env cirrusux-gateway.service
		[ "${CIRRUS_TAILSCALE_SERVE:-no}" != yes ] || _cx_serve
	fi
	if [ "$binaries_changed" -gt 0 ]; then
		_cx_restart "$role"
	fi
}

# _cx_keys hands the services their keys and locks what is still stored in
# the open. A service restarts for it, unless it will anyway because its
# program is new.
_cx_keys() {
	local part before=$CHANGES
	for part in gateway agent; do
		case "$1/$part" in server/gateway | gateway/agent) continue ;; esac
		before=$CHANGES
		keys_service "$part"
		if [ "$CHANGES" -ne "$before" ]; then
			change "reload systemd units" "—" systemctl daemon-reload
		fi
		keys_lock_env "$part" "/etc/cirrusux/$part.env"
		if [ "$CHANGES" -ne "$before" ] && [ "$2" -eq 0 ] && unit_active "cirrusux-$part.service"; then
			change "restart cirrusux-$part.service (its key)" "—" restart_unit "cirrusux-$part.service"
		fi
	done
	[ "$1" = server ] || keys_lock_router
	[ "$1" = gateway ] || keys_lock_data
}

# _cx_sudoers checks the rule with visudo before it goes anywhere near
# /etc/sudoers.d: a broken file there locks sudo out entirely.
_cx_sudoers() {
	local src=$1 dest=${2:-/etc/sudoers.d/cirrusux} tmp
	tmp=$(mktemp)
	if [ "${CIRRUS_ACTIONS:-yes}" = no ]; then
		sed 's/NOPASSWD: CIRRUS_READ, .*$/NOPASSWD: CIRRUS_READ/' "$src" >"$tmp"
	else
		cp "$src" "$tmp"
	fi
	# The agent reaches the helper through sudo, which a minimal install
	# (a root password and no sudo user) doesn't have.
	need_packages sudo
	if ! command -v visudo >/dev/null; then
		[ "$MODE" = check ] && { rm -f "$tmp"; return 0; }
		die "visudo is missing although sudo was just installed"
	fi
	visudo -cqf "$tmp" || die "visudo rejects $src; nothing changed"
	put_file "$dest" 440 root:root <"$tmp"
	rm -f "$tmp"
}

# _cx_gateway_upgrade: on a split setup's gateway machine, the one rule
# that lets the panel upgrade CirrusUX here or put the
# release before back (the helper runs `cirrusux-setup upgrade`/`rollback`
# as a job). The server has both already. It needs systemd for the job, so
# a runit gateway is upgraded at a terminal.
_cx_gateway_upgrade() {
	local rel=$1 dest=/etc/sudoers.d/cirrusux-upgrade
	if [ "${CIRRUS_ACTIONS:-yes}" = no ]; then
		if [ -e "$ROOT$dest" ]; then
			change "remove $dest (CIRRUS_ACTIONS=no)" "set CIRRUS_ACTIONS=yes and apply again" rm -f "$ROOT$dest"
		else
			ok "the panel can't upgrade CirrusUX here (CIRRUS_ACTIONS=no)"
		fi
		return 0
	fi
	_cx_sudoers "$rel/deploy/gateway/sudoers-cirrusux-upgrade" "$dest"
}

_cx_configs() {
	local role=$1 rel=$2 token=$3 name text locked
	name=${CIRRUS_SERVER_NAME:-$(short_host)}
	if [ "$role" != gateway ]; then
		put_once /etc/cirrusux/helper.env 644 root:root <"$rel/deploy/server/helper.env.example"
		# The wake card from host.env, so the agent reports that card's MAC.
		local ex=$rel/deploy/server/agent.env.example
		locked=$(_cx_token agent "$token")
		text=$(if [ -n "${NET_WOL_IFACE:-}" ]; then sed 's/^#CIRRUS_WAKE_IFACE=/CIRRUS_WAKE_IFACE=/' "$ex"; else cat "$ex"; fi |
			fill_values "CIRRUS_AGENT_TOKEN=$locked" "CIRRUS_WAKE_IFACE=${NET_WOL_IFACE:-}")
		put_once /etc/cirrusux/agent.env 600 cirrusux:cirrusux <<<"$text"
	fi
	if [ "$role" != server ]; then
		local setup=split users=${CIRRUS_ALLOWED_USERS:-<your login>}
		[ "$role" = single ] && setup=single
		# The local address's password is enough to sign in with: no logins needed.
		[ "${CIRRUS_LOCAL:-no}" != yes ] || users=${CIRRUS_ALLOWED_USERS:-}
		locked=$(_cx_token gateway "$token")
		text=$(fill_values "CIRRUS_AGENT_TOKEN=$locked" "CIRRUS_SERVER_NAME=$name" "CIRRUS_SETUP=$setup" \
			"CIRRUS_ALLOWED_USERS=$users" <"$rel/deploy/gateway/gateway.env.example")
		put_once /etc/cirrusux/gateway.env 600 cirrusux:cirrusux <<<"$text"
		_cx_gateway_data
	fi
}

# _cx_token PART TOKEN: the token both sides share, locked with the part's
# own key.
_cx_token() { if [ -n "$2" ]; then keys_seal "$1" CIRRUS_AGENT_TOKEN "$2"; else echo "<set in env>"; fi; }

# _cx_gateway_data moves an older gateway's files out of /var/lib/cirrusux,
# which belongs to root, into its own folder (CIRRUS_DATA_DIR's default).
_cx_gateway_data() {
	local env="$ROOT/etc/cirrusux/gateway.env" f moved=()
	if grep -qx 'CIRRUS_DATA_DIR=/var/lib/cirrusux' "$env" 2>/dev/null; then
		change "point CIRRUS_DATA_DIR at /var/lib/cirrusux-gateway in gateway.env" \
			"set CIRRUS_DATA_DIR=/var/lib/cirrusux in gateway.env" _cx_new_data_dir "$env"
	fi
	for f in snapshot.json ui.json ui-history audit.jsonl digest.json updates.json assistant-usage.json wallpaper.bin wallpaper.json; do
		[ -e "$STATE_DIR/$f" ] && [ ! -e "$ROOT/var/lib/cirrusux-gateway/$f" ] && moved+=("$f")
	done
	[ ${#moved[@]} -eq 0 ] && return 0
	change "move the gateway's files to /var/lib/cirrusux-gateway: ${moved[*]}" "move them back to /var/lib/cirrusux" \
		_cx_move_data "${moved[@]}"
}

_cx_new_data_dir() {
	backup "$1"
	local tmp
	tmp=$(mktemp)
	fill_values "CIRRUS_DATA_DIR=/var/lib/cirrusux-gateway" <"$1" >"$tmp"
	cat "$tmp" >"$1" # keeps the file's owner and mode
	rm -f "$tmp"
}

_cx_move_data() {
	local f
	mkdir -p "$ROOT/var/lib/cirrusux-gateway"
	for f; do mv "$STATE_DIR/$f" "$ROOT/var/lib/cirrusux-gateway/"; done
	# systemd (or the runit run script) gives the folder to the gateway's
	# user when it next starts.
	if [ -z "${NO_SYSTEMD:-}" ] && unit_active cirrusux-gateway.service; then restart_unit cirrusux-gateway.service; fi
}

# _cx_service ENVFILE UNIT...: start the units once their config is complete.
_cx_service() {
	local env=$1 u missing=""
	shift
	if [ -f "$ROOT$env" ]; then
		missing=$(placeholders "$ROOT$env")
	elif [ "$MODE" = apply ]; then
		missing="(file missing)"
	fi
	for u in "$@"; do
		if unit_enabled "$u"; then
			ok "$u enabled"
		elif [ -n "$missing" ]; then
			warn "$u stays off until $env is filled in: $missing"
		else
			change "enable and start $u" "$(disable_how "$u")" enable_unit "$u"
		fi
	done
}

_cx_restart() {
	local u units=()
	[ "$1" != gateway ] && units+=(cirrusux-agent.service)
	[ "$1" != server ] && units+=(cirrusux-gateway.service)
	for u in "${units[@]}"; do
		if unit_active "$u"; then
			change "restart $u (new binary)" "install the previous binary and restart" restart_unit "$u"
		fi
	done
	if unit_active cirrusux-dockerfilter.service; then
		change "stop cirrusux-dockerfilter.service (its socket starts the new one)" "—" \
			systemctl stop cirrusux-dockerfilter.service
	fi
}

# _cx_serve publishes the panel on the tailnet over HTTPS, through the
# machine's own tailscaled. Tailscale signs people in. Where tailscale serve
# can proxy to a Unix socket, the panel moves
# onto one (CIRRUS_SOCKET) that only root's tailscaled can open, so no other
# program here can pose as a signed-in person; 127.0.0.1 keeps only the
# agent's routes. Older Tailscale gets 127.0.0.1, as before.
_cx_serve() {
	local env=$ROOT/etc/cirrusux/gateway.env listen sock target
	if ! command -v tailscale >/dev/null; then
		warn "CIRRUS_TAILSCALE_SERVE=yes, but Tailscale isn't installed: run 'sudo cirrusux-setup tailscale'"
		return 0
	fi
	sock=$(_env_get "$env" CIRRUS_SOCKET)
	if [ -z "$sock" ] && [ -f "$env" ]; then
		if tailscale serve --help 2>&1 | grep -q 'unix:'; then
			sock=$CX_SOCKET
			change "serve the panel on $sock, which only tailscaled can open (CIRRUS_SOCKET in gateway.env)" \
				"remove CIRRUS_SOCKET from gateway.env and restart cirrusux-gateway" _cx_socket_on "$env" "$sock"
		else
			warn "this Tailscale can't serve a Unix socket, so the panel stays on 127.0.0.1, where any program on this machine could pose as a signed-in person. Update Tailscale and apply again"
		fi
	fi
	if [ -n "$sock" ]; then
		target=unix:$sock
	else
		listen=$(_env_get "$env" CIRRUS_LISTEN)
		target=http://${listen:-127.0.0.1:8064}
	fi
	if tailscale serve status 2>/dev/null | grep -qF "${target#unix:}"; then
		ok "the panel is on the tailnet (tailscale serve → $target)"
		return 0
	fi
	change "publish the panel on the tailnet: tailscale serve --bg --https=443 $target" \
		"tailscale serve --https=443 off" _cx_serve_on "$target"
}

# Where setup puts the panel's socket (the gateway unit's RuntimeDirectory).
CX_SOCKET=/run/cirrusux-gateway/gateway.sock

_cx_socket_on() {
	backup "$1"
	printf '%s\n' "# Set by cirrusux-setup: the panel is served here, for tailscale serve only." "CIRRUS_SOCKET=$2" >>"$1"
	if unit_active cirrusux-gateway.service; then
		restart_unit cirrusux-gateway.service
	fi
}

# _cx_serve_on TARGET: the first time in a tailnet without HTTPS
# certificates, tailscale prints a link that switches them on and waits, so
# its output is shown, and the wait has an end. It can also print the link
# and leave with success, so what counts is the status afterwards.
_cx_serve_on() {
	local wait=${CIRRUS_SERVE_WAIT:-20}
	if [ -t 1 ]; then
		wait=${CIRRUS_SERVE_WAIT:-600}
		say "    If a link appears below, open it to allow HTTPS in your tailnet. Setup waits for it."
	fi
	timeout --foreground "$wait" tailscale serve --bg --yes --https=443 "$1" </dev/null 2>&1 | sed 's/^/    | /' || true
	tailscale serve status 2>/dev/null | grep -qF "${1#unix:}" ||
		warn "the panel isn't on the tailnet yet: log in to Tailscale (sudo cirrusux-setup tailscale), switch on HTTPS certificates at https://login.tailscale.com/admin/dns, then run 'sudo cirrusux-setup apply cirrusux'"
}

# _cx_local opens the panel on the local network (CIRRUS_LOCAL=yes): the
# gateway serves it over HTTPS on CIRRUS_LOCAL_PORT, behind a password of
# its own, so it works without Tailscale. Turning it off is by hand:
# remove CIRRUS_LOCAL_LISTEN from gateway.env and restart the gateway.
_cx_local() {
	local env=$ROOT/etc/cirrusux/gateway.env port=${CIRRUS_LOCAL_PORT:-8443} cur data
	if ! [[ $port =~ ^[0-9]+$ ]] || ((port < 1024 || port > 65535)); then
		die "CIRRUS_LOCAL_PORT must be a port number from 1024 to 65535"
	fi
	cur=$(_env_get "$env" CIRRUS_LOCAL_LISTEN)
	if [ -n "$cur" ]; then
		ok "the panel is on the local network ($cur)"
	else
		change "open the panel on the local network at https://$(short_host):$port/ with its own password (CIRRUS_LOCAL_LISTEN in gateway.env)" \
			"remove CIRRUS_LOCAL_LISTEN from gateway.env and restart cirrusux-gateway" _cx_local_on "$env" ":$port"
	fi
	data=$(_cx_data_dir)
	if [ ! -s "$ROOT$data/local-password" ]; then
		warn "the panel's local address has no password yet: run 'sudo cirrusux-setup panel-passwd' to choose one"
	fi
}

_cx_local_on() {
	backup "$1"
	printf '%s\n' "# Set by cirrusux-setup (CIRRUS_LOCAL=yes): the panel on the local network, with its own password." "CIRRUS_LOCAL_LISTEN=$2" >>"$1"
	if unit_active cirrusux-gateway.service; then
		restart_unit cirrusux-gateway.service
	fi
}

# _cx_data_dir prints the gateway's data folder, as gateway.env sets it.
_cx_data_dir() {
	local d
	d=$(_env_get "$ROOT/etc/cirrusux/gateway.env" CIRRUS_DATA_DIR)
	echo "${d:-/var/lib/cirrusux-gateway}"
}

# panel_passwd (`cirrusux-setup panel-passwd`) asks for the password of the
# panel's local address, twice, and has the gateway store its hash in its
# data folder as its own user. The password goes to the gateway on standard
# input, never on a command line or into a log. A new one signs everyone
# out of the local address.
panel_passwd() {
	local bin=/usr/local/bin/cirrusux-gateway data pw pw2
	[ -t 0 ] || die "panel-passwd asks for the password: run it in a terminal"
	[ -x "$ROOT$bin" ] || die "the gateway isn't installed here: apply the cirrusux module first (CIRRUS_ROLE=single or gateway)"
	data=$(_cx_data_dir)
	IFS= read -rsp "New password for the panel's local address (at least 12 characters): " pw
	echo
	IFS= read -rsp "The same again: " pw2
	echo
	[ "$pw" = "$pw2" ] || die "the two didn't match; nothing changed"
	[ ${#pw} -ge 12 ] || die "it needs at least 12 characters; nothing changed"
	change "set the password for the panel's local address" "set another with cirrusux-setup panel-passwd" \
		_cx_set_password "$bin" "$data" "$pw"
	grep -q '^CIRRUS_LOCAL_LISTEN=' "$ROOT/etc/cirrusux/gateway.env" 2>/dev/null ||
		warn "the local address isn't on yet: set CIRRUS_LOCAL=yes in host.env and run 'sudo cirrusux-setup apply cirrusux'"
	_cx_local_where
}

_cx_set_password() {
	local bin=$1 data=$2 pw=$3
	install -d -m 700 "$ROOT$data"
	[ -n "${NO_CHOWN:-}" ] || chown cirrusux:cirrusux "$ROOT$data"
	if [ -n "${NO_CHOWN:-}" ]; then
		printf '%s\n' "$pw" | CIRRUS_DATA_DIR=$ROOT$data "$ROOT$bin" -set-password >/dev/null
	elif command -v runuser >/dev/null; then
		printf '%s\n' "$pw" | CIRRUS_DATA_DIR=$data runuser -u cirrusux -- "$bin" -set-password >/dev/null
	else
		printf '%s\n' "$pw" | CIRRUS_DATA_DIR=$data chpst -u cirrusux:cirrusux "$bin" -set-password >/dev/null
	fi
}

# _cx_local_where says where to open the local address, and the
# fingerprint of its self-signed certificate, which the browser shows when
# it warns about it.
_cx_local_where() {
	local listen port ip cert fp
	listen=$(_env_get "$ROOT/etc/cirrusux/gateway.env" CIRRUS_LOCAL_LISTEN)
	[ -n "$listen" ] || return 0
	port=${listen##*:}
	ip=$(hostname -I 2>/dev/null | awk '{print $1}')
	say "Open https://${ip:-$(short_host)}:$port/ from a device on your network."
	cert=$ROOT$(_cx_data_dir)/local-tls/cert.pem
	if [ -f "$cert" ] && command -v openssl >/dev/null; then
		fp=$(openssl x509 -in "$cert" -noout -fingerprint -sha256 2>/dev/null | cut -d= -f2)
		[ -z "$fp" ] || say "Its certificate is self-signed, so the browser warns once. Accept it only if it shows this SHA-256 fingerprint: $fp"
	fi
}
