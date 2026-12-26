#!/bin/bash
# Run by run.sh inside `unshare -r`: root in a private user namespace,
# with stand-ins for systemctl and id, against a scratch ROOT.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/root/etc/cirrusux $T/rel/bin
ln -s "$H/.." $T/rel/deploy
for b in agent helper dockerfilter gateway; do echo "binary $b v1" > $T/rel/bin/cirrusux-$b; done
echo "binary cli v1" > $T/rel/bin/cirrusux
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"; echo "systemctl $*" >> "$STUBDIR/calls"
case "$1" in
is-enabled) grep -qx "$3" "$f" ;;
is-active) grep -qx "$3" "$f" ;;
enable) shift; [ "$1" = --now ] && shift; for u; do echo "$u" >> "$f"; done ;;
*) exit 0 ;;
esac
S
printf '#!/bin/sh\n[ "$1" = cirrusux ] && exit 0\nexec /usr/bin/id "$@"\n' > $T/stub/id
# sudo (and so visudo) counts as installed; visudo itself is the real one.
printf '#!/bin/sh\nprintf "install ok installed"\n' > $T/stub/dpkg-query
chmod +x $T/stub/*
export STUBDIR=$T PATH=$T/stub:$PATH ROOT=$T/root NO_CHOWN=1 CONFIG=$T/root/etc/cirrusux/host.env CIRRUS_RELEASE=$T/rel
printf 'CIRRUS_ROLE=single\nCIRRUS_SERVER_NAME=atlas\n' > $CONFIG
fail() { echo "FAIL: $*"; exit 1; }
E=$ROOT/etc/cirrusux

$H/cirrusux-setup check cirrusux > $T/out; [ $? = 2 ] || fail "check"
[ ! -e $E/gateway.env ] || fail "check wrote a file"
echo "1 check reports, writes nothing"

$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail apply; }
[ "$(stat -c %a $ROOT/etc/sudoers.d/cirrusux)" = 440 ] || fail "sudoers mode"
[ "$(readlink $ROOT/usr/local/sbin/cirrusux-setup)" = "$T/rel/deploy/host/cirrusux-setup" ] || fail "cirrusux-setup not linked onto the PATH"
[ "$(stat -c %a $ROOT/usr/local/bin/cirrusux)" = 755 ] || fail "command line tool not installed"
t1=$(grep ^CIRRUS_AGENT_TOKEN= $E/gateway.env | cut -d= -f2); t2=$(grep ^CIRRUS_AGENT_TOKEN= $E/agent.env | cut -d= -f2)
[ ${#t1} = 64 ] && [ "$t1" = "$t2" ] || fail "token not shared ($t1 / $t2)"
grep -q "^CIRRUS_SETUP=single" $E/gateway.env && grep -q "^CIRRUS_SERVER_NAME=atlas" $E/gateway.env || fail "gateway.env values"
grep -qx cirrusux-agent.service $T/enabled || fail "agent not started"
grep -qx cirrusux-gateway.service $T/enabled && fail "gateway started with a placeholder left"
grep -q "stays off until /etc/cirrusux/gateway.env is filled in: CIRRUS_ALLOWED_USERS" $T/out || fail "no placeholder warning"
echo "2 apply installs, shares a token, starts the agent, holds the gateway back"

sed -i 's/^CIRRUS_ALLOWED_USERS=.*/CIRRUS_ALLOWED_USERS=me@example.com/' $E/gateway.env
$H/cirrusux-setup apply cirrusux > /dev/null 2>&1
grep -qx cirrusux-gateway.service $T/enabled || fail "gateway not started once filled in"
$H/cirrusux-setup check cirrusux > $T/out 2>&1; rc=$?; [ $rc = 0 ] || { cat $T/out; fail "re-check $rc"; }
grep -q "me@example.com" $E/gateway.env || fail "config overwritten"
echo "3 filled in: gateway starts; re-check is clean; config left alone"

echo "binary agent v2" > $T/rel/bin/cirrusux-agent
: > $T/calls
$H/cirrusux-setup apply cirrusux > $T/out 2>&1
grep -q "restart cirrusux-agent.service" $T/calls || fail "no restart after new binary"
[ -f $ROOT/var/lib/cirrusux/previous/cirrusux-agent ] && ! grep -q v2 $ROOT/var/lib/cirrusux/previous/cirrusux-agent || fail "old binary not kept"
ls $ROOT/usr/local/bin/ | grep -q "\.bak-" && fail "a dated copy of a binary left on the PATH"
echo "4 new binary: old one kept, agent restarted"

echo "binary cli v2" > $T/rel/bin/cirrusux
: > $T/calls
$H/cirrusux-setup apply cirrusux > $T/out 2>&1
grep -q v2 $ROOT/usr/local/bin/cirrusux || fail "command line tool not replaced"
grep -q restart $T/calls && fail "a new command line tool restarted a service"
rm $T/rel/bin/cirrusux
$H/cirrusux-setup check cirrusux > $T/out 2>&1 || { cat $T/out; fail "a release without the command line tool"; }
echo "4b command line tool: replaced without a restart; a release may lack it"

printf 'CIRRUS_ROLE=single\nCIRRUS_ACTIONS=no\n' > $CONFIG
$H/cirrusux-setup apply cirrusux > /dev/null 2>&1
tail -1 $ROOT/etc/sudoers.d/cirrusux | grep -q "NOPASSWD: CIRRUS_READ$" || fail "read-only sudoers"
echo "5 CIRRUS_ACTIONS=no: read-only sudoers rule"

