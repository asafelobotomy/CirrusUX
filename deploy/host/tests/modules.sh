#!/bin/bash
# Run by run.sh inside `unshare -r`: network, backup and security modules
# against a scratch ROOT, with stand-ins for systemctl, apt and friends.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/root/etc/cirrusux $T/root/sys/class/net/eth0
echo 52:54:00:12:34:56 > $T/root/sys/class/net/eth0/address
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"; echo "systemctl $*" >> "$STUBDIR/calls"
case "$1" in
is-enabled|is-active) grep -qx "$3" "$f" ;;
is-failed) grep -qx "$2" "$STUBDIR/failed" 2>/dev/null && echo failed ;;
reset-failed) : > "$STUBDIR/failed" ;;
enable) shift; [ "$1" = --now ] && shift; for u; do echo "$u" >> "$f"; done ;;
disable) shift; [ "$1" = --now ] && shift; sed -i "/^$1\$/d" "$f" ;;
*) exit 0 ;;
esac
S
cat > $T/stub/dpkg-query <<'S'
#!/bin/sh
for p; do :; done
grep -qx "$p" "$STUBDIR/installed" 2>/dev/null && printf 'install ok installed'
S
cat > $T/stub/apt-get <<'S'
#!/bin/sh
[ "$1" = update ] && { echo update >> "$STUBDIR/apt-updates"; exit 0; }
for p; do case "$p" in -*|install) ;; *) echo "$p" >> "$STUBDIR/installed" ;; esac; done
S
cat > $T/stub/ethtool <<'S'
#!/bin/sh
if [ "$1" = -s ]; then echo "$4" > "$STUBDIR/wol"; exit 0; fi
printf 'Supports Wake-on: pumbg\n\tWake-on: %s\n' "$(cat "$STUBDIR/wol" 2>/dev/null || echo d)"
S
printf '#!/bin/sh\necho "tailscale $*" >> "$STUBDIR/calls"\necho "{\\"BackendState\\": \\"NeedsLogin\\"}"\n' > $T/stub/tailscale
printf '#!/bin/sh\necho atlas\n' > $T/stub/hostname
printf '#!/bin/sh\necho "sysctl $*" >> "$STUBDIR/calls"\n' > $T/stub/sysctl
printf '#!/bin/sh\necho "modprobe $*" >> "$STUBDIR/calls"\n' > $T/stub/modprobe
# A stand-in for age: checks it got a recipient, passes the data through.
printf '#!/bin/sh\n[ "$1" = -r ] || exit 9\ncat\n' > $T/stub/age
chmod +x $T/stub/*
touch $T/installed
export STUBDIR=$T PATH=$T/stub:$PATH ROOT=$T/root NO_CHOWN=1 CONFIG=$T/host.env
fail() { echo "FAIL: $*"; exit 1; }
KEY=age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq

# network
printf 'NET_WOL_IFACE=eth0\n' > $CONFIG
$H/cirrusux-setup apply network > $T/out 2>&1 || { cat $T/out; fail "network apply"; }
grep -q "MACAddress=52:54:00:12:34:56" $ROOT/etc/systemd/network/50-cirrusux-wol.link || fail "wol link file"
grep -q "NamePolicy=keep" $ROOT/etc/systemd/network/50-cirrusux-wol.link || fail "naming policy missing: the card could be renamed"
grep -q "switch on Wake-on-LAN for eth0" $T/out && grep -q "isn't logged in" $T/out || { cat $T/out; fail "network output"; }
grep -qx tailscaled.service $T/enabled || fail "tailscaled not enabled"
echo "network: Wake-on-LAN link file keeps the card's name; tailscaled at boot; login reported"

printf 'NET_TAILSCALE_SET="--accept-dns=false; rm -rf /"\n' > $CONFIG
$H/cirrusux-setup check network > /dev/null 2>&1 && fail "a NET_TAILSCALE_SET that isn't flags accepted"
mkdir -p $ROOT/etc/default && printf 'PORT="41641"\nFLAGS=""\n' > $ROOT/etc/default/tailscaled
printf 'NET_TAILSCALE_SET="--accept-dns=false --accept-routes"\nNET_TAILSCALED_FLAGS="--no-logs-no-support"\n' > $CONFIG
: > $T/calls
$H/cirrusux-setup apply network > $T/out 2>&1 || { cat $T/out; fail "network apply with Tailscale settings"; }
grep -qx "tailscale set --accept-dns=false --accept-routes" $T/calls && [ -f $ROOT/var/lib/cirrusux/tailscale-prefs.before ] || fail "tailscale set, or the preferences before it"
grep -qx 'PORT="41641"' $ROOT/etc/default/tailscaled && grep -qx 'FLAGS="--no-logs-no-support"' $ROOT/etc/default/tailscaled || fail "/etc/default/tailscaled"
grep -q "systemctl restart tailscaled.service" $T/calls || fail "tailscaled not restarted for its flags"
: > $T/calls
$H/cirrusux-setup check network > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "re-check with Tailscale settings"; }
grep -q "tailscale set" $T/calls && fail "re-check ran tailscale set"
echo "network: NET_TAILSCALE_SET applied once, its undo kept; NET_TAILSCALED_FLAGS written and tailscaled restarted"

# backup: refuses a bad key, then installs and runs for real
printf 'BACKUP_AGE_RECIPIENT=age-not-a-key\n' > $CONFIG
$H/cirrusux-setup check backup > $T/out 2>&1 && fail "bad key accepted"
mkdir -p $T/data/etc && echo "hello" > $T/data/etc/thing.conf
printf 'BACKUP_AGE_RECIPIENT=%s\nBACKUP_DIR=%s\nBACKUP_PATHS="%s"\nBACKUP_KEEP=2\n' $KEY $T/backups $T/data > $CONFIG
rm -f $T/apt-updates
$H/cirrusux-setup apply backup > $T/out 2>&1 || { cat $T/out; fail "backup apply"; }
grep -qx age $T/installed && grep -qx zstd $T/installed || fail "packages"
[ "$(wc -l < $T/apt-updates)" = 1 ] || fail "package lists not refreshed once before installing"
grep -q "WakeSystem=yes" $ROOT/etc/systemd/system/cirrusux-backup.timer || fail "timer doesn't wake"
grep -qx cirrusux-backup.timer $T/enabled || fail "timer not on"
grep -q "BACKUP_UNIT=cirrusux-backup.service" $ROOT/etc/cirrusux/helper.d/backup.env || fail "helper.d"
# A timer that is enabled but has failed is not "on": check says so, and
# apply starts it again.
echo cirrusux-backup.timer > $T/failed
$H/cirrusux-setup check backup > $T/out 2>&1; [ $? = 2 ] || { cat $T/out; fail "check called a failed timer fine"; }
grep -q "again (it had failed)" $T/out || { cat $T/out; fail "check doesn't name the failed timer"; }
: > $T/calls
$H/cirrusux-setup apply backup > $T/out 2>&1 || { cat $T/out; fail "apply with a failed timer"; }
grep -q "systemctl restart cirrusux-backup.timer" $T/calls || fail "the failed timer was not started again"
$H/cirrusux-setup check backup > $T/out 2>&1 || { cat $T/out; fail "re-check after starting the failed timer"; }
[ "$(stat -c %a $ROOT/etc/cirrusux/backup.env)" = 600 ] || fail "backup.env mode"
for i in 1 2 3; do
	CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 || { cat $T/run.out; fail "backup run $i"; }
	sleep 1
done
grep -q "^OK .* atlas-system-.*\.tar\.zst\.age$" $T/run.out || { cat $T/run.out; fail "summary line"; }
grep -q "removed old backup" $T/run.out || fail "retention didn't run"
[ "$(ls $T/backups | wc -l)" = 2 ] || { ls $T/backups; fail "BACKUP_KEEP=2 not honoured"; }
ls $T/backups | grep -q partial && fail "a .partial was left"
newest=$(ls $T/backups | sort | tail -1)
zstd -dc $T/backups/$newest | tar -tf - | grep -q "etc/thing.conf" || fail "archive doesn't hold the data"
[ "$(stat -c %a $T/backups/$newest)" = 600 ] || fail "archive mode"
# stale .partial files are pruned, fresh ones kept
touch -d '5 days ago' $T/backups/atlas-system-old.tar.zst.age.partial; touch $T/backups/atlas-system-new.tar.zst.age.partial
CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 || fail "backup run with partials"
[ ! -e $T/backups/atlas-system-old.tar.zst.age.partial ] && [ -e $T/backups/atlas-system-new.tar.zst.age.partial ] || fail "stale .partial pruning"
rm -f $T/backups/*.partial
echo "backup: bad key refused; timer wakes the server; runs encrypt, rotate to BACKUP_KEEP, leave no .partial"

# CirrusStore apps are paused while their files are read, and always resumed
cat > $T/stub/docker <<'S'
#!/bin/sh
echo "$*" >> "$STUBDIR/docker.log"
[ "$1" = ps ] && printf 'c1\nc2\n'
exit 0
S
chmod +x $T/stub/docker
grep -q "^OnSuccess=cirrusux-backup-copy.service" $ROOT/etc/systemd/system/cirrusux-backup.service || fail "no copy after a backup"
grep -q "^ExecStopPost=.*cirrusux-backup resume" $ROOT/etc/systemd/system/cirrusux-backup.service || fail "nothing resumes the apps"
grep -q "^ConditionPathExists=.*backup-copy/settings.json" $ROOT/etc/systemd/system/cirrusux-backup-copy.service || fail "copies aren't off until set up"
pw=$ROOT/etc/systemd/system/cirrusux-passwords.service
grep -q "^After=.*cirrusux-passwords.service" $ROOT/etc/systemd/system/cirrusux-backup.service && grep -qx "Wants=cirrusux-passwords.service" $ROOT/etc/systemd/system/cirrusux-backup.service || fail "the password copy isn't made before the backup"
grep -q "^ConditionPathExists=.*passwords/state.json" $pw || fail "password copies aren't off until set up"
for l in DynamicUser=yes RuntimeDirectoryMode=0700 MemorySwapMax=0 LimitCORE=0 ProtectSystem=strict NoNewPrivileges=yes; do
	for u in $pw ${pw%.service}-setup.service; do grep -qx "$l" "$u" || fail "$u without $l"; done
done
grep -q "^ExecStart=/" $pw && grep -q 'PASSWORDS_AGE_RECIPIENT=age1' $pw || fail "password copy: root reads it, or no key to encrypt to"
export PAUSED=$T/paused
CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 || { cat $T/run.out; fail "backup with apps"; }
grep -q "label=io.cirrusux.app" $T/docker.log && grep -qx "pause c1" $T/docker.log && grep -qx "pause c2" $T/docker.log || { cat $T/docker.log; fail "apps not paused"; }
[ "$(tail -2 $T/docker.log | sort | tr '\n' ' ')" = "unpause c1 unpause c2 " ] && [ ! -e $PAUSED ] || { cat $T/docker.log; fail "apps not resumed"; }
printf 'docker c9\n' > $PAUSED
$ROOT/usr/local/sbin/cirrusux-backup resume && grep -qx "unpause c9" $T/docker.log || fail "resume after a killed backup"
: > $T/docker.log
sed 's/^BACKUP_PAUSE_APPS=.*/BACKUP_PAUSE_APPS=no/' $ROOT/etc/cirrusux/backup.env > $T/nopause.env
CONF=$T/nopause.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 || fail "backup without pausing"
[ ! -s $T/docker.log ] || fail "BACKUP_PAUSE_APPS=no paused apps"
echo "backup: apps are paused while they're read, resumed after, also when the backup was killed"

