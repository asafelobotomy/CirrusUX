#!/bin/bash
# Run by run.sh inside `unshare -r`: `cirrusux-setup settings` and
# `panel-setup`, what the panel's setup changes, against a scratch ROOT.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/root/etc/cirrusux $T/rel/bin
ln -s "$H/.." $T/rel/deploy
for b in agent helper dockerfilter gateway idle; do echo "binary $b" > $T/rel/bin/cirrusux-$b; done
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"; echo "systemctl $*" >> "$STUBDIR/calls"
case "$1" in
is-enabled|is-active) grep -qx "$3" "$f" ;;
enable) shift; [ "$1" = --now ] && shift; for u; do echo "$u" >> "$f"; done ;;
disable) shift; [ "$1" = --now ] && shift; sed -i "/^$1\$/d" "$f" ;;
*) exit 0 ;;
esac
S
printf '#!/bin/sh\nprintf "install ok installed"\n' > $T/stub/dpkg-query
printf '#!/bin/sh\necho atlas\n' > $T/stub/hostname
for c in sysctl modprobe; do printf '#!/bin/sh\nexit 0\n' > $T/stub/$c; done
chmod +x $T/stub/*
export STUBDIR=$T PATH=$T/stub:$PATH ROOT=$T/root NO_CHOWN=1 CIRRUS_INIT=systemd CONFIG=$T/root/etc/cirrusux/host.env
W=$ROOT/var/lib/cirrusux/setup-window
fail() { echo "FAIL: $*"; cat $T/out 2>/dev/null; exit 1; }
setup() { $H/cirrusux-setup "$@" > $T/out 2>&1; }
refused() { cp $CONFIG $T/before; setup "$@" && fail "accepted: $*"; cmp -s $CONFIG $T/before || fail "host.env changed by: $*"; }
KEY=age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq

cat > $CONFIG <<C
# The owner's own note stays.
HOST_MODULES="backup security sleep"
CIRRUS_ROLE=server
CIRRUS_RELEASE=$T/rel
BACKUP_AGE_RECIPIENT=$KEY
C
setup apply || fail "first apply"
: > $T/calls
mkdir -p $ROOT/var/lib/systemd/timers && touch -d 2020-01-01 $ROOT/var/lib/systemd/timers/stamp-cirrusux-backup.timer

setup settings SLEEP_IDLE_MIN=0 "BACKUP_SCHEDULE=Mon,Fri *-*-* 03:30; Mon,Fri *-*-* 15:30" BACKUP_KEEP=14 SEC_AV_SCHEDULE=off || fail "settings"
[ "$(grep -c '^OnCalendar=Mon,Fri \*-\*-\* ' $ROOT/etc/systemd/system/cirrusux-backup.timer)" = 2 ] || fail "two backup times"
grep -q '^BACKUP_KEEP=14' $ROOT/etc/cirrusux/backup.env || fail "backups kept"
grep -qx 'IDLE_MIN=0' $ROOT/etc/cirrusux/sleep.env || fail "never sleep"
grep -qx cirrusux-av-scan.timer $T/enabled && fail "the scan's timer is still on"
grep -q "restart cirrusux-backup.timer" $T/calls || fail "the running timer kept its old times"
[ "$(stat -c %Y $ROOT/var/lib/systemd/timers/stamp-cirrusux-backup.timer)" -gt 1700000000 ] || fail "a new time before now would run at once, as a missed run"
grep -q "The owner's own note stays" $CONFIG || fail "comment lost"
grep -q "settings: set .*BACKUP_KEEP.* undo: restore" $ROOT/var/lib/cirrusux/setup.log || fail "not logged with its undo"
echo "settings: schedules, sleep, scan and backups kept; the timer restarts; logged with its undo"
: > $T/calls
setup settings SLEEP_IDLE_MIN=0 BACKUP_KEEP=14 || fail "the same again"
grep -q "Nothing to change" $T/out && [ ! -s $T/calls ] || fail "the same settings changed something"
setup settings "SEC_AV_SCHEDULE=*-*-01 04:00" || fail "monthly scan"
grep -qx cirrusux-av-scan.timer $T/enabled && grep -qx 'OnCalendar=\*-\*-01 04:00' $ROOT/etc/systemd/system/cirrusux-av-scan.timer || fail "scan timer back on"
echo "settings: the same again changes nothing; the scan's timer comes back"

for bad in 'BACKUP_KEEP=1' 'BACKUP_SCHEDULE=*-*-* 03:30"; touch /tmp/x; "' 'BACKUP_SCHEDULE=daily' 'BACKUP_SCHEDULE=$(id) 03:30' 'BACKUP_DIR=/' 'CIRRUS_FEATURES=root' \
	'CIRRUS_FEATURES=git"' 'SLEEP_IDLE_MIN=' 'SLEEP_IDLE_MIN' 'HOST_MODULES=x' "SEC_AV_SCHEDULE=off
X=1" 'PATH=/tmp'; do
	refused settings BACKUP_KEEP=7 "$bad"
done
echo "settings: anything outside the fixed choices is refused, and nothing is written"

# Pages: the features module joins HOST_MODULES by itself.
setup settings "CIRRUS_FEATURES=accounts network" || fail "pages"
grep -q '^HOST_MODULES="backup security sleep features"' $CONFIG && grep -qx "ACCESS=yes" $ROOT/etc/cirrusux/helper.d/features.env || fail "features module"
setup settings "CIRRUS_FEATURES=" || fail "pages off"
grep -q "ACCESS=yes" $ROOT/etc/cirrusux/helper.d/features.env && fail "still on"
echo "settings: pages switch on and off"

# A module that can't be applied leaves the settings as they were.
rm $T/rel/bin/cirrusux-idle
refused settings SLEEP_IDLE_MIN=30 BACKUP_KEEP=7
grep -q "settings are back as they were: .*no .*cirrusux-idle" $T/out || fail "why it failed"
grep -q '^BACKUP_KEEP=14' $ROOT/etc/cirrusux/backup.env || fail "backup.env kept a setting that was taken back"
echo "binary idle" > $T/rel/bin/cirrusux-idle
# A key set twice: the later line would win over what setup writes.
printf 'BACKUP_KEEP=3\nBACKUP_KEEP=30\n' >> $CONFIG
sed -i '0,/^BACKUP_KEEP/{/^BACKUP_KEEP="14"/d}' $CONFIG
refused settings BACKUP_KEEP=7
grep -q "edit it by hand" $T/out || fail "a key set twice"
echo "settings: a failure puts host.env back and says why"

# The window: a week, closed by --finish or by hand, never by a failure.
[ ! -e $W ] || fail "a window nobody opened"
setup panel-setup || fail "panel-setup"
left=$(($(cat $W) - $(date +%s)))
[ $left -gt 600000 ] && [ $left -le 604800 ] && [ "$(stat -c %a $W)" = 640 ] || fail "window of $left seconds, or open to other accounts"
refused settings --finish BACKUP_KEEP=2
[ -e $W ] || fail "a failed request closed the window"
setup settings --finish || fail "finish"
[ ! -e $W ] || fail "finish left the window open"
setup panel-setup && setup panel-setup --close && [ ! -e $W ] || fail "closing it by hand"
setup panel-setup --forever && fail "panel-setup with an unknown option"
echo "panel-setup: a week, closed when setup finishes"
