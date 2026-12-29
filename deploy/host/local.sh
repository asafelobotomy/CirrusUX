# shellcheck shell=bash
# The panel's local address (CIRRUS_LOCAL): switching it on, its password, and
# where to open it. Sourced by cirrusux-setup.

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
		warn "the panel has no home network password yet: run 'sudo cirrusux-setup panel-passwd' to choose one"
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

# panel_passwd (`cirrusux-setup panel-passwd`) asks for the home network
# password, which opens the panel's local address, twice (one that is too
# short is refused at once), and has the gateway store its hash in its
# data folder as its own user. The password goes to the gateway on standard
# input, never on a command line or into a log. A new one signs everyone
# out of the local address.
panel_passwd() {
	local bin=/usr/local/bin/cirrusux-gateway data pw pw2
	[ -t 0 ] || die "panel-passwd asks for the password: run it in a terminal"
	[ -x "$ROOT$bin" ] || die "the gateway isn't installed here: apply the cirrusux module first (CIRRUS_ROLE=single or gateway)"
	data=$(_cx_data_dir)
	IFS= read -rsp "New home network password, for the panel's local address (at least 12 characters): " pw
	echo
	[ ${#pw} -ge 12 ] || die "it needs at least 12 characters; nothing changed"
	IFS= read -rsp "The same again: " pw2
	echo
	[ "$pw" = "$pw2" ] || die "the two didn't match; nothing changed"
	change "set the panel's home network password" "set another with cirrusux-setup panel-passwd" \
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
