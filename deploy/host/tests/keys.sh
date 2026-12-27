#!/bin/bash
# Run by run.sh inside `unshare -r`, with a real helper in $HELPER_BIN: the
# keys for stored secrets, the env files they lock, and back again, against
# scratch ROOTs. There systemd's own protection isn't used, so the keys are
# files for root.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/rel/bin
ln -s "$H/.." $T/rel/deploy
for b in agent dockerfilter gateway; do echo "binary $b" > $T/rel/bin/cirrusux-$b; done
cp "$HELPER_BIN" $T/rel/bin/cirrusux-helper
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"; echo "systemctl $*" >> "$STUBDIR/calls"
case "$1" in
is-enabled|is-active) grep -qx "$3" "$f" ;;
enable) shift; [ "$1" = --now ] && shift; for u; do echo "$u" >> "$f"; done ;;
*) exit 0 ;;
esac
S
printf '#!/bin/sh\n[ "$1" = cirrusux ] && exit 0\nexec /usr/bin/id "$@"\n' > $T/stub/id
printf '#!/bin/sh\nprintf "install ok installed"\n' > $T/stub/dpkg-query
chmod +x $T/stub/*
export STUBDIR=$T PATH=$T/stub:$PATH NO_CHOWN=1 CIRRUS_RELEASE=$T/rel CIRRUS_INIT=systemd STAMP=20260101-0000
fail() { echo "FAIL: $*"; exit 1; }
use() { export ROOT=$T/$1 CONFIG=$T/$1/etc/cirrusux/host.env; E=$ROOT/etc/cirrusux; mkdir -p $E; }
get() { sed -n "s/^$2=//p" $E/$1; }
opened() { get $2 $3 | tr -d '\n' | CIRRUS_KEYS_ROOT=$ROOT $T/rel/bin/cirrusux-helper keys open $1 $3; }

use one
printf 'CIRRUS_ROLE=single\nCIRRUS_SERVER_NAME=atlas\nCIRRUS_ALLOWED_USERS=me@example.com\n' > $CONFIG
$H/cirrusux-setup check cirrusux > $T/out 2>&1; [ $? = 2 ] || { cat $T/out; fail check; }
grep -q "make the gateway's key" $T/out && [ ! -e $ROOT/var/lib/cirrusux-keys/gateway.key ] || { cat $T/out; fail "check didn't only say it"; }
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail apply; }
for p in root gateway agent; do [ "$(stat -c '%a %s' $ROOT/var/lib/cirrusux-keys/$p.key)" = "600 32" ] || fail "$p's key"; done
[ "$(stat -c %a $ROOT/var/lib/cirrusux-keys)" = 700 ] || fail "the keys' folder"
for p in gateway agent; do
	grep -qx "LoadCredential=cirrusux-$p-key:/var/lib/cirrusux-keys/$p.key" $ROOT/etc/systemd/system/cirrusux-$p.service.d/key.conf || fail "$p's unit doesn't get its key"
	case "$(get $p.env CIRRUS_AGENT_TOKEN)" in sealed:1:CIRRUS_AGENT_TOKEN:*) ;; *) fail "$p.env holds its token in the open" ;; esac
done
t=$(opened gateway gateway.env CIRRUS_AGENT_TOKEN)
[ ${#t} = 64 ] && [ "$t" = "$(opened agent agent.env CIRRUS_AGENT_TOKEN)" ] || fail "the two don't share a token"
grep -rq "$t" $ROOT $T/out && fail "the token is somewhere in the open"
$H/cirrusux-setup check cirrusux > $T/out 2>&1 || { cat $T/out; fail "a second check isn't clean"; }
echo "1 a new install makes the keys, hands them to the services and never writes the token in the open"

# What an earlier release left, with a dated copy of it.
sed -i "s/^CIRRUS_AGENT_TOKEN=.*/CIRRUS_AGENT_TOKEN=$t/" $E/gateway.env
printf 'ASSISTANT_API_KEY=sk-in-the-open\n' >> $E/gateway.env
cp $E/gateway.env $E/gateway.env.bak-20251201-1200
printf 'ROUTER_URL=http://127.0.0.1:1\nROUTER_USER=admin\nROUTER_PASSWORD='"'it'\\\\''s \"in\" the open'"'\nSERVER_MAC=52:54:00:12:34:56\n' > $E/router.env; chmod 600 $E/router.env
$H/cirrusux-setup check cirrusux > $T/out 2>&1; [ $? = 2 ] || fail "secrets in the open went unnoticed"
grep -q "lock in /etc/cirrusux/gateway.env and its dated copies: CIRRUS_AGENT_TOKEN ASSISTANT_API_KEY" $T/out && grep -q "lock ROUTER_PASSWORD" $T/out || { cat $T/out; fail "not said"; }
grep -q "sk-in-the-open" $E/gateway.env || fail "check changed something"
: > $T/calls
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail apply; }
grep -rq "$t\|in the open\|in-the-open" $E $T/out && fail "still in the open: $(grep -rl "$t\|in the open\|in-the-open" $E)"
[ "$(opened gateway gateway.env ASSISTANT_API_KEY)" = sk-in-the-open ] || fail "the key changed"
[ "$(opened root router.env ROUTER_PASSWORD)" = "it's \"in\" the open" ] || fail "the router's password changed"
grep -q "restart cirrusux-gateway.service" $T/calls || fail "the gateway wasn't restarted"
$H/cirrusux-setup check cirrusux > $T/out 2>&1 || { cat $T/out; fail "check after locking isn't clean"; }
CIRRUS_HELPER=$T/helper CIRRUS_ROUTER_ENV=$E/router.env sh "$H/../gateway/cirrusux-router-check" > $T/out 2>&1 && fail "no helper, yet it went on"
echo "2 what an earlier release left in the open is locked, dated copies too; then check is clean"