# a failing encryption keeps the .partial and fails the run
printf '#!/bin/sh\nexit 3\n' > $T/stub/age
CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 && fail "failed encryption reported OK"
grep -q "^unpause c1" $T/docker.log || fail "apps left paused by a failed backup"
grep -q "FAILED" $T/run.out && ls $T/backups | grep -q partial || fail "failure not reported or .partial lost"
echo "backup: a failed encryption fails the run and never looks like a good backup"


# disks: installs smartctl, and leaves no second checker running
echo smartmontools.service >> $T/enabled
: > $CONFIG
(command() { [ "$1 $2" = "-v smartctl" ] && return 1; builtin command "$@"; }; export -f command; $H/cirrusux-setup apply disks) > $T/out 2>&1 || { cat $T/out; fail "disks apply"; }
grep -qx smartmontools $T/installed || fail "smartmontools not installed"
grep -qx smartmontools.service $T/enabled && fail "smartmontools' own daemon left running"
echo "disks: smartctl installed, its own daemon off"

# security
printf 'SEC_AV_PATHS="/srv"\n' > $CONFIG
echo clamav-freshclam.service >> $T/enabled
$H/cirrusux-setup apply security > $T/out 2>&1 || { cat $T/out; fail "security apply"; }
grep -q "backend = systemd" $ROOT/etc/fail2ban/jail.d/cirrusux.local || fail "jail"
grep -qx clamav-freshclam.service $T/enabled && fail "freshclam daemon left running"
# Kept from starting while its package installs, and only for that long.
[ "$(grep -n "clamav-freshclam" $T/calls | grep -c "mask --quiet --runtime")" = 2 ] &&
	[ "$(grep "mask --quiet --runtime" $T/calls | head -1)" = "systemctl mask --quiet --runtime clamav-freshclam.service" ] &&
	[ "$(grep "mask --quiet --runtime" $T/calls | tail -1)" = "systemctl unmask --quiet --runtime clamav-freshclam.service" ] || { cat $T/calls; fail "freshclam's daemon could start during the install"; }
