# shellcheck shell=bash
# Apps: the app store's runtime, folders and user.
#
# Settings (host.env):
#   APPS_RUNTIME=podman            podman (Quadlet units) or docker (compose)
#   APPS_DIR=/srv/cirrusux/apps    each app's own folders
#   APPS_ARCHIVE=/srv/cirrusux/archive   removed apps' folders go here
#   APPS_MEDIA_ROOTS="/srv/media"  folders media may be chosen from
#   APPS_PLACES=""                 more folders for apps' data and cache, on
#                                  other disks, e.g. "/mnt/big/apps"; each
#                                  is root's, and picked in the panel
#   APPS_BIND=""                   publish apps' ports on this address only
#                                  (e.g. the LAN address); empty: all
#   APPS_OWN=no                    yes: the panel may run images no catalogue
#                                  signed, within the same limits
#   APPS_MEDIA_UID="" APPS_MEDIA_GID=""   the media's owner: cirrusux-apps is
#                                  created with these IDs (and a "media"
#                                  group with the GID, if none has it), so
#                                  files apps write match the rest; set both
#   APPS_MEDIA_USERS=""            login accounts that may add files to
#                                  /srv/media, over SFTP for one: each joins
#                                  the apps' group, which may write there.
#                                  init names the account that ran it
#
# Apps run as the cirrusux-apps user where they can. With Podman, the
# Docker filter is pointed at Podman's API socket, so the panel's container
# list and start/stop/restart work the same on either runtime.

module_apps() {
	local rt=${APPS_RUNTIME:-podman} dir=${APPS_DIR:-/srv/cirrusux/apps} archive=${APPS_ARCHIVE:-/srv/cirrusux/archive}
	local roots=${APPS_MEDIA_ROOTS:-/srv/media} places=${APPS_PLACES:-} r
	case "$rt" in podman | docker) ;; *) die "APPS_RUNTIME must be podman or docker" ;; esac
	[ -z "${APPS_BIND:-}" ] || valid_ip "$APPS_BIND" || die "APPS_BIND must be an IP address"
	case "${APPS_OWN:-no}" in yes | no) ;; *) die "APPS_OWN must be yes or no" ;; esac
	for r in "$dir" "$archive" $roots $places; do
		valid_path "$r" || die "$r: an absolute path without spaces, special characters, \"..\" or a trailing /"
	done

	_apps_places_apart "$places" "$dir $archive $roots"

	if [ "$rt" = podman ]; then
		# Installed without "recommends", so name what rootful Podman needs:
		# netavark calls nft for container networking, aardvark-dns names.
		need_packages podman nftables aardvark-dns
		start_unit podman.socket "Podman's API socket (podman.socket)"
		local before=$CHANGES
		put_file /etc/systemd/system/cirrusux-dockerfilter.service.d/podman.conf 644 root:root <<'EOF2'
# Written by cirrusux-setup (apps module): the filter talks to Podman.
[Unit]
After=podman.socket
Wants=podman.socket

[Service]
ExecStart=
ExecStart=/usr/local/sbin/cirrusux-dockerfilter -upstream /run/podman/podman.sock
ReadWritePaths=
ReadWritePaths=/run/podman/podman.sock
EOF2
		if [ "$CHANGES" -ne "$before" ]; then
			change "reload systemd units" "—" systemctl daemon-reload
			# Restarting the socket stops the filter (the next connection starts
			# it with the new settings) and clears a failed state.
			change "restart cirrusux-dockerfilter.socket" "—" \
				systemctl restart cirrusux-dockerfilter.socket
		fi
	else
		if command -v docker >/dev/null && docker compose version >/dev/null 2>&1; then
			ok "docker with compose"
			# An app may take up to 600 seconds to stop (stopSeconds,
			# docs/APPS.md). At shutdown Docker waits for it, but systemd
			# would kill Docker after its own 90.
			local before=$CHANGES
			put_file /etc/systemd/system/docker.service.d/cirrusux-stop.conf 644 root:root <<'EOF2'
# Written by cirrusux-setup (apps module): time for apps to stop at shutdown.
[Service]
TimeoutStopSec=660
EOF2
			[ "$CHANGES" -eq "$before" ] || change "reload systemd units" "—" systemctl daemon-reload
		else
			warn "APPS_RUNTIME=docker needs Docker with its compose plugin: see https://docs.docker.com/engine/install/debian/"
		fi
		# Back from Podman: the filter talks to Docker's socket again.
		local dropin=/etc/systemd/system/cirrusux-dockerfilter.service.d/podman.conf
		if [ -f "$ROOT$dropin" ]; then
			change "point the Docker filter back at Docker (remove $dropin; a dated copy stays)" "cirrusux-setup apply apps with APPS_RUNTIME=podman" \
				_apps_drop_podman "$ROOT$dropin"
		fi
	fi

	_apps_user
	for r in "$dir" "$archive" /var/lib/cirrusux/apps; do
		if [ -d "$ROOT$r" ]; then
			ok "$r"
		else
			change "create $r" "rmdir $r" mkdir -p -m 755 "$ROOT$r"
		fi
	done
	for r in $places; do _apps_place "$r"; done
	# The default media folder is made here, for the apps' user. One you name
	# must exist: it may be on a disk that isn't mounted right now.
	if [ -z "${APPS_MEDIA_ROOTS:-}" ] && [ ! -d "$ROOT/srv/media" ]; then
		change "create /srv/media (for apps' media)" "rmdir /srv/media" _apps_media /srv/media
	fi
	# Only folders you named: the default one was made just above (in a
	# check, it is listed there to be made).
	for r in ${APPS_MEDIA_ROOTS:-}; do
		[ -d "$ROOT$r" ] || warn "media folder $r doesn't exist yet"
	done
	_apps_media_users "$roots"

	[ "$rt" != podman ] || _apps_units "$dir $places" "$roots"

	helper_module apps <<EOF2
