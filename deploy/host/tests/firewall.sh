#!/bin/bash
# Run by run.sh inside `unshare -rn`: root in a private user and network
# namespace, so the real firewall is never touched.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/root/etc/cirrusux
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"
case "$1" in
is-enabled) grep -qx "$3" "$f" ;;
enable) echo "$2" >> "$f" ;;
*) exit 0 ;;
esac
S
# nft itself is real here; the package is reported as installed.
printf '#!/bin/sh\nprintf "install ok installed"\n' > $T/stub/dpkg-query
chmod +x $T/stub/systemctl $T/stub/dpkg-query
export STUBDIR=$T PATH=$T/stub:$PATH ROOT=$T/root NO_CHOWN=1 NO_SYSTEMD=1 NO_SESSION_SCAN=1 CONFIG=$T/root/etc/cirrusux/host.env
printf 'FIREWALL_ALLOW="192.0.2.0/24 fd00::/8"\nFIREWALL_CONFIRM_SECONDS=3\nFIREWALL_PUBLIC_TCP="80 443"\n' > $CONFIG
fail() { echo "FAIL: $*"; exit 1; }

$H/cirrusux-setup check firewall > $T/out; rc=$?
[ $rc = 2 ] || fail "check exit $rc"; grep -q "policy drop" $T/out || fail "check shows no ruleset"
grep -q 'tcp dport { 80, 443 } ct status dnat accept' $T/out || fail "public ports not accepted for containers (forward chain)"
awk '/chain forward/{f=1} f&&/dnat accept/{a=NR} f&&/dnat drop/{d=NR} END{exit !(a&&d&&a<d)}' $T/out || fail "dnat accept must come before the dnat drop"
grep -q 'iifname "podman\*" .* th dport 53 accept' $T/out || fail "apps on a network of their own can't look each other up"
bridge=$(sed -n 's/^\tBridge *= "\(.*\)"$/\1/p' $H/../../internal/build/container.go)
[ -n "$bridge" ] && grep -q "iifname \"$bridge\" .* th dport 53 accept" $T/out || fail "builds (on $bridge) can't look up names"
echo "1 check reports the change; public ports open to containers too"

$H/cirrusux-setup apply firewall >/dev/null || fail apply
nft list table inet cirrusux | grep -q "policy drop" || fail "not loaded"
[ -f $ROOT/var/lib/cirrusux/firewall/pending ] || fail "no pending marker"
echo "2 apply loads it"
# The rollback is due after 3 s; allow a busy machine up to 20.
for _ in $(seq 40); do nft list table inet cirrusux >/dev/null 2>&1 || break; sleep 0.5; done
nft list table inet cirrusux >/dev/null 2>&1 && fail "not rolled back"
echo "3 unconfirmed: rolled back by itself"

$H/cirrusux-setup apply firewall >/dev/null || fail apply2
$H/cirrusux-setup firewall-confirm >/dev/null || fail confirm
grep -q "FIREWALL_CHECKS=inet/cirrusux/input:drop" $ROOT/etc/cirrusux/helper.d/firewall.env || fail "panel checks not written on confirm"
sleep 5; sleep 1
nft list table inet cirrusux >/dev/null 2>&1 || fail "confirmed ruleset vanished"
[ -f $ROOT/etc/cirrusux/firewall.nft ] || fail "not saved"
grep -qx cirrusux-firewall.service $T/enabled || fail "boot unit not enabled"
echo "4 confirmed: kept, saved, loaded at boot"

$H/cirrusux-setup check firewall > $T/out; rc=$?
[ $rc = 0 ] || { cat $T/out; fail "second check exit $rc"; }
echo "5 re-check: nothing to change"

printf 'FIREWALL_ALLOW="192.0.2.0/24"\nFIREWALL_TAILSCALE=no\nFIREWALL_CONFIRM_SECONDS=3\n' > $CONFIG
SSH_CONNECTION="203.0.113.5 5000 192.0.2.2 22" $H/cirrusux-setup apply firewall > $T/out 2>&1 && fail "lockout not refused"
grep -q "would be cut off" $T/out || fail "wrong lockout message"
SSH_CONNECTION="192.0.2.77 5000 192.0.2.2 22" $H/cirrusux-setup check firewall > /dev/null; [ $? = 2 ] || fail "allowed client refused"
# sudo and run0 drop SSH_CONNECTION: the session is found in the parent.
SSH_CONNECTION="203.0.113.5 5000 192.0.2.2 22" NO_SESSION_SCAN= bash -c "unset SSH_CONNECTION; $H/cirrusux-setup check firewall; rc=\$?; exit \$rc" > $T/out 2>&1 && fail "lockout not seen through sudo (SSH_CONNECTION only in the parent)"
grep -q "203.0.113.5" $T/out || { cat $T/out; fail "lockout message"; }
echo "6 lockout guard: refuses an SSH client outside the allowed networks"

$H/cirrusux-setup apply firewall >/dev/null
$H/cirrusux-setup firewall-rollback >/dev/null || fail rollback
nft list table inet cirrusux | grep -q "100.64.0.0/10" || fail "manual rollback didn't restore the confirmed table"
cmp -s $ROOT/var/lib/cirrusux/firewall/$(ls $ROOT/var/lib/cirrusux/firewall | grep -- -before.nft | tail -1) $ROOT/etc/cirrusux/firewall.nft || fail "the earlier ruleset isn't the one loaded at boot"
SSH_CONNECTION="192.0.2.77 5000 192.0.2.2 22" $H/cirrusux-setup check firewall > /dev/null; [ $? = 2 ] || fail "check doesn't see host.env's rules as a change after the rollback"
echo "7 manual rollback restores the earlier ruleset"