grep -q "clamscan .*--log=/var/log/cirrusux/av-scan.log /srv$" $ROOT/etc/systemd/system/cirrusux-av-scan.service || fail "scan unit"
grep -qx "MemoryHigh=75%" $ROOT/etc/systemd/system/cirrusux-av-scan.service || fail "the scan may take all the memory"
grep -q "^MemoryMax=" $ROOT/etc/systemd/system/cirrusux-av-scan.service && fail "a hard limit would end every scan: ClamAV needs over 1 GB"
# systemd reads \$\$ as one \$, and the shell then waits out the first 10 minutes.
grep -qF "ExecStartPre=/bin/sh -c 'up=\$\$(cut -d. -f1 /proc/uptime); [ \"\$\$up\" -ge 600 ] || sleep \$\$((600 - up))'" $ROOT/etc/systemd/system/cirrusux-av-scan.service || fail "a caught-up scan starts with the server"
grep -q "AV_LOG=/var/log/cirrusux/av-scan.log" $ROOT/etc/cirrusux/helper.d/av.env || fail "av.env"
grep -q "FAIL2BAN_JAIL=sshd" $ROOT/etc/cirrusux/helper.d/security.env || fail "security.env"
printf 'NET_WOL_IFACE=eth0\nBACKUP_AGE_RECIPIENT=%s\nBACKUP_DIR=%s\nBACKUP_PATHS="%s"\nBACKUP_KEEP=2\nSEC_AV_PATHS="/srv"\n' $KEY $T/backups $T/data > $CONFIG
$H/cirrusux-setup check network backup security > $T/out 2>&1; rc=$?
[ $rc = 0 ] || { cat $T/out; fail "re-check $rc"; }
echo "security: jail on the journal, scan updates itself (no daemon), panel checks written; re-check clean"