# An older gateway kept its files in /var/lib/cirrusux, which is root's.
sed -i 's|^CIRRUS_DATA_DIR=.*|CIRRUS_DATA_DIR=/var/lib/cirrusux|' $E/gateway.env
echo '{"version":3}' > $ROOT/var/lib/cirrusux/ui.json
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply with old data"; }
grep -qx "CIRRUS_DATA_DIR=/var/lib/cirrusux-gateway" $E/gateway.env && grep -q "me@example.com" $E/gateway.env || fail "data dir not moved in gateway.env, or the rest lost"
[ -f $ROOT/var/lib/cirrusux-gateway/ui.json ] && [ ! -e $ROOT/var/lib/cirrusux/ui.json ] || fail "gateway files not moved"
$H/cirrusux-setup check cirrusux > /dev/null 2>&1 || fail "re-check after the move"
echo "6 an older gateway's files move to its own folder"

# sudo-rs (Ubuntu 26.04's sudo) rejects a whole file over one setting it
# doesn't know, such as requiretty, so setup would stop at visudo.
for f in $H/../server/sudoers-cirrusux $H/../gateway/sudoers-cirrusux-*; do
	grep -q requiretty "$f" && fail "$(basename "$f") uses requiretty, which sudo-rs rejects"
done
echo "7 the sudoers files use only settings sudo-rs knows too"

# A split setup's gateway machine gets the helper and one rule, so the
# panel can upgrade CirrusUX there; CIRRUS_ACTIONS=no takes the rule away.
G=$T/groot; mkdir -p $G/etc/cirrusux
printf 'CIRRUS_ROLE=gateway\nCIRRUS_ALLOWED_USERS=me@example.com\n' > $G/etc/cirrusux/host.env
ROOT=$G CONFIG=$G/etc/cirrusux/host.env $H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply on a gateway"; }
U=$G/etc/sudoers.d/cirrusux-upgrade
[ -f $U ] && [ "$(stat -c %a $U)" = 440 ] || fail "no upgrade rule on the gateway: $(cat $T/out)"
grep -q "cirrusux-helper self-upgrade \*" $U && grep -q "cirrusux-helper self-rollback," $U && grep -q "cirrusux-helper setup-apply \*" $U || fail "upgrade rule content"
grep -q "journal\|app-job\|account" $U && fail "the gateway's rule allows more than its own"
[ "$(grep -c cirrusux-helper $U | tr -d ' ')" -ge 2 ] && ! grep -v '^#' $U | grep -q "app-job\|os-upgrade\|journal" || fail "the gateway's rule allows more than upgrades"
grep -q "binary helper" $G/usr/local/sbin/cirrusux-helper || fail "no helper on the gateway"
[ ! -e $G/etc/sudoers.d/cirrusux ] && [ ! -e $G/usr/local/bin/cirrusux-agent ] || fail "the gateway got the server's files"
ROOT=$G CONFIG=$G/etc/cirrusux/host.env $H/cirrusux-setup check cirrusux > /dev/null 2>&1 || fail "gateway re-check not clean"
printf 'CIRRUS_ROLE=gateway\nCIRRUS_ALLOWED_USERS=me@example.com\nCIRRUS_ACTIONS=no\n' > $G/etc/cirrusux/host.env
ROOT=$G CONFIG=$G/etc/cirrusux/host.env $H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply with CIRRUS_ACTIONS=no"; }
[ ! -e $U ] || fail "CIRRUS_ACTIONS=no left the upgrade rule"
echo "8 a gateway machine gets the helper and only the upgrade rule; CIRRUS_ACTIONS=no removes it"

# CIRRUS_LOCAL=yes: the panel on the local network with its own password,
# so a new gateway.env needs no Tailscale login and the gateway starts.
L=$T/lroot; mkdir -p $L/etc/cirrusux; : > $T/enabled
printf 'CIRRUS_ROLE=single\nCIRRUS_LOCAL=yes\nCIRRUS_LOCAL_PORT=9443\n' > $L/etc/cirrusux/host.env
ROOT=$L CONFIG=$L/etc/cirrusux/host.env $H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply with CIRRUS_LOCAL"; }
grep -qx "CIRRUS_LOCAL_LISTEN=:9443" $L/etc/cirrusux/gateway.env || fail "no CIRRUS_LOCAL_LISTEN: $(cat $T/out)"
grep -qx "CIRRUS_ALLOWED_USERS=" $L/etc/cirrusux/gateway.env || fail "a login placeholder left with CIRRUS_LOCAL"
grep -qx cirrusux-gateway.service $T/enabled || fail "gateway held back with CIRRUS_LOCAL: $(cat $T/out)"
grep -q "cirrusux-setup panel-passwd" $T/out || fail "no word about the missing password"
ROOT=$L CONFIG=$L/etc/cirrusux/host.env $H/cirrusux-setup check cirrusux > $T/out 2>&1 || { cat $T/out; fail "re-check with CIRRUS_LOCAL"; }
[ "$(grep -c '^CIRRUS_LOCAL_LISTEN=' $L/etc/cirrusux/gateway.env)" = 1 ] || fail "CIRRUS_LOCAL_LISTEN added twice"
ROOT=$L CONFIG=$L/etc/cirrusux/host.env $H/cirrusux-setup panel-passwd < /dev/null > $T/out 2>&1 && fail "panel-passwd without a terminal"
grep -q "run it in a terminal" $T/out || fail "panel-passwd's refusal: $(cat $T/out)"
printf 'CIRRUS_ROLE=single\nCIRRUS_LOCAL=yes\nCIRRUS_LOCAL_PORT=80\n' > $L/etc/cirrusux/host.env
ROOT=$L CONFIG=$L/etc/cirrusux/host.env $H/cirrusux-setup check cirrusux > $T/out 2>&1 && fail "port 80 accepted"
echo "9 CIRRUS_LOCAL=yes opens the local address once, needs no login, asks for a password"