# Back to a release from before: the shell must read the same password.
( set -e; HERE=$H MODE=apply; . $H/lib.sh; . $H/keys.sh; keys_unlock_all ) > $T/out 2>&1 || { cat $T/out; fail "unlock"; }
[ "$(get gateway.env CIRRUS_AGENT_TOKEN)" = "$t" ] && [ "$(. $E/router.env; echo "$ROUTER_PASSWORD")" = "it's \"in\" the open" ] || fail "not written back"
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply again"; }
echo "3 written back for an older release, and locked again by the next upgrade"

# The keys come back from an unpacked backup.
mkdir -p $T/back/run; CIRRUS_KEYS_ROOT=$ROOT $T/rel/bin/cirrusux-helper keys export $T/back/run/cirrusux-backup-keys || fail export
rm -r $ROOT/var/lib/cirrusux-keys
$H/cirrusux-setup restore-keys $T/nothing > $T/out 2>&1 && fail "restored from nothing"
$H/cirrusux-setup restore-keys $T/back > $T/out 2>&1 || { cat $T/out; fail restore-keys; }
[ "$(opened gateway gateway.env CIRRUS_AGENT_TOKEN)" = "$t" ] || fail "the restored key doesn't open the token"
echo "4 restore-keys puts a backup's keys back"

# A split setup: pair and join lock the token on both sides.
use gw
printf 'CIRRUS_ROLE=gateway\nCIRRUS_ALLOWED_USERS=me@example.com\nCIRRUS_PAIR_URL=https://gw.example.net/agent/snapshot\n' > $CONFIG
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply gateway"; }
[ -x $ROOT/usr/local/sbin/cirrusux-helper ] && [ ! -e $ROOT/var/lib/cirrusux-keys/agent.key ] || fail "the gateway's machine"
$H/cirrusux-setup pair > $T/out 2>&1 || { cat $T/out; fail pair; }
code=$(grep -o 'cirrusux1:.*' $T/out)
$H/cirrusux-setup pair 2>/dev/null | grep -qF "$code" || fail "pairing again made another token"
t=$(opened gateway gateway.env CIRRUS_AGENT_TOKEN)
use srv
printf 'CIRRUS_ROLE=server\n' > $CONFIG
$H/cirrusux-setup apply cirrusux > $T/out 2>&1 || { cat $T/out; fail "apply server"; }
$H/cirrusux-setup join <<<"$code" > $T/out 2>&1 || { cat $T/out; fail join; }
[ "$(opened agent agent.env CIRRUS_AGENT_TOKEN)" = "$t" ] && ! grep -rq "$t" $T/gw $T/srv || fail "the token isn't locked on both sides"
$H/cirrusux-setup join <<<"$code" 2>&1 | grep -q "already reports" || fail "joining again isn't seen"
echo "5 pair and join lock the token on both machines"