# BACKUP_REQUIRE_MOUNT: no disk, no backup, and no folder made on the system disk.
printf '#!/bin/sh\n[ "$1" = -r ] || exit 9\ncat\n' > $T/stub/age
printf '#!/bin/sh\ncat "$STUBDIR/mnt"\n' > $T/stub/findmnt; chmod +x $T/stub/findmnt
printf 'BACKUP_AGE_RECIPIENT=%s\nBACKUP_DIR=/srv/backups\nBACKUP_REQUIRE_MOUNT=/mnt/media\n' $KEY > $CONFIG
$H/cirrusux-setup check backup > $T/out 2>&1 && fail "BACKUP_DIR outside BACKUP_REQUIRE_MOUNT accepted"
grep -q "isn't inside BACKUP_REQUIRE_MOUNT" $T/out || { cat $T/out; fail "wrong refusal"; }
printf 'BACKUP_AGE_RECIPIENT=%s\nBACKUP_DIR=%s/media/BackUp/sys\nBACKUP_PATHS="%s"\nBACKUP_REQUIRE_MOUNT=%s/media\nBACKUP_KEEP=14\n' $KEY $T $T/data $T > $CONFIG
$H/cirrusux-setup apply backup > $T/out 2>&1 || { cat $T/out; fail "backup apply with a mount"; }
grep -qx "RequiresMountsFor=$T/media/BackUp/sys" $ROOT/etc/systemd/system/cirrusux-backup.service || fail "RequiresMountsFor"
mkdir -p $T/media
echo / > $T/mnt
CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 && fail "backed up with the disk missing"
grep -q "isn't on $T/media" $T/run.out && [ ! -e $T/media/BackUp ] || { cat $T/run.out; fail "no clear refusal, or the folder was made anyway"; }
echo $T/media > $T/mnt
CONF=$ROOT/etc/cirrusux/backup.env $ROOT/usr/local/sbin/cirrusux-backup > $T/run.out 2>&1 || { cat $T/run.out; fail "backup with the disk there"; }
echo "backup: BACKUP_REQUIRE_MOUNT refuses to write without the disk, and works with it"

