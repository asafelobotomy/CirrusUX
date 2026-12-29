#!/bin/bash
# Run by run.sh inside `unshare -r`, against a scratch ROOT with stand-ins.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/root/etc $T/root/usr/share
ln -s /usr/share/zoneinfo $T/root/usr/share/zoneinfo
ln -s /usr/share/zoneinfo/UTC $T/root/etc/localtime
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; [ -f "$f" ] || echo apt-daily-upgrade.timer > "$f"
case "$1" in
is-enabled) grep -qx "$3" "$f" ;;
disable) sed -i "/^$3\$/d" "$f" ;;
*) exit 0 ;;
esac
S
cat > $T/stub/timedatectl <<'S'
#!/bin/sh
ln -sf "/usr/share/zoneinfo/$2" "$ROOT/etc/localtime"
S
printf '#!/bin/sh\necho "useradd $*" >> "$STUBDIR/calls"; touch "$STUBDIR/user"\n' > $T/stub/useradd
printf '#!/bin/sh\n[ "$1" = cirrusux ] && { [ -f "$STUBDIR/user" ]; exit; }\nexec /usr/bin/id "$@"\n' > $T/stub/id
chmod +x $T/stub/*
export STUBDIR=$T PATH=$T/stub:$PATH ROOT=$T/root NO_CHOWN=1 CONFIG=$T/root/etc/cirrusux/host.env
fail() { echo "FAIL: $*"; exit 1; }
printf 'HOST_TZ=Europe/London\n' > $T/host.env; export CONFIG=$T/host.env

$H/cirrusux-setup check base > $T/out; [ $? = 2 ] || fail check
grep -q "create system user cirrusux" $T/out && grep -q "set the time zone to Europe/London" $T/out && grep -q "switch off apt-daily-upgrade.timer" $T/out || { cat $T/out; fail "check output"; }
echo "1 check: user, time zone and automatic updates to change"
$H/cirrusux-setup apply base > /dev/null || fail apply
[ "$(readlink $ROOT/etc/localtime)" = /usr/share/zoneinfo/Europe/London ] || fail "zone"
[ -d $ROOT/etc/cirrusux ] && [ "$(stat -c %a $ROOT/etc/cirrusux)" = 750 ] || fail "conf dir"
$H/cirrusux-setup check base > $T/out; [ $? = 0 ] || { cat $T/out; fail "re-check"; }
echo "2 apply, then re-check is clean"
# The log names every path and package: not for other accounts. Its times
# are UTC, so the zone changed above doesn't show as two zones in one run.
L=$ROOT/var/lib/cirrusux/setup.log
[ "$(stat -c %a $L)" = 640 ] || fail "setup.log is open to other accounts ($(stat -c %a $L))"
grep -qv '^....-..-.. ..:.. UTC base: ' $L && fail "a log line without a UTC time: $(cat $L)"
chmod 644 $L
$H/cirrusux-setup check base > $T/out; [ $? = 2 ] && grep -q "close /var/lib/cirrusux/setup.log to other accounts" $T/out || { cat $T/out; fail "an older, open log isn't noticed"; }
$H/cirrusux-setup apply base > /dev/null && [ "$(stat -c %a $L)" = 640 ] || fail "an older, open log isn't closed"
echo "2b the log is for root and cirrusux only, with times in UTC"
printf 'HOST_TZ=Mars/Olympus\n' > $CONFIG
$H/cirrusux-setup check base > /dev/null 2>&1 && fail "bad zone accepted"
echo "3 an unknown zone is refused"
