# shellcheck shell=bash
# What the panel's setup may change on this machine, and for how long.
# Sourced by cirrusux-setup.
#
#   settings [--finish] KEY=VALUE...   change these in host.env and apply the
#                                      modules they belong to. The panel's
#                                      root helper runs it; anything outside
#                                      _set_check's patterns is refused. If a
#                                      module can't be applied, host.env goes
#                                      back. --finish closes the window.
#   panel-setup [--close]              let the panel finish setting this
#                                      machine up, for a week
#
# The window is a time in /var/lib/cirrusux/setup-window. While it's open an
# owner signed in to the panel may switch optional pages on, which gives the
# panel more to do as root, and sign this machine in to Tailscale. init
# opens it on a new machine; an upgrade never does.

SETUP_WINDOW=$STATE_DIR/setup-window
SETUP_WINDOW_DAYS=7

open_window() {
	mkdir -p "$STATE_DIR"
	# Replaced whole, and readable by the panel, which shows it.
	local tmp
	tmp=$(mktemp "$STATE_DIR/.window.XXXXXX")
	echo $(($(date +%s) + SETUP_WINDOW_DAYS * 86400)) >"$tmp"
	chmod 644 "$tmp"
	mv -f "$tmp" "$SETUP_WINDOW"
	log_line "$MODULE: the panel may finish setup for $SETUP_WINDOW_DAYS days — undo: cirrusux-setup panel-setup --close"
}

close_window() {
	[ -e "$SETUP_WINDOW" ] || return 0
	rm -f "$SETUP_WINDOW"
	log_line "$MODULE: closed the panel's setup — undo: cirrusux-setup panel-setup"
}

setup_panel_setup() {
	case "${1:-}" in
	--close)
		close_window
		say "The panel's setup is closed."
		;;
	"")
		open_window
		say "For $SETUP_WINDOW_DAYS days, an owner signed in to the panel can switch optional pages on"
		say "and sign this machine in to Tailscale: Settings, \"Run setup again\"."
		say "To close it before then: sudo cirrusux-setup panel-setup --close"
		;;
	*) die "panel-setup [--close]" ;;
	esac
}

# _set_check KEY VALUE: whether the panel may write this. The helper builds
# the values from fixed choices; this is the second check of the two.
_set_check() {
	local day='(\*-\*-\*|(Mon|Tue|Wed|Thu|Fri|Sat|Sun)(,(Mon|Tue|Wed|Thu|Fri|Sat|Sun))* \*-\*-\*|\*-\*-[0-2][0-9])'
	local one="$day [0-2][0-9]:[0-5][0-9]"
	case "$1" in
	SLEEP_IDLE_MIN) [[ $2 =~ ^(0|15|30|60)$ ]] ;;
	BACKUP_KEEP) [[ $2 =~ ^(0|7|14|30)$ ]] ;;
	BACKUP_SCHEDULE) [[ $2 =~ ^$one(; $one)*$ ]] ;;
	SEC_AV_SCHEDULE) [[ $2 == off || $2 =~ ^$one$ ]] ;;
	CIRRUS_FEATURES) [[ $2 =~ ^[a-z\ ]*$ ]] && feature_names_ok "$2" ;;
	*) return 1 ;;
	esac
}

setup_settings() {
	local finish=no kv key val before pairs=() mods=() m
	if [ "${1:-}" = --finish ]; then
		finish=yes
		shift
	fi
	[ -f "$CONFIG" ] || die "there is no $CONFIG here: run sudo cirrusux-setup init"
	# shellcheck source=modules/features.sh
	. "$HERE/modules/features.sh"
	for kv; do
		key=${kv%%=*} val=${kv#*=}
		{ [[ $kv == *=* ]] && _set_check "$key" "$val"; } || die "not a setting the panel can change: $key"
		[ "${!key:-}" != "$val" ] || continue
		pairs+=("$key=\"$val\"")
		case "$key" in
		SLEEP_*) m="sleep" ;;
		BACKUP_*) m=backup ;;
		SEC_*) m=security ;;
		CIRRUS_FEATURES) m=features ;;
		esac
		if [[ " $HOST_MODULES " != *" $m "* ]]; then
			[ "$m" = features ] || die "the $m module isn't set up here"
			pairs+=("HOST_MODULES=\"$HOST_MODULES features\"")
		fi
		[[ " ${mods[*]} " == *" $m "* ]] || mods+=("$m")
	done
	if [ ${#pairs[@]} -gt 0 ]; then
		before=$(mktemp)
		cat "$CONFIG" >"$before"
		_env_change "$CONFIG" "set ${pairs[*]} in host.env" "${pairs[@]}"
		if ! _settings_apply "$@"; then
			cat "$before" >"$CONFIG"
			rm -f "$before"
			log_line "$MODULE: applying failed, so host.env is back as it was — undo: —"
			# What did get applied goes back too, as far as it can.
			"$HERE/cirrusux-setup" apply "${mods[@]}" >/dev/null 2>&1 || true
			die "couldn't apply this, so the settings are back as they were: $(tail -1 <<<"$SETTINGS_ERR")"
		fi
		rm -f "$before"
	else
		say "Nothing to change."
	fi
	[ "$finish" = no ] || close_window
}

# _settings_apply KEY=VALUE...: check that host.env now says what was
# asked (a file with a key twice, say, wouldn't), then apply the modules.
# Uses setup_settings' mods; leaves what went wrong in SETTINGS_ERR.
SETTINGS_ERR=""
_settings_apply() {
	local kv got
	for kv; do
		got=$(_settings_read "${kv%%=*}")
		if [ "$got" != "${kv#*=}" ]; then
			SETTINGS_ERR="$CONFIG sets ${kv%%=*} in a way setup can't change: edit it by hand"
			return 1
		fi
	done
	exec 3>&1
	SETTINGS_ERR=$("$HERE/cirrusux-setup" apply "${mods[@]}" 2>&1 >&3) || { exec 3>&-; return 1; }
	exec 3>&-
}

# _settings_read KEY: KEY as host.env sets it, read in a shell of its own.
_settings_read() {
	(
		unset "$1"
		# shellcheck disable=SC1090 # the config
		. "$CONFIG"
		printf '%s' "${!1:-}"
	)
}