# sleep: only for a split setup's server; installs the checker, its timer,
# the sleep hook and the stay-awake commands the panel uses.
mkdir -p $T/rel/bin && echo "idle v1" > $T/rel/bin/cirrusux-idle
printf 'CIRRUS_ROLE=single\nCIRRUS_RELEASE=%s\n' $T/rel > $CONFIG
$H/cirrusux-setup check sleep > $T/out 2>&1 && fail "sleep module accepted the single setup"
grep -q "for a split setup" $T/out || fail "wrong refusal"
printf 'CIRRUS_ROLE=server\nCIRRUS_RELEASE=%s\nSLEEP_IGNORE_WAKE_GRACE_MIN=soon\n' $T/rel > $CONFIG
$H/cirrusux-setup check sleep > /dev/null 2>&1 && fail "a wake grace that isn't a number accepted"
printf 'CIRRUS_ROLE=server\nCIRRUS_RELEASE=%s\nSLEEP_IDLE_MIN=20\nSLEEP_IGNORE_CLIENTS="192.0.2.23"\nSLEEP_IGNORE_CLIENTS_PLAY_MB=5\nSLEEP_IGNORE_WAKE_GRACE_MIN=5\n' $T/rel > $CONFIG
$H/cirrusux-setup apply sleep > $T/out 2>&1 || { cat $T/out; fail "sleep apply"; }
grep -qx "IGNORE_CLIENTS_PLAY_MB=5" $ROOT/etc/cirrusux/sleep.env && grep -qx "IGNORE_WAKE_GRACE_MIN=5" $ROOT/etc/cirrusux/sleep.env || fail "sleep.env: TV settings"
grep -qx "net.netfilter.nf_conntrack_acct=1" $ROOT/etc/sysctl.d/60-cirrusux-conntrack.conf && grep -q "sysctl -q -p" $T/calls || fail "conntrack byte counts"
# A fresh kernel has no nf_conntrack yet, so no nf_conntrack_acct to set:
# load it now, and at boot before sysctl runs.
grep -qx nf_conntrack $ROOT/etc/modules-load.d/cirrusux-conntrack.conf || fail "nf_conntrack not loaded at boot"
grep -q "modprobe nf_conntrack" $T/calls || fail "nf_conntrack not loaded before the sysctl"
[ "$(readlink $ROOT/usr/local/sbin/cirrusux-stay-awake)" = cirrusux-idle ] && [ "$(readlink $ROOT/usr/local/sbin/cirrusux-allow-sleep)" = cirrusux-idle ] || fail "stay-awake links"
grep -q "^IDLE_MIN=20" $ROOT/etc/cirrusux/sleep.env && grep -q 'IGNORE_CLIENTS="192.0.2.23"' $ROOT/etc/cirrusux/sleep.env || fail "sleep.env"
[ "$(stat -c %a $ROOT/usr/lib/systemd/system-sleep/cirrusux-idle)" = 755 ] || fail "sleep hook"
grep -qx cirrusux-idle.timer $T/enabled || fail "timer not on"
grep -q "STAY_AWAKE_BIN=/usr/local/sbin/cirrusux-stay-awake" $ROOT/etc/cirrusux/helper.d/sleep.env || fail "helper.d"
grep -qx conntrack $T/installed || fail "conntrack not installed"
$H/cirrusux-setup check sleep > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "sleep re-check"; }
echo "sleep: refuses the single setup; checker, timer, hook, stay-awake links, TV settings, byte counts and panel hookup; re-check clean"

