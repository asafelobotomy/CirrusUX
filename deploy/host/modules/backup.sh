# shellcheck shell=bash
# Backups: an age-encrypted system backup on a timer, shown in the panel.
#
# Settings (host.env):
#   BACKUP_AGE_RECIPIENT=age1…   public key(s) to encrypt to (required); keep
#                                the private key off this machine
#   BACKUP_DIR=/srv/backups      where archives go
#   BACKUP_PATHS="/etc /root /home /usr/local /var/lib/cirrusux /var/lib/cirrusux-gateway /srv/cirrusux"
#   BACKUP_EXCLUDE=""            paths or patterns to leave out
#   BACKUP_SCHEDULE="*-*-* 03:30"   systemd OnCalendar; several are joined by
#                                "; ", e.g. "*-*-* 03:30; *-*-* 15:30"
#   BACKUP_KEEP=7                newest archives to keep; 0 keeps all (e.g. 14
#                                for two weeks of nightly backups)
#   BACKUP_REQUIRE_MOUNT=""      a mount point BACKUP_DIR must be on, e.g. an
#                                external disk's /mnt/media: without the disk
#                                the backup refuses to run, rather than fill
#                                the system disk
#   BACKUP_PAUSE_APPS=yes        pause CirrusStore apps while their files are
#                                read, so a database is copied whole; "no"
#                                leaves them running
#
# The timer wakes a sleeping server (WakeSystem=yes) and runs late if it was
# off at the time (Persistent=yes). Media isn't in the default paths.
#
# Copies in a second place (docs/BACKUPS.md) are set up in the panel and off
# until then; their unit runs after each good backup.