# Written by cirrusux-setup (apps module).
CONTAINER_RUNTIME=$rt
APPS_DIR=$dir
APPS_ARCHIVE=$archive
APPS_USER=cirrusux-apps
MEDIA_ROOTS=$roots
${places:+APPS_PLACES=$places}
${APPS_BIND:+APPS_BIND=$APPS_BIND}
$([ "${APPS_OWN:-no}" = no ] || echo APPS_OWN=yes)
EOF2
}

# _apps_units OWN ROOTS: apps installed by an older release look at their media
# folders again before each start too. The line is the one the app store
# writes (mediaCheck in internal/catalogue/files.go); it counts from an
# app's next start, so nothing is restarted.
_apps_units() {
	local own=$1 roots=$2 f host folders o r real inside before=$CHANGES
	for f in "$ROOT"/etc/containers/systemd/cirrusux-*.container; do
		[ -f "$f" ] || continue
		folders=""
		while IFS= read -r host; do
			for o in $own; do [[ $host != "$o"/* ]] || continue 2; done
			folders+=" $host"
			real=$(readlink -m "$ROOT$host")
			inside=""
			[ "$real" != "$ROOT$host" ] || inside=1
			for r in $roots; do
				r=$(readlink -m "$ROOT$r")
				[[ $real/ != "$r"/* ]] || inside=1
			done
			[ -n "$inside" ] || warn "$(basename "$f" .container): $host leads out of the media folders, to ${real#"$ROOT"}. The app won't start again until that is put right; if you made the link, add the folder it leads to to APPS_MEDIA_ROOTS"
		done < <(sed -n 's/^Volume=\([^:]*\):.*/\1/p' "$f")
		if [ -z "$folders" ] || grep -q "cirrusux-helper media-check" "$f"; then continue; fi
		# shellcheck disable=SC2016 # $$ is for systemd
		put_file "${f#"$ROOT"}" "$(file_mode "$f")" root:root < <(
			sed 's|^\[Service\]$|&\nExecStartPre=/bin/sh -c "/usr/local/sbin/cirrusux-helper media-check'"$folders"' \|\| [ $$? -ne 3 ]"|' "$f"
		)
	done
	if [ "$CHANGES" -ne "$before" ]; then
		change "reload systemd units" "—" systemctl daemon-reload
	fi
}

# _apps_user: the cirrusux-apps user, with the media's IDs when they're set,
# so what apps write belongs to the same owner as the rest of the media.
# An existing user is never changed: a different UID would strand every
# file it already owns.
_apps_user() {
	local uid=${APPS_MEDIA_UID:-} gid=${APPS_MEDIA_GID:-} name
	if [ -n "$uid$gid" ]; then
		[[ $uid =~ ^[0-9]+$ && $gid =~ ^[0-9]+$ ]] || die "APPS_MEDIA_UID and APPS_MEDIA_GID are set together, as numbers"
		if name=$(getent group "$gid"); then
			ok "group ${name%%:*} ($gid)"
		elif getent group media >/dev/null; then
			die "a group named media exists, but not with GID $gid (APPS_MEDIA_GID): fix one or the other"
		else
			change "create group media ($gid)" "groupdel media" groupadd -g "$gid" media
		fi
	fi
	if id cirrusux-apps >/dev/null 2>&1; then
		local have
		have="$(id -u cirrusux-apps):$(id -g cirrusux-apps)"
		if [ -n "$uid" ] && [ "$have" != "$uid:$gid" ]; then
			warn "cirrusux-apps is $have, not $uid:$gid (APPS_MEDIA_UID:APPS_MEDIA_GID), so files apps write won't match the media's owner; change it by hand while no app runs: usermod -u $uid -g $gid cirrusux-apps"
		else
			ok "user cirrusux-apps ($have)"
		fi
	elif [ -n "$uid" ]; then
		change "create system user cirrusux-apps ($uid:$gid; apps run as it)" "userdel cirrusux-apps" \
			useradd --system --no-create-home --shell /usr/sbin/nologin -u "$uid" -g "$gid" cirrusux-apps
	else
		change "create system user cirrusux-apps (apps run as it)" "userdel cirrusux-apps" \
			useradd --system --no-create-home --shell /usr/sbin/nologin cirrusux-apps
	fi
}

# _apps_media_users ROOTS: the accounts in APPS_MEDIA_USERS join the apps'
# group, and that group may write in /srv/media: new files there get the
# group too (setgid). Only the /srv/media that belongs to the apps' user, as
# setup made it: a folder with another owner keeps the permissions it has.
# Taking a name away changes nothing; the undo is in the log.
_apps_media_users() {
	local users=${APPS_MEDIA_USERS:-} u group=cirrusux-apps dir=/srv/media have
	[ -n "$users" ] || return 0
	for u in $users; do
		[[ $u =~ ^[a-z_][a-z0-9_-]*$ ]] || die "APPS_MEDIA_USERS: $u isn't an account's name"
	done
	if id cirrusux-apps >/dev/null 2>&1; then
		group=$(id -gn cirrusux-apps)
	elif [ -n "${APPS_MEDIA_GID:-}" ]; then
		group=$(getent group "$APPS_MEDIA_GID" | cut -d: -f1)
		group=${group:-media}
	fi
	for u in $users; do
		if ! id "$u" >/dev/null 2>&1; then
			warn "APPS_MEDIA_USERS: there is no account named $u"
		elif [[ " $(id -nG "$u") " == *" $group "* ]]; then
			ok "$u is in the $group group"
		else
			change "add $u to the $group group, to add files to the media (counts from its next login)" \
				"gpasswd -d $u $group" usermod -aG "$group" "$u"
		fi
	done
	[[ " $1 " == *" $dir "* ]] || return 0
	if [ ! -d "$ROOT$dir" ]; then
		[ "$MODE" = apply ] || [ -n "${APPS_MEDIA_ROOTS:-}" ] || change "let the $group group add files to $dir (mode 2775)" "chmod g-s $dir; chmod 755 $dir" true
		return 0
	fi
	if [ -z "${NO_CHOWN:-}" ] && [ "$(stat -c %U "$ROOT$dir")" != cirrusux-apps ]; then
		warn "APPS_MEDIA_USERS: $dir belongs to $(stat -c %U "$ROOT$dir"), not cirrusux-apps, so its permissions are left as they are"
		return 0
	fi
	have=$(file_mode "$ROOT$dir")
	if [ "$have" = 2775 ] && { [ -n "${NO_CHOWN:-}" ] || [ "$(stat -c %G "$ROOT$dir")" = "$group" ]; }; then
		ok "the $group group may add files to $dir"
	else
		change "let the $group group add files to $dir (mode 2775; was $have)" "chmod g-s $dir; chmod $have $dir" _apps_media_open "$ROOT$dir" "$group"
	fi
}

_apps_media_open() {
	[ -n "${NO_CHOWN:-}" ] || chgrp "$2" "$1"
	chmod 2775 "$1"
}

# _apps_places_apart PLACES OTHERS: a place shares no folder with the rest.
# Apps can write in the media folders, so a place inside one could be
# swapped for a link that leads root elsewhere.
_apps_places_apart() {
	local p o
	for p in $1; do
		for o in $2; do
			[[ $p/ != "$o"/* && $o/ != "$p"/* ]] ||
				die "APPS_PLACES: $p and $o are one inside the other; pick a folder of its own, such as $(dirname "$o")/cirrusux-apps"
		done
	done
}

# _apps_place FOLDER: made if its disk is there, and root's alone.
_apps_place() {
	local at=$1 mount
	mount=$(awk -v p="$1" '$1 !~ /^#/ && $2 ~ /^\// && $2 != "/" && index(p "/", $2 "/") == 1 && length($2) > length(m) { m = $2 } END { print m }' "$ROOT/etc/fstab" 2>/dev/null || true)
	if [ -n "$mount" ] && [ -z "$ROOT" ] && ! mountpoint -q "$mount"; then
		warn "the disk for $1 isn't mounted ($mount): mount it, then apply again"
		return 0
	fi
	if [ -d "$ROOT$1" ]; then
		ok "$1"
	else
		change "create $1 (for apps' data and cache)" "rmdir $1" mkdir -p -m 755 "$ROOT$1"
	fi
	[ -z "$ROOT" ] || return 0
	while [ -d "$at" ]; do
		if [ "$(stat -c %u "$at")" != 0 ] || [ $((0$(stat -c %a "$at") & 022)) -ne 0 ]; then
			warn "apps can't use $1 yet: $at must belong to root, and nobody else may change it (chown root: $at; chmod go-w $at)"
		fi
		[ "$at" != / ] || break
		at=$(dirname "$at")
	done
}

_apps_media() {
	mkdir -p "$ROOT$1"
	[ -n "${NO_CHOWN:-}" ] || chown cirrusux-apps: "$ROOT$1"
}

_apps_drop_podman() {
	backup "$1"
	rm -f "$1"
	if [ -z "${NO_SYSTEMD:-}" ]; then
		systemctl daemon-reload
		systemctl restart cirrusux-dockerfilter.socket
	fi
}
