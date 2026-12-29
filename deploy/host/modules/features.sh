# shellcheck shell=bash
# Optional pages: Git hosting, Builds, Terminal, Accounts, Network changes.
#
# Settings (host.env):
#   CIRRUS_FEATURES=""    any of these, space-separated; all are off by default
#     git        keep Git repositories here (docs/GIT.md)
#     builds     build and test them in containers (docs/BUILDS.md); needs git,
#                and the apps module on the server
#     terminal   SSH and SFTP to the server in the browser
#     accounts   login accounts, SSH keys and file transfer settings
#     files      the file manager: browse, upload, move and delete files in the
#                folders this server is set up with (docs/FILES.md)
#     network    change DNS and Tailscale settings; each change undoes itself
#                unless kept
#
# In a split setup git and terminal belong to the gateway's host.env, and
# builds, accounts, files and network to the server's; the other machine's names
# are ignored. Taking a name away switches it off again.

FEATURE_NAMES="git builds terminal accounts files network"

# feature_names_ok NAMES: whether each is one of FEATURE_NAMES.
feature_names_ok() {
	local f
	for f in $1; do [[ " $FEATURE_NAMES " == *" $f "* ]] || return 1; done
}

_ft_on() { [[ " ${CIRRUS_FEATURES:-} " == *" $1 "* ]]; }

module_features() {
	local role=${CIRRUS_ROLE:-single}
	feature_names_ok "${CIRRUS_FEATURES:-}" || die "CIRRUS_FEATURES: choose from $FEATURE_NAMES"
	if [ "$role" = single ] && _ft_on builds && ! _ft_on git; then
		die "CIRRUS_FEATURES: builds needs git, which keeps the repositories"
	fi
	[ "$role" = gateway ] || _ft_server
	[ "$role" = server ] || _ft_gateway "$role"
}

# The server's side: a file of its own for the helper. The agent asks the
# helper what's on before each report, so nothing needs a restart.
_ft_server() {
	local text
	if _ft_on builds; then
		[ -f "$ROOT/etc/cirrusux/helper.d/apps.env" ] || [ "$MODE" = check ] ||
			warn "builds need a container runtime: add apps to HOST_MODULES, before features"
		need_packages nftables
	fi
	text=$(
		echo "# Written by cirrusux-setup (features module) from CIRRUS_FEATURES."
		if _ft_on builds; then echo "BUILDS=yes"; fi
		if _ft_on accounts; then echo "ACCESS=yes"; fi
		if _ft_on files; then echo "FILES=yes"; fi
		if _ft_on network; then echo "NETWORK_EDIT=yes"; fi
	)
	helper_module features <<<"$text"
}

# The gateway's side: settings in gateway.env. What was switched on here is
# noted, so that taking a name away never undoes a line someone set by hand.
_ft_gateway() {
	local env=$ROOT/etc/cirrusux/gateway.env before
	if [ ! -f "$env" ]; then
		[ "$MODE" = check ] || die "no $env yet: apply the cirrusux module first"
		say "  (the pages are switched on once the cirrusux module, above, has made gateway.env)"
		return 0
	fi
	if _ft_on git; then need_packages git; fi
	if _ft_on terminal; then need_packages openssh-client; fi
	before=$CHANGES
	_ft_set "$env" git CIRRUS_GIT 1 0
	if [ "$1" = single ] && _ft_on terminal && [ -z "$(_env_get "$env" CIRRUS_TERMINAL_HOST)" ]; then
		_env_change "$env" "point the terminal at this machine (CIRRUS_TERMINAL_HOST in gateway.env)" CIRRUS_TERMINAL_HOST=localhost
	fi
	_ft_set "$env" terminal CIRRUS_TERMINAL on off
	if [ "$CHANGES" -ne "$before" ] && unit_active cirrusux-gateway.service; then
		change "restart cirrusux-gateway (optional pages)" "—" restart_unit cirrusux-gateway.service
	fi
}

# _ft_set ENV NAME KEY ON OFF
_ft_set() {
	local env=$1 name=$2 key=$3 on=$4 off=$5 have mark=$STATE_DIR/features/$2
	have=$(_env_get "$env" "$key")
	if _ft_on "$name"; then
		if [ "$have" = "$on" ]; then
			ok "$name on"
		else
			_env_change "$env" "switch on $name ($key=$on in gateway.env)" "$key=$on"
			if [ "$MODE" = apply ]; then mkdir -p "$STATE_DIR/features" && : >"$mark"; fi
		fi
	elif [ -f "$mark" ]; then
		if [ "$have" = "$on" ]; then
			_env_change "$env" "switch off $name ($key=$off in gateway.env)" "$key=$off"
		fi
		[ "$MODE" = check ] || rm -f "$mark"
	fi
}
