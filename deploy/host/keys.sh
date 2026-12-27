# shellcheck shell=bash
# The keys that lock the secrets CirrusUX stores (docs/SECRETS.md). Sourced
# by cirrusux-setup. Each part (root, gateway, agent) has a key of its own in
# /var/lib/cirrusux-keys, which the helper makes and protects; the services
# get theirs from systemd, or from their run script without it.

# _keys COMMAND...: the release's own helper, which knows these commands
# also while an older one is still installed. Secrets go to it on standard
# input, never on its command line.
_keys() { CIRRUS_KEYS_ROOT=$ROOT "$(release_dir)/bin/cirrusux-helper" keys "$@"; }

# keys_ready: whether this release has a helper that can run here.
keys_ready() { [ -x "$(release_dir)/bin/cirrusux-helper" ]; }

# keys_make PART: its key, once.
keys_make() {
	keys_ready || return 0
	local whose="the $1's"
	[ "$1" != root ] || whose="root's"
	if [ -n "$(_keys where "$1")" ]; then
		ok "$whose key for stored secrets"
	else
		change "make $whose key, which locks the secrets it stores" "—" _keys_make "$1"
	fi
}

_keys_make() {
	_keys make "$1"
	_keys_settle "$1"
}

# _keys_settle PART: see that its new key arrives where it's needed.
_keys_settle() {
	local by path
	read -r by path <<<"$(_keys where "$1")"
	if [ "$1" = root ] || [ "$by" = key ] || [ -z "$path" ] || _keys_arrive "$1" "$path"; then return 0; fi
	# Some containers' systemd says it hands a credential over and doesn't.
	# Better known now than once the service needs it.
	say "    systemd can't hand a credential to a service here, so the key is a file for root instead"
	_keys as-file "$1"
}

# _keys_arrive PART PATH: whether a service would really get this key.
_keys_arrive() {
	# shellcheck disable=SC2016 # for the shell in the unit
	timeout 60 systemd-run --quiet --wait --collect -p User=cirrusux \
		-p "LoadCredentialEncrypted=cirrusux-$1-key:$2" \
		sh -c 'test -s "$CREDENTIALS_DIRECTORY/$1"' sh "cirrusux-$1-key" >/dev/null 2>&1
}

# keys_service PART: let its systemd unit have the key: as a credential, or
# as its standard input, a file systemd opens as root. A unit that names a
# key that isn't there doesn't start, so this is a file of its own, written
# once there is one.
keys_service() {
	keys_ready && ! is_runit || return 0
	local by path how
	read -r by path <<<"$(_keys where "$1")"
	if [ -z "$path" ]; then
		[ "$MODE" = check ] || die "the $1's key wasn't made"
		change "give cirrusux-$1.service its key" "—" true
		return 0
	fi
	how="LoadCredentialEncrypted=cirrusux-$1-key:$path"
	[ "$by" != key ] || how="StandardInput=file:$path"$'\n'"Environment=CIRRUS_KEY_FD=0"
	put_file "/etc/systemd/system/cirrusux-$1.service.d/key.conf" 644 root:root <<EOF
# Written by cirrusux-setup (docs/SECRETS.md).
[Service]
$how
EOF
}

# keys_lock_env PART FILE: lock what an env file holds in the open.
keys_lock_env() {
	keys_ready && [ -f "$ROOT$2" ] || return 0
	local names
	names=$(_keys plain "$ROOT$2") || die "couldn't read $2"
	[ -n "$names" ] || return 0
	change "lock in $2 and its dated copies: $names" "sudo cirrusux-helper keys unlock $1 $2" _keys lock "$1" "$ROOT$2"
}

# keys_lock_router: the same for router.env. The script that reads it is
# shell, so the shell says what its values are. An installed copy of the
# script from before can't open a locked one, so that comes first.
keys_lock_router() {
	keys_ready || return 0
	local f=$ROOT/etc/cirrusux/router.env script=/usr/local/sbin/cirrusux-router-check
	if [ -f "$ROOT$script" ] && [ ! -L "$ROOT$script" ]; then
		put_file "$script" 755 root:root <"$(release_dir)/deploy/gateway/cirrusux-router-check"
	fi
	[ -f "$f" ] || return 0
	local n v
	for n in ROUTER_PASSWORD ROUTER_PROXY; do
		v=$(_router_value "$f" "$n")
		case "$v" in "" | sealed:1:*) continue ;; esac
		# A proxy's address is only a secret when it has a password in it.
		[ "$n" = ROUTER_PASSWORD ] || [[ $v == *@* ]] || continue
		change "lock $n in /etc/cirrusux/router.env" "write it there again" _keys_router "$f" "$n" "$v"
	done
}

