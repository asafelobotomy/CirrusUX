# shellcheck shell=bash
# Upgrade and rollback, for a machine installed from a release bundle
# (install.sh): /opt/cirrusux/releases/vX.Y.Z, with `current` and `previous`
# links. Sourced by cirrusux-setup.
#
#   upgrade [VERSION] [-y]   download and check a release, switch to it, apply
#   rollback [-y]            switch back to `previous`, apply
#
# Both show what apply would change and ask first (-y: don't ask). Only
# upgrade goes online, and only when you run it.

# _rel_prefix: the folder holding releases/ and the links, or nothing when
# this copy wasn't installed from a bundle.
_rel_prefix() {
	local rel
	rel=$(release_dir)
	case "$(basename "$(dirname "$rel")")" in releases) ;; *) return 0 ;; esac
	[ -L "$(dirname "$(dirname "$rel")")/current" ] && dirname "$(dirname "$rel")"
}

_rel_need_prefix() {
	PREFIX=$(_rel_prefix)
	[ -n "$PREFIX" ] && return 0
	die "this copy ($(release_dir)) wasn't installed from a release: update the checkout (git pull && make build), then run cirrusux-setup apply"
}

# _rel_check NEWDIR [MODULE...]: show the check from another release's own
# setup. 0: something to change; 1: nothing; it stops if the check fails.
_rel_check() {
	local new=$1 rc=0
	shift
	[ -z "${CIRRUS_RELEASE:-}" ] || warn "CIRRUS_RELEASE is set in host.env, so apply installs from $CIRRUS_RELEASE, not $new: remove that line"
	"$new/deploy/host/cirrusux-setup" check "$@" || rc=$?
	[ "$rc" = 0 ] && return 1
	[ "$rc" = 2 ] || die "the check failed; nothing applied"
}

# _rel_agree YES: ask before applying, unless YES is yes.
_rel_agree() {
	[ "$1" != yes ] || return 0
	[ -t 0 ] || die "not applied: run it again with -y, or from a terminal"
	local a
	read -r -p "Apply these changes? [y/N] " a
	case "$a" in y | Y | yes) return 0 ;; *) return 1 ;; esac
}

setup_upgrade() {
	local version="" yes=no a
	for a; do
		case "$a" in
		-y) yes=yes ;;
		v[0-9]* | [0-9]*) version=$a ;;
		*) die "upgrade [VERSION] [-y]" ;;
		esac
	done
	_rel_need_prefix
	local was args=(--no-init)
	was=$(readlink "$PREFIX/current")
	[ -z "$version" ] || args+=(--version "$version")
	[ -z "${CIRRUS_UPGRADE_FROM:-}" ] || args+=(--from "$CIRRUS_UPGRADE_FROM")
	CIRRUS_PREFIX=$PREFIX bash "$PREFIX/current/install.sh" "${args[@]}"
	local now
	now=$(readlink "$PREFIX/current")
	if [ "$now" = "$was" ]; then
		say "Already on ${now#releases/}."
	else
		say "Switched from ${was#releases/} to ${now#releases/}. Undo: sudo cirrusux-setup rollback"
		log_line "upgrade: ${was#releases/} → ${now#releases/} — undo: cirrusux-setup rollback"
	fi
	_rel_check "$PREFIX/$now" || return 0 # the check has said "Nothing to change."
	_rel_agree "$yes" || { say "Not applied. Apply later with: sudo $PREFIX/current/deploy/host/cirrusux-setup apply"; return 0; }
	"$PREFIX/$now/deploy/host/cirrusux-setup" apply
}

setup_rollback() {
	local yes=no a
	for a; do
		case "$a" in -y) yes=yes ;; *) die "rollback [-y]" ;; esac
	done
	_rel_need_prefix
	local cur prev
	cur=$(readlink "$PREFIX/current")
	prev=$(readlink "$PREFIX/previous" 2>/dev/null || true)
	if [ -z "$prev" ] || [ ! -d "$PREFIX/$prev" ]; then
		die "there's no earlier release to go back to"
	fi
	# The older release may not have every module this one has. Those are left
	# out, and its check runs before anything moves, so a rollback happens
	# whole or not at all.
	local mods=() lacks=() m
	for m in $HOST_MODULES; do
		if [ -f "$PREFIX/$prev/deploy/host/modules/$m.sh" ]; then mods+=("$m"); else lacks+=("$m"); fi
	done
	[ ${#mods[@]} -gt 0 ] || die "${prev#releases/} has none of the modules in HOST_MODULES; nothing applied"
	if _rel_check "$PREFIX/$prev" "${mods[@]}"; then
		_rel_agree "$yes" || { say "Not rolled back."; return 0; }
	fi
	# A release from before stored secrets were locked can't open them. The
	# services stop first, or they would lock what they write meanwhile.
	local stopped=() u open=no
	if [ ! -f "$PREFIX/$prev/deploy/host/keys.sh" ] && keys_ready; then
		open=yes
		say "${prev#releases/} can't open locked secrets: writing CirrusUX's stored keys, tokens and passwords back in the open, readable by root and its own services."
		for u in gateway agent; do
			if unit_active "cirrusux-$u.service"; then
				stopped+=("cirrusux-$u.service")
				stop_unit "cirrusux-$u.service"
			fi
		done
		if ! keys_unlock_all; then
			for u in "${stopped[@]}"; do restart_unit "$u"; done
			die "not rolled back: some stored secrets couldn't be opened (above). Services run as before"
		fi
		log_line "rollback: stored secrets written back in the open for ${prev#releases/}"
	fi
	ln -sfn "$cur" "$PREFIX/previous"
	ln -sfn "$prev" "$PREFIX/current.new"
	mv -T "$PREFIX/current.new" "$PREFIX/current"
	say "Switched from ${cur#releases/} back to ${prev#releases/}. Undo: sudo cirrusux-setup rollback"
	log_line "rollback: ${cur#releases/} → ${prev#releases/} — undo: cirrusux-setup rollback"
	local rc=0
	"$PREFIX/$prev/deploy/host/cirrusux-setup" apply "${mods[@]}" || rc=$?
	for u in "${stopped[@]}"; do restart_unit "$u"; done
	[ "$rc" = 0 ] || exit "$rc"
	[ "$open" = no ] || warn "stored secrets are in the open while you stay on ${prev#releases/}; the next upgrade locks them again"
	[ ${#lacks[@]} = 0 ] || warn "${prev#releases/} doesn't have: ${lacks[*]}. What they set up stays. While you stay on ${prev#releases/}, take them out of HOST_MODULES in $CONFIG, or its cirrusux-setup apply stops at them"
}