# A device beside this machine that isn't allowed, a container, and one that is
# allowed: real packets, each in a network namespace of its own. A closed port
# answers "refused" at once when the packet arrives, and nothing when dropped.
if command -v ip >/dev/null && echo 1 2>/dev/null > /proc/sys/net/ipv4/ip_forward; then
	PIDS=""; trap 'kill $PIDS 2>/dev/null; rm -rf "$T"' EXIT
	# box NAME IFACE ADDRESS GATEWAY-ADDRESS: a namespace joined to this one by IFACE.
	box() {
		unshare -n sleep 300 & local pid=$!
		PIDS="$PIDS $pid"; printf -v "$1" %s "$pid"
		for _ in $(seq 50); do [ "$(readlink /proc/$pid/ns/net)" != "$(readlink /proc/self/ns/net)" ] && break; sleep 0.1; done
		ip link add "$2" type veth peer name eth0 netns "$pid"
		ip addr add "$4" dev "$2"; ip link set "$2" up
		nsenter -t "$pid" -n sh -c "ip link set lo up; ip addr add $3 dev eth0; ip link set eth0 up; ip route add default via ${4%/*}"
	}
	ip link set lo up
	box STRANGER lan0 203.0.113.5/24 203.0.113.1/24
	box ALLOWED lan1 192.0.2.5/24 192.0.2.1/24
	box PODMAN podman1 10.89.0.5/24 10.89.0.1/24
	box BRIDGE br-0123456789ab 172.18.0.5/24 172.18.0.1/24
	box BUILD cirrusbuild0 10.90.0.5/24 10.90.0.1/24
	# reach BOX ADDRESS PORT: whether a new connection gets there.
	reach() { nsenter -t "$1" -n timeout 1 bash -c ": </dev/tcp/$2/$3" 2>/dev/null; [ $? != 124 ]; }
	nft delete table inet cirrusux
	reach $STRANGER 10.89.0.5 8096 || fail "the test's own networks don't work"
	printf 'FIREWALL_ALLOW="192.0.2.0/24"\nFIREWALL_PUBLIC_TCP="80"\n' > $CONFIG
	$H/cirrusux-setup apply firewall >/dev/null || fail "apply with networks"
	$H/cirrusux-setup firewall-confirm >/dev/null || fail "confirm with networks"
	nft 'table ip t { chain p { type nat hook prerouting priority dstnat; tcp dport { 80, 8096 } fib daddr type local dnat to 10.89.0.5; }; }'
	for c in 10.89.0.5 172.18.0.5; do
		for port in 80 8096; do reach $STRANGER $c $port && fail "a device that isn't allowed reaches $c:$port directly"; done
		reach $ALLOWED $c 8096 || fail "an allowed device can't reach $c"
	done
	reach $STRANGER 203.0.113.1 8096 && fail "a published port is open to a device that isn't allowed"
	reach $STRANGER 203.0.113.1 80 || fail "a public port is closed"
	reach $ALLOWED 192.0.2.1 8096 || fail "a published port is closed to an allowed device"
	reach $PODMAN 203.0.113.5 443 || fail "a container can't reach the network"
	reach $PODMAN 172.18.0.5 80 || fail "containers can't reach each other's networks as before"
	reach $BUILD 10.90.0.1 53 || fail "a build can't look up names"
	reach $BUILD 10.90.0.1 22 && fail "a build reaches this machine beyond looking up names"
	ip route add default via 172.18.0.5
	$H/cirrusux-setup check firewall 2>&1 | grep -q "br-0123456789ab is named like a container network" || fail "no warning about the machine's own interface"
	echo "8 containers' own addresses are closed to devices that aren't allowed; allowed ones, public ports, containers' own traffic and builds' name lookups work"
else
	echo "8 skipped: no ip command, or forwarding can't be switched on here"
fi

# in_net: IPv4 and IPv6 prefixes (sourced from the module).
. $H/lib.sh; . $H/modules/firewall.sh
yes_() { in_net "$1" "$2" || fail "in_net $1 $2 should match"; }
no_() { in_net "$1" "$2" && fail "in_net $1 $2 should not match"; true; }
yes_ 192.0.2.77 192.0.2.0/24; no_ 192.0.3.1 192.0.2.0/24; yes_ 192.0.2.1 192.0.2.1
yes_ fd00::1 fd00::/8; yes_ fd12:3456::9 fd00::/8; no_ fe80::1 fd00::/8
yes_ 2001:db8::5 2001:db8::/32; no_ 2001:db9::5 2001:db8::/32
yes_ 2001:db8:0:1::5 2001:db8:0:1::/64; no_ 2001:db8:0:2::5 2001:db8:0:1::/64
yes_ 2001:db8::1 2001:db8::1; no_ 2001:db8::2 2001:db8::1
yes_ 2001:0DB8::1%eth0 2001:db8::/33; no_ 2001:db8:8000::1 2001:db8::/33
yes_ ::ffff:192.0.2.5 192.0.2.0/24; no_ 192.0.2.5 fd00::/8; no_ fd00::1 192.0.2.0/24
echo "9 in_net matches IPv4 and IPv6 prefixes"