module_backup() {
	local rcpt=${BACKUP_AGE_RECIPIENT:-}
	[ -n "$rcpt" ] || die "BACKUP_AGE_RECIPIENT is required: an age public key (age1…), from age-keygen on another machine"
	local r
	for r in $rcpt; do
		[[ $r =~ ^age1[0-9a-z]{50,}$ ]] || die "BACKUP_AGE_RECIPIENT: $r isn't an age public key (age1…)"
	done
	local dir=${BACKUP_DIR:-/srv/backups} keep=${BACKUP_KEEP:-7}
	[[ $keep =~ ^[0-9]+$ ]] || die "BACKUP_KEEP must be a number"
	valid_path "$dir" || die "BACKUP_DIR must be an absolute path without spaces, special characters, \"..\" or a trailing /"
	local mount=${BACKUP_REQUIRE_MOUNT:-}
	if [ -n "$mount" ]; then
		valid_path "$mount" || die "BACKUP_REQUIRE_MOUNT must be an absolute path without spaces, special characters, \"..\" or a trailing /"
		[[ $dir == "$mount" || $dir == "$mount"/* ]] || die "BACKUP_DIR ($dir) isn't inside BACKUP_REQUIRE_MOUNT ($mount)"
	fi
	local pause=${BACKUP_PAUSE_APPS:-yes}
	[[ $pause = yes || $pause = no ]] || die "BACKUP_PAUSE_APPS must be yes or no"
	local prefix
	prefix="$(short_host)-system-"

	need_packages age zstd rclone openssh-client

	put_file /usr/local/sbin/cirrusux-backup 755 root:root <"$HERE/files/cirrusux-backup"
	put_file /etc/cirrusux/backup.env 600 root:root <<EOF
# Written by cirrusux-setup (backup module) from host.env.
BACKUP_DIR="$dir"
BACKUP_PREFIX="$prefix"
BACKUP_AGE_RECIPIENT="$rcpt"
BACKUP_PATHS="${BACKUP_PATHS:-$DEFAULT_BACKUP_PATHS}"
BACKUP_EXCLUDE="${BACKUP_EXCLUDE:-}"
BACKUP_KEEP=$keep
BACKUP_REQUIRE_MOUNT="$mount"
BACKUP_PAUSE_APPS=$pause
EOF

	local when="" one
	while IFS= read -r -d ';' one; do
		one=$(xargs <<<"$one")
		[ -z "$one" ] || when+="OnCalendar=$one"$'\n'
	done <<<"${BACKUP_SCHEDULE:-*-*-* 03:30};"
	[ -n "$when" ] || die "BACKUP_SCHEDULE is empty: say when backups run"

	local units_before=$CHANGES
	# RequiresMountsFor mounts whatever BACKUP_DIR is on (from fstab) first;
	# the script still checks, for a disk that isn't in fstab.
	put_file /etc/systemd/system/cirrusux-backup.service 644 root:root <<EOF
# Written by cirrusux-setup (backup module).
[Unit]
Description=CirrusUX system backup
After=local-fs.target cirrusux-passwords.service
Wants=cirrusux-passwords.service
RequiresMountsFor=$dir
OnSuccess=cirrusux-backup-copy.service

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/cirrusux-backup
ExecStopPost=/usr/local/sbin/cirrusux-backup resume
Nice=10
IOSchedulingClass=idle
EOF
	put_file /etc/systemd/system/cirrusux-backup-copy.service 644 root:root <<EOF
# Written by cirrusux-setup (backup module).
[Unit]
Description=CirrusUX backup copies in a second place
ConditionPathExists=/var/lib/cirrusux/backup-copy/settings.json
Wants=network-online.target
After=network-online.target
RequiresMountsFor=$dir

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/cirrusux-helper copy-run
TimeoutStartSec=24h
Nice=10
IOSchedulingClass=idle
EOF
	put_file /etc/systemd/system/cirrusux-passwords.service 644 root:root < <(_passwords_unit "$rcpt")
	put_file /etc/systemd/system/cirrusux-passwords-setup.service 644 root:root < <(_passwords_setup_unit)
	put_file /etc/systemd/system/cirrusux-backup.timer 644 root:root <<EOF
# Written by cirrusux-setup (backup module).
[Unit]
Description=CirrusUX system backup, on a schedule

[Timer]
${when%$'\n'}
Persistent=yes
WakeSystem=yes

[Install]
WantedBy=timers.target
EOF
	[ $((CHANGES - units_before)) -eq 0 ] || change "reload systemd units" "—" systemctl daemon-reload
	_restart_timer cirrusux-backup.timer "$units_before"

	# Tell the panel's helper where to look.
	helper_module backup <<EOF
# Written by cirrusux-setup (backup module).
BACKUP_UNIT=cirrusux-backup.service
BACKUP_DIR=$dir
BACKUP_PREFIX=$prefix
EOF
}

# _passwords_unit RECIPIENT: the password manager's copy. It is made before
# the backup, which takes it along; if it fails, the backup runs all the
# same. Off until a token is saved. Root opens the token and files the copy
# ("+"); in between, an account that exists only for the run reads the
# passwords and encrypts them.
_passwords_unit() {
	cat <<EOF
# Written by cirrusux-setup (backup module).
[Unit]
Description=CirrusUX encrypted copy of a password manager
ConditionPathExists=/var/lib/cirrusux/passwords/state.json
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
ExecStartPre=+/usr/local/sbin/cirrusux-helper passwords-open
ExecStart=/usr/local/sbin/cirrusux-helper passwords-fetch
ExecStopPost=+/usr/local/sbin/cirrusux-helper passwords-keep
Environment="PASSWORDS_AGE_RECIPIENT=$1"
TimeoutStartSec=20min
Nice=10
RuntimeDirectory=cirrusux-passwords
EOF
	_passwords_sandbox
}

# _passwords_setup_unit: signing in to the password manager from the panel,
# which starts it. Meanwhile the server is signed in to the whole account,
# so stopping it gives it time to sign out (KillMode=mixed asks only the
# helper to stop, which then signs out).
_passwords_setup_unit() {
	cat <<'EOF'
# Written by cirrusux-setup (backup module).
[Unit]
Description=CirrusUX sign-in to a password manager
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
ExecStartPre=+/usr/local/sbin/cirrusux-helper passwords-prepare
ExecStart=/usr/local/sbin/cirrusux-helper passwords-connect
ExecStopPost=+/usr/local/sbin/cirrusux-helper passwords-connected
TimeoutStartSec=25min
TimeoutStopSec=90
KillMode=mixed
RuntimeDirectory=cirrusux-passwords-setup
EOF
	_passwords_sandbox
}

# _passwords_sandbox: what both may do. They can write only to their own
# folder in memory. No swap and no core dump, so what they hold can't reach a
# disk that way either.
_passwords_sandbox() {
	cat <<'EOF'
DynamicUser=yes
RuntimeDirectoryMode=0700
UMask=0077
MemorySwapMax=0
LimitCORE=0
ProtectSystem=strict
ProtectHome=yes
ProtectProc=invisible
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK
LockPersonality=yes
NoNewPrivileges=yes
CapabilityBoundingSet=
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
InaccessiblePaths=-/etc/cirrusux -/run/docker.sock -/run/podman
EOF
}