# apps: Podman by default, the filter pointed at Podman, folders and user.
printf 'APPS_MEDIA_ROOTS="/srv/media /mnt/disk"\n' > $CONFIG
cat > $T/stub/id <<'S'
#!/bin/sh
case "$1 $2" in
"cirrusux-apps "*) [ -f "$STUBDIR/appsuser" ]; exit ;;
"-u cirrusux-apps") cut -d: -f1 "$STUBDIR/appsuser"; exit ;;
"-g cirrusux-apps") cut -d: -f2 "$STUBDIR/appsuser"; exit ;;
"-gn cirrusux-apps") echo cirrusux-apps; exit ;;
"alice "*) exit 0 ;;
"-nG alice") echo "alice $(cat "$STUBDIR/alice" 2>/dev/null)"; exit ;;
"cirrusux "*) exit 0 ;;
esac
exec /usr/bin/id "$@"
S
# useradd notes the IDs it was given (999 if none).
cat > $T/stub/useradd <<'S'
#!/bin/sh
u=999 g=999
while [ $# -gt 1 ]; do case "$1" in -u) u=$2; shift ;; -g) g=$2; shift ;; esac; shift; done
echo "$u:$g" > "$STUBDIR/appsuser"
S
cat > $T/stub/getent <<'S'
#!/bin/sh
grep -E "^$2:|^[^:]*:x:$2:" "$STUBDIR/groups" 2>/dev/null
S
printf '#!/bin/sh\necho "$3:x:$2:" >> "$STUBDIR/groups"\n' > $T/stub/groupadd
chmod +x $T/stub/getent $T/stub/groupadd
printf '#!/bin/sh\nexec /usr/bin/mkdir "$@"\n' > $T/stub/mkdir
printf '#!/bin/sh\necho "usermod $*" >> "$STUBDIR/calls"; echo "$2" > "$STUBDIR/$3"\n' > $T/stub/usermod
chmod +x $T/stub/id $T/stub/useradd $T/stub/mkdir $T/stub/usermod
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apps apply"; }
grep -qx podman $T/installed && grep -qx nftables $T/installed && grep -qx podman.socket $T/enabled || fail "podman"
grep -q "upstream /run/podman/podman.sock" $ROOT/etc/systemd/system/cirrusux-dockerfilter.service.d/podman.conf || fail "filter drop-in"
grep -qx "ReadWritePaths=" $ROOT/etc/systemd/system/cirrusux-dockerfilter.service.d/podman.conf || fail "drop-in keeps Docker's socket path"
grep -q "systemctl restart cirrusux-dockerfilter.socket" $T/calls || fail "filter not restarted after the drop-in"
grep -q "CONTAINER_RUNTIME=podman" $ROOT/etc/cirrusux/helper.d/apps.env && grep -q "MEDIA_ROOTS=/srv/media /mnt/disk" $ROOT/etc/cirrusux/helper.d/apps.env || fail "apps.env"
[ -d $ROOT/srv/cirrusux/apps ] && [ -d $ROOT/var/lib/cirrusux/apps ] || fail "folders"
[ ! -e $ROOT/etc/apparmor.d ] || fail "an AppArmor profile without AppArmor"
grep -q "media folder /srv/media doesn't exist yet" $T/out || fail "no warning for a missing media folder"
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "apps re-check"; }
# With AppArmor: the apps' profile is written and loaded, once, and a failed load is only a warning.
AA=$ROOT/sys/kernel/security/apparmor/profiles
/usr/bin/mkdir -p $ROOT/etc/apparmor.d $ROOT/sys/module/apparmor/parameters $ROOT/sys/kernel/security/apparmor
echo Y > $ROOT/sys/module/apparmor/parameters/enabled; echo "crun (unconfined)" > $AA
printf '#!/bin/sh\necho "apparmor_parser $*" >> "$STUBDIR/calls"; exit 1\n' > $T/stub/apparmor_parser; chmod +x $T/stub/apparmor_parser
$H/cirrusux-setup apply apps > $T/out 2>&1 && grep -q "profile for apps couldn't be loaded" $T/out || { cat $T/out; fail "a profile that doesn't load"; }
printf '#!/bin/sh\necho "apparmor_parser $*" >> "$STUBDIR/calls"; echo "cirrusux-app (enforce)" >> "%s"\n' "$AA" > $T/stub/apparmor_parser
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apps apply with AppArmor"; }
grep -q "^profile cirrusux-app " $ROOT/etc/apparmor.d/cirrusux-app && grep -q "apparmor_parser --replace --skip-cache $ROOT/etc/apparmor.d/cirrusux-app" $T/calls || { cat $T/out; fail "the apps' AppArmor profile"; }
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "re-check with AppArmor"; }
rm -rf $ROOT/etc/apparmor.d $ROOT/sys
printf 'APPS_RUNTIME=docker\n' > $CONFIG
$H/cirrusux-setup check apps > $T/out 2>&1 || true
grep -q "docker.service.d/cirrusux-stop.conf" $T/out || { cat $T/out; fail "Docker gets no time to stop apps at shutdown"; }
printf 'APPS_MEDIA_ROOTS="/srv/My Media"\n' > $CONFIG
$H/cirrusux-setup check apps > /dev/null 2>&1 && fail "a path with a space accepted"
# Values the helper would refuse must be refused here, or the panel loses every module.
for bad in 'APPS_DIR=/srv/apps/' 'APPS_DIR=/srv//apps' 'APPS_DIR=/srv/../apps' 'APPS_BIND=1.2.3' 'APPS_BIND=300.1.1.1' 'APPS_OWN=true'; do
	printf '%s\n' "$bad" > $CONFIG
	$H/cirrusux-setup check apps > /dev/null 2>&1 && fail "$bad accepted"