_router_value() (
	# shellcheck disable=SC1090 # the settings file
	. "$1" >/dev/null 2>&1 || true
	printf '%s' "${!2:-}"
)

_keys_router() {
	local locked
	locked=$(printf '%s' "$3" | _keys seal root "$2") || die "couldn't lock $2"
	_env_set "$1" "$2" "$locked"
}

# keys_lock_data: what root's side stored in the open: apps' passwords, the
# files apps start from, and the keys of the backups' second place.
keys_lock_data() {
	keys_ready && [ -z "$ROOT" ] || return 0
	local files
	files=$(_keys plain-data) || die "couldn't read the stored secrets"
	[ -n "$files" ] || return 0
	change "lock what is stored in the open: ${files//$'\n'/, }" "sudo cirrusux-helper keys unlock-data -" _keys lock-data
}

# keys_seal PART NAME VALUE: the value as it belongs in an env file.
keys_seal() {
	if keys_ready && [ "$MODE" = apply ] && [ -n "$3" ]; then
		printf '%s' "$3" | _keys seal "$1" "$2" || die "couldn't lock $2"
	else
		printf '%s\n' "$3"
	fi
}

# keys_open PART FILE NAME: a setting's own value.
keys_open() {
	local v
	v=$(_env_get "$2" "$3")
	case "$v" in
	sealed:1:*) printf '%s' "$v" | _keys open "$1" "$3" || die "couldn't open $3 in $2" ;;
	*) printf '%s\n' "$v" ;;
	esac
}

# keys_unlock_all: back to what a release from before stored secrets were
# locked can read. It fails when any of them can't be opened.
keys_unlock_all() {
	local env data f=$ROOT/etc/cirrusux/router.env n v
	for env in gateway agent; do
		[ -f "$ROOT/etc/cirrusux/$env.env" ] || continue
		_keys unlock "$env" "$ROOT/etc/cirrusux/$env.env" || return 1
	done
	if [ -f "$f" ]; then
		for n in ROUTER_PASSWORD ROUTER_PROXY; do
			v=$(_router_value "$f" "$n")
			[[ $v == sealed:1:* ]] || continue
			v=$(printf '%s' "$v" | _keys open root "$n") || return 1
			_env_set "$f" "$n" "'${v//\'/\'\\\'\'}'"
		done
	fi
	[ -z "$ROOT" ] || return 0
	data=$(_env_get /etc/cirrusux/gateway.env CIRRUS_DATA_DIR)
	data=${data:-/var/lib/cirrusux-gateway}
	[ -d "$data" ] || data=-
	_keys unlock-data "$data"
}

# keys_restore FOLDER (`cirrusux-setup restore-keys`): put back the keys an
# unpacked backup holds, on this machine or the one that takes its place.
keys_restore() {
	local dir=${1:-} d part parts
	[ -n "$dir" ] || die "restore-keys FOLDER: the folder the backup was unpacked in"
	for d in "$dir" "$dir/run/cirrusux-backup-keys"; do
		if [ -f "$d/root.key" ] || [ -f "$d/gateway.key" ] || [ -f "$d/agent.key" ]; then
			parts=$(_keys import "$d") || die "the keys weren't put back"
			for part in $parts; do _keys_settle "$part"; done
			say "Put back the keys of: $parts"
			log_line "restore-keys: $parts"
			"$HERE/cirrusux-setup" apply cirrusux
			for part in gateway agent; do
				! unit_active "cirrusux-$part.service" || restart_unit "cirrusux-$part.service"
			done
			say "Delete the unpacked backup when you're done: its keys open everything in it."
			return 0
		fi
	done
	die "there are no keys in $dir or in $dir/run/cirrusux-backup-keys"
}

# stop_unit UNIT: until it is started again, or the machine is.
stop_unit() {
	if is_runit; then
		sv down "$ROOT$SV_LINKS/$(sv_name "$1")"
		return
	fi
	systemctl stop "$1"
}