done
printf 'APPS_BIND=192.0.2.10\n' > $CONFIG
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 1 ] && { cat $T/out; fail "a good APPS_BIND refused"; }
printf 'APPS_MEDIA_ROOTS="/srv/media /mnt/disk"\nAPPS_OWN=yes\n' > $CONFIG
$H/cirrusux-setup apply apps > $T/out 2>&1 && grep -qx "APPS_OWN=yes" $ROOT/etc/cirrusux/helper.d/apps.env || { cat $T/out; fail "APPS_OWN not passed to the helper"; }
printf 'APPS_MEDIA_ROOTS="/srv/media /mnt/disk"\nAPPS_PLACES="/mnt/big/apps"\n' > $CONFIG
$H/cirrusux-setup apply apps > $T/out 2>&1 && grep -qx "APPS_PLACES=/mnt/big/apps" $ROOT/etc/cirrusux/helper.d/apps.env && [ -d $ROOT/mnt/big/apps ] || { cat $T/out; fail "APPS_PLACES not made or not passed to the helper"; }
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "re-check with APPS_PLACES"; }
# A place that shares a folder with the media could be swapped for a link.
for bad in /mnt/disk/apps /mnt /srv/cirrusux/apps/x /srv/media 'relative' '/mnt/a/../b'; do
	printf 'APPS_MEDIA_ROOTS="/srv/media /mnt/disk"\nAPPS_PLACES="%s"\n' "$bad" > $CONFIG
	$H/cirrusux-setup check apps > /dev/null 2>&1 && fail "APPS_PLACES=$bad accepted"
done
printf 'APPS_MEDIA_ROOTS="/srv/media /mnt/disk"\nAPPS_OWN=yes\n' > $CONFIG
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apps apply without places"; }
echo "apps: Podman with its socket, the filter pointed at it, folders, user and panel hookup; re-check clean"

# APPS_MEDIA_UID/GID: a fresh user gets the media's IDs and a media group;
# an existing one with other IDs is only warned about.
rm -f $T/appsuser
printf 'APPS_MEDIA_UID=1000\n' > $CONFIG
$H/cirrusux-setup check apps > /dev/null 2>&1 && fail "APPS_MEDIA_UID without APPS_MEDIA_GID accepted"
printf 'APPS_MEDIA_UID=1000\nAPPS_MEDIA_GID=1001\n' > $CONFIG
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apps apply with media IDs"; }
grep -qx "media:x:1001:" $T/groups && [ "$(cat $T/appsuser)" = 1000:1001 ] || fail "media group or user IDs"
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 0 ] || { cat $T/out; fail "re-check with media IDs"; }
echo 999:999 > $T/appsuser
$H/cirrusux-setup apply apps > $T/out 2>&1 || fail "apply with a user of other IDs"
grep -q "cirrusux-apps is 999:999, not 1000:1001" $T/out && [ "$(cat $T/appsuser)" = 999:999 ] || { cat $T/out; fail "existing user changed, or no warning"; }
echo "apps: media IDs make the user and the media group; an existing user is only warned about"

# APPS_MEDIA_USERS: the accounts named join the apps' group, which may write
# in the /srv/media setup makes. A check on a new machine lists it all, and
# says nothing a beginner can't use.
rm -rf $ROOT/srv/media $T/appsuser $T/alice; : > $T/installed
printf 'CIRRUS_ROLE=server\nCIRRUS_FEATURES="builds"\nAPPS_MEDIA_USERS="alice nobody-here"\nNET_TAILSCALE=no\n' > $CONFIG
$H/cirrusux-setup check network apps features > $T/out 2>&1; [ $? = 2 ] || { cat $T/out; fail "check with APPS_MEDIA_USERS"; }
grep -q "add alice to the cirrusux-apps group" $T/out && grep -q "let the cirrusux-apps group add files to /srv/media" $T/out || { cat $T/out; fail "the check leaves out the media's accounts"; }
grep -q "doesn't exist yet" $T/out && { cat $T/out; fail "a warning about the folder the same check says it makes"; }
[ "$(grep -c "install packages:.*nftables" $T/out)" = 1 ] || { cat $T/out; fail "a package is listed to install twice"; }
grep -q "= nothing to set up: no card" $T/out || { cat $T/out; fail "an empty network section"; }
[ ! -e $ROOT/srv/media ] && [ ! -e $T/alice ] || fail "a check changed something"
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apply with APPS_MEDIA_USERS"; }
[ "$(cat $T/alice)" = cirrusux-apps ] && [ "$(stat -c %a $ROOT/srv/media)" = 2775 ] || { cat $T/out; fail "alice can't add files to the media"; }
grep -q "no account named nobody-here" $T/out || fail "a name that is no account passes in silence"
grep -q "add alice to the cirrusux-apps group.* undo: gpasswd -d alice cirrusux-apps" $ROOT/var/lib/cirrusux/setup.log &&
	grep -q "add files to /srv/media (mode 2775; was 755) — undo: chmod g-s /srv/media; chmod 755 /srv/media" $ROOT/var/lib/cirrusux/setup.log || fail "the undo isn't logged: $(tail -3 $ROOT/var/lib/cirrusux/setup.log)"
: > $T/calls
$H/cirrusux-setup check apps > $T/out 2>&1; [ $? = 0 ] && ! grep -q usermod $T/calls || { cat $T/out; fail "re-check with APPS_MEDIA_USERS"; }
printf 'APPS_MEDIA_USERS="alice; rm -rf /"\n' > $CONFIG
$H/cirrusux-setup check apps > /dev/null 2>&1 && fail "an APPS_MEDIA_USERS that isn't names accepted"
# A folder you named, or without the setting: its permissions stay.
chmod g-s $ROOT/srv/media; chmod 755 $ROOT/srv/media; mkdir -p $ROOT/mnt/disk
printf 'APPS_MEDIA_ROOTS="/mnt/disk"\nAPPS_MEDIA_USERS="alice"\n' > $CONFIG
$H/cirrusux-setup apply apps > $T/out 2>&1 || { cat $T/out; fail "apply with another media folder"; }
[ "$(stat -c %a $ROOT/mnt/disk)" = 755 ] && [ "$(stat -c %a $ROOT/srv/media)" = 755 ] || fail "a folder setup didn't make was opened"
echo "apps: APPS_MEDIA_USERS lets accounts add files to /srv/media, logged with its undo; re-check clean"
