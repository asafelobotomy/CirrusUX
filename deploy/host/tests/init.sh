#!/bin/bash
# Run by run.sh inside `unshare -rn`: cirrusux-setup init as someone types
# it at a terminal (a pseudo-terminal from python3), from a machine without
# Tailscale to a panel, backups and a firewall; then `tailscale` on a
# machine already set up. Tailscale, apt and systemctl are stand-ins; nft is
# the real one, in a private network namespace.
set -u
H=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; mkdir -p $T/stub $T/late $T/rel/bin
ln -s "$H/.." $T/rel/deploy
for b in agent helper dockerfilter gateway idle; do echo "binary $b" > $T/rel/bin/cirrusux-$b; done; echo "binary cli" > $T/rel/bin/cirrusux
cat > $T/stub/systemctl <<'S'
#!/bin/sh
f="$STUBDIR/enabled"; touch "$f"; echo "systemctl $*" >> "$STUBDIR/calls"
case "$1" in
is-enabled|is-active) grep -qx "$3" "$f" ;;
enable) shift; [ "$1" = --now ] && shift; for u; do echo "$u" >> "$f"; done ;;
*) exit 0 ;;
esac
S
# apt: every package counts as installed but tailscale, which arrives (on the
# PATH too) once it's asked for, and only from its own repository.
cat > $T/stub/dpkg-query <<'S'
#!/bin/sh
for p; do :; done
[ "$p" != tailscale ] || [ -x "$STUBDIR/stub/tailscale" ] || exit 1
printf 'install ok installed'
S
cat > $T/stub/apt-get <<'S'
#!/bin/sh
echo "apt-get $*" >> "$STUBDIR/calls"
case "$*" in *tailscale*) grep -q pkgs.tailscale.com "$ROOT/etc/apt/sources.list.d/tailscale.list" && cp "$STUBDIR/late/tailscale" "$STUBDIR/stub/" ;; esac
S
cat > $T/stub/curl <<'S'
#!/bin/sh
echo "curl $*" >> "$STUBDIR/calls"
while [ $# -gt 1 ]; do [ "$1" = -o ] && echo key > "$2"; shift; done
S
# Tailscale: logged out until `up`, HTTPS off until `serve` shows its link.
cat > $T/late/tailscale <<'S'
#!/bin/sh
echo "tailscale $*" >> "$STUBDIR/calls"
case "$1 $2" in
"status --json") if [ -f "$STUBDIR/in" ]; then
	printf '{\n "BackendState": "Running",\n "Self": {\n  "DNSName": "box.example.ts.net."\n },\n "User": {\n  "1": {\n   "LoginName": "me@example.com"\n  }\n }\n}\n'
	else printf '{\n "BackendState": "NeedsLogin"\n}\n'; fi ;;
"up --help") echo "  --qr" ;;
"up "*) [ -f "$STUBDIR/refuse" ] && { rm "$STUBDIR/refuse"; exit 1; }; echo "To authenticate, visit: https://login.example/a/1"; touch "$STUBDIR/in" ;;
"serve --help") echo "unix:/x" ;;
"serve status") [ ! -f "$STUBDIR/served" ] || echo "|-- / proxy unix:/run/cirrusux-gateway/gateway.sock" ;;
"serve --bg") echo "To enable, visit: https://login.example/f/serve"; [ -f "$STUBDIR/nohttps" ] || touch "$STUBDIR/served" ;;
esac
S
cat > $T/stub/age-keygen <<'S'
#!/bin/sh
echo "# created: now"; echo "# public key: age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"
echo "AGE-SECRET-KEY-1THISISNOTAREALKEYBUTLOOKSLIKEONEABC234"
S
printf '#!/bin/sh\n[ "$1" = set-timezone ] && ln -sfn /usr/share/zoneinfo/$2 $ROOT/etc/localtime\necho Europe/Paris\n' > $T/stub/timedatectl
printf '#!/bin/sh\necho box\n' > $T/stub/hostname
printf '#!/bin/sh\necho "192.0.2.0/24 proto kernel src 192.0.2.10"; echo "192.168.7.0/24 proto kernel src 192.168.7.10"\n' > $T/stub/ip
printf '#!/bin/sh\ncase "$*" in cirrusux) exit 0 ;; "-u ada") echo 1000; exit ;; "-u svc") echo 998; exit ;; ada) exit 0 ;; "-nG ada") grep -q "usermod.*ada" "$STUBDIR/calls" && echo "ada cirrusux-apps" || echo ada; exit ;; "-gn cirrusux-apps") echo cirrusux-apps; exit ;; *cirrusux-apps) grep -q "useradd.*cirrusux-apps" "$STUBDIR/calls" && echo 990; exit ;; esac\nexec /usr/bin/id "$@"\n' > $T/stub/id
printf '#!/bin/sh\necho "useradd $*" >> "$STUBDIR/calls"\n' > $T/stub/useradd
printf '#!/bin/sh\necho "usermod $*" >> "$STUBDIR/calls"\n' > $T/stub/usermod
chmod +x $T/stub/* $T/late/*
printf 'Iface\tDestination\tGateway\nenp3s0\t00000000\t0102A8C0\n' > $T/route
# A PATH without the machine's own tailscale, if it has one.
mkdir $T/bin
for d in /usr/sbin /usr/bin /sbin /bin; do for f in $d/*; do [ -e $T/bin/${f##*/} ] || ln -s $f $T/bin/ 2>/dev/null; done; done
rm -f $T/bin/tailscale $T/bin/systemd-run
export STUBDIR=$T PATH=$T/stub:$T/bin NO_CHOWN=1 NO_SYSTEMD=1 NO_SESSION_SCAN=1 CIRRUS_INIT=systemd CIRRUS_RELEASE=$T/rel PROC_NET_ROUTE=$T/route
unset SSH_CONNECTION
fail() { echo "FAIL: $*"; exit 1; }
use() {
	export ROOT=$T/$1 CONFIG=$T/$1/etc/cirrusux/host.env
	mkdir -p $ROOT/etc/cirrusux $ROOT/usr/share/zoneinfo/Europe; touch $ROOT/usr/share/zoneinfo/Europe/Paris
	printf 'ID=debian\nVERSION_CODENAME=trixie\n' > $ROOT/etc/os-release
}
# typed COMMAND... < lines "PROMPT => ANSWER": run COMMAND on a terminal and
# answer each prompt as it comes; fails if one doesn't.
typed() { python3 -I "$H/tests/typed.py" "$@" > $T/out 2>&1; }

use box
touch $T/refuse
SUDO_USER=ada typed $H/cirrusux-setup init <<'A' || { cat $T/out; fail "init at a terminal"; }
Choose 1, 2 or 3 => 7
Choose 1, 2 or 3 => 1
Time zone => London
Time zone => 
Set up Tailscale? => y
Try again? => y
Your Tailscale login => 
Publish the panel => 
straight from your local network => 
Install apps => 
folder your media => /nowhere
folder your media => 
fail2ban => n
none for no backups => new
last 6 characters => wrong1
last 6 characters => abc234
Which ones => builds nonsense
Which ones => builds terminal
Apply these changes => 
Turn it on now? => 
Your local network => 
Did that work? => y
A
grep -q "signed-by=/usr/share/keyrings/tailscale-archive-keyring.gpg\] https://pkgs.tailscale.com/stable/debian trixie main" $ROOT/etc/apt/sources.list.d/tailscale.list || fail "Tailscale's repository"
grep -q "tailscale up --timeout=15m --qr" $T/calls && grep -qx tailscaled.service $T/enabled || fail "tailscale up, or tailscaled at boot"
grep -q "https://login.example/a/1" $T/out && grep -q "https://login.example/f/serve" $T/out || fail "a link wasn't shown: $(cat $T/out)"
# Everything is listed before the question, not only what comes before a file
# that doesn't exist yet.
sed '/Apply these changes/q' $T/out | tr -d '\r' > $T/plan
for m in base cirrusux network backup apps store features; do grep -qx "$m:" $T/plan || fail "the list of changes stops before $m: $(cat $T/plan)"; done
grep -q "change(s) to make" $T/plan || fail "the list of changes has no end"
echo "1 no Tailscale: installed from its repository, the links shown, a failed login tried again"

for l in 'CIRRUS_ALLOWED_USERS="me@example.com"' 'CIRRUS_TAILSCALE_SERVE=yes' 'CIRRUS_FEATURES="git builds terminal"' 'FIREWALL_TAILSCALE=yes' \
	'FIREWALL_ALLOW="192.168.7.0/24 fe80::/10"' 'HOST_MODULES="base cirrusux network backup disks apps store features firewall"' \
	'BACKUP_AGE_RECIPIENT=age1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq'; do
	grep -qxF "$l" $CONFIG || fail "host.env lacks $l: $(cat $CONFIG)"
done
grep -q "Open https://box.example.ts.net/" $T/out || fail "the address isn't shown"
grep -rq "THISISNOTAREALKEY" $ROOT && fail "the private backup key was written to disk"
[ -d $ROOT/srv/media ] || fail "no /srv/media"
[ -s $ROOT/var/lib/cirrusux/setup-window ] && grep -q "takes you through the rest" $T/out || fail "a new machine's panel can't finish setup"
grep -q "they look like Europe/London" $T/out || fail "a wrong time zone gets no example"
grep -q "local network too, with a password of its own (no Tailscale needed)" $T/out || fail "the local network question, with Tailscale"
# Whoever ran setup with sudo may add files to the media it makes.
grep -qx 'APPS_MEDIA_USERS="ada"' $CONFIG && grep -q "usermod -aG cirrusux-apps ada" $T/calls && [ "$(stat -c %a $ROOT/srv/media)" = 2775 ] || fail "the account that ran setup can't add files to /srv/media: $(cat $CONFIG)"
echo "2 host.env from the answers, wrong ones asked again; the private backup key is nowhere on disk"

grep -qx "CIRRUS_GIT=1" $ROOT/etc/cirrusux/gateway.env && grep -qx "CIRRUS_TERMINAL=on" $ROOT/etc/cirrusux/gateway.env &&
	grep -qx "CIRRUS_TERMINAL_HOST=localhost" $ROOT/etc/cirrusux/gateway.env || fail "optional pages in gateway.env"
grep -qx "BUILDS=yes" $ROOT/etc/cirrusux/helper.d/features.env || fail "builds not on"
grep -q "ACCESS" $ROOT/etc/cirrusux/helper.d/features.env && fail "a page nobody asked for"
nft list table inet cirrusux 2>/dev/null | grep -q "policy drop" && [ -f $ROOT/etc/cirrusux/firewall.nft ] || fail "firewall not kept"
$H/cirrusux-setup check > $T/out 2>&1; rc=$?; [ $rc = 0 ] || { cat $T/out; fail "re-check $rc"; }
echo "3 optional pages and the firewall are on; a re-check has nothing to do"

sed -i 's/^CIRRUS_FEATURES=.*/CIRRUS_FEATURES=""/' $CONFIG
$H/cirrusux-setup check features > $T/out 2>&1; rc=$?
[ $rc = 2 ] && ! grep -q "Nothing to change" $T/out || fail "check missed a change ($rc): $(cat $T/out)"
rm $ROOT/etc/cirrusux/helper.d/features.env
$H/cirrusux-setup check features | grep -q "^4 change" || fail "check miscounts: git, terminal, their restart and features.env"
$H/cirrusux-setup apply features > $T/out 2>&1 || { cat $T/out; fail "features off"; }
grep -qx "CIRRUS_GIT=0" $ROOT/etc/cirrusux/gateway.env && grep -qx "CIRRUS_TERMINAL=off" $ROOT/etc/cirrusux/gateway.env || fail "pages not switched off"
grep -q "BUILDS" $ROOT/etc/cirrusux/helper.d/features.env && fail "builds not switched off"
sed -i 's/^CIRRUS_GIT=.*/CIRRUS_GIT=1/' $ROOT/etc/cirrusux/gateway.env
$H/cirrusux-setup apply features > /dev/null 2>&1; grep -qx "CIRRUS_GIT=1" $ROOT/etc/cirrusux/gateway.env || fail "a line set by hand was undone"
echo "4 taking a page's name away switches it off; a line set by hand stays"

# Without Tailscale: the local network only, no backup key kept, and a
# firewall that didn't work out, which goes back along with host.env.
nft delete table inet cirrusux; use loc; : > $T/enabled; : > $T/calls; rm -f $T/in $T/served
typed $H/cirrusux-setup init <<'A' || { cat $T/out; fail "init without Tailscale"; }
Choose 1, 2 or 3 => 
Time zone => 
Set up Tailscale? => n
straight from your local network => 
Install apps => n
fail2ban => n
none for no backups => new
last 6 characters => a
last 6 characters => b
last 6 characters => 
Which ones => 
Apply these changes => 
at least 12 characters => short
Try again? => n
Turn it on now? => y
Your local network => 
Did that work? => n
A
grep -q "tailscale up" $T/calls && fail "Tailscale was logged in without asking"
grep -qx "HOST_MODULES=\"base cirrusux network disks\"" $CONFIG && grep -qx "NET_TAILSCALE=no" $CONFIG && ! grep -q "FIREWALL\|BACKUP" $CONFIG || fail "host.env: $(cat $CONFIG)"
nft list table inet cirrusux >/dev/null 2>&1 && fail "the firewall is still loaded"
grep -q "^Open https://.*:8443/ from a device on your local network" $T/out || fail "no address at the end: $(tail -5 $T/out)"
sed '/Apply these changes/q' $T/out | grep -q "^network:" || fail "with the local address, the list of changes is cut short"
grep -q "thrown away" $T/out || fail "an unconfirmed backup key wasn't refused"
grep -q "local network, with a password of its own?" $T/out && ! grep -q "local network too" $T/out || fail "\"too\" and \"no Tailscale needed\" without Tailscale"
grep -q "The same again" $T/out && fail "a password that is too short was asked for twice"
grep -q "^  files  " $T/out && [ "$(grep -n "^  builds\|^  git \|^  terminal" $T/out | wc -l)" = 2 ] || fail "the pages offered: $(grep "^  [a-z]* " $T/out)"
echo "5 no Tailscale: nothing of it is touched; an unconfirmed key and firewall are dropped"

# Later, on that machine: one command adds Tailscale. HTTPS isn't on in the
# tailnet at first, which must not pass for published.
touch $T/nohttps
sed -i 's/^HOST_MODULES=.*/HOST_MODULES="base cirrusux network firewall"/' $CONFIG; echo FIREWALL_TAILSCALE=no >> $CONFIG
$H/cirrusux-setup tailscale > $T/out 2>&1 || { cat $T/out; fail "cirrusux-setup tailscale"; }
grep -q "isn't on the tailnet yet" $T/out && ! grep -q "address on your tailnet" $T/out || fail "a panel that isn't published passed for one: $(cat $T/out)"
rm $T/nohttps
$H/cirrusux-setup tailscale > $T/out 2>&1 || { cat $T/out; fail "cirrusux-setup tailscale, again"; }
grep -qx "NET_TAILSCALE=yes" $CONFIG && grep -qx "FIREWALL_TAILSCALE=yes" $CONFIG || fail "host.env still keeps Tailscale out: $(cat $CONFIG)"
grep -qx "CIRRUS_TAILSCALE_SERVE=yes" $CONFIG && grep -qx "CIRRUS_ALLOWED_USERS=me@example.com" $ROOT/etc/cirrusux/gateway.env || fail "not published: $(cat $T/out)"
[ -f $T/served ] || fail "tailscale serve not run"
# The panel is for one person: signed in to Tailscale as someone else, the
# machine's login isn't let in beside the owner's.
sed -i 's/^CIRRUS_ALLOWED_USERS=.*/CIRRUS_ALLOWED_USERS=owner@example.com/' $ROOT/etc/cirrusux/gateway.env
$H/cirrusux-setup tailscale > $T/out 2>&1 || { cat $T/out; fail "cirrusux-setup tailscale, as someone else"; }
grep -qx "CIRRUS_ALLOWED_USERS=owner@example.com" $ROOT/etc/cirrusux/gateway.env && grep -q "the panel is for one person" $T/out || fail "a second login was let in: $(cat $T/out)"
# Set up again on a machine whose panel is in use: no setup window.
rm -f $ROOT/var/lib/cirrusux/setup-window
printf 'y\n1\n\n\n\n\nn\nn\n\n\n' | $H/cirrusux-setup init -y > $T/out 2>&1 || { cat $T/out; fail "init again"; }
[ ! -e $ROOT/var/lib/cirrusux/setup-window ] && ! grep -q "takes you through" $T/out || fail "init again opened the setup window"
echo "6 cirrusux-setup tailscale adds it to a machine already set up"

use other
printf 'ID=fedora\nVERSION_CODENAME=\n' > $ROOT/etc/os-release; mv $T/stub/tailscale $T/late/gone
$H/cirrusux-setup tailscale > $T/out 2>&1 && fail "installed on an unknown system"
grep -q "Debian and Ubuntu only" $T/out || fail "refusal: $(cat $T/out)"
printf 'ID=linuxmint\nID_LIKE="ubuntu debian"\nVERSION_CODENAME=zara\nUBUNTU_CODENAME=noble\n' > $ROOT/etc/os-release
$H/cirrusux-setup tailscale --login-only > $T/out 2>&1 || { cat $T/out; fail "on Mint"; }
grep -q "stable/ubuntu noble main" $ROOT/etc/apt/sources.list.d/tailscale.list || fail "Mint should use Ubuntu's packages"
echo "7 other systems are told where to get it; Ubuntu's relatives use Ubuntu's packages"

# system FIELDS: init and apply on a machine whose os-release says FIELDS.
system() {
	rm -rf $T/sys; use sys; printf "$1" > $ROOT/etc/os-release
	printf '3\nbad zone\n' | $H/cirrusux-setup init > $T/out 2>&1
	NOTES=$($H/cirrusux-setup check base 2>&1)
}
for s in 'ID=debian\nVERSION_ID="12"\nPRETTY_NAME="Debian GNU/Linux 12 (bookworm)"\n' 'ID=ubuntu\nVERSION_ID="22.04"\n' 'ID=ubuntu\nVERSION_ID="23.10"\n' \
	'ID=fedora\nVERSION_ID=44\n' 'ID=arch\n' 'ID=linuxmint\nID_LIKE="ubuntu debian"\nUBUNTU_CODENAME=jammy\n' ''; do
	system "$s"
	grep -q "CirrusUX needs Debian 13" $T/out && ! grep -q "Choose 1, 2 or 3" $T/out && [ ! -e $CONFIG ] || fail "init went on with $s: $(cat $T/out)"
	[ -z "$s" ] || grep -q "warning: CirrusUX supports" <<<"$NOTES" || fail "check says nothing on $s: $NOTES"
	grep -q "base:" <<<"$NOTES" || fail "check stopped on $s: $NOTES"
done
system 'ID=debian\nVERSION_ID="12"\nPRETTY_NAME="Debian GNU/Linux 12 (bookworm)"\n'
grep -q "Debian GNU/Linux 12 (bookworm) is too old" $T/out || fail "the reason: $(cat $T/out)"
printf '3\nbad zone\n' | $H/cirrusux-setup init --any-system > $T/out 2>&1
grep -q "warning: CirrusUX supports" $T/out && grep -q "Choose 1, 2 or 3" $T/out || fail "--any-system: $(cat $T/out)"
for s in 'ID=debian\nVERSION_ID="13"\n' 'ID=debian\nVERSION_ID="14"\n' 'ID=debian\nVERSION_CODENAME=forky\n' 'ID=ubuntu\nVERSION_ID="24.04"\n' 'ID=ubuntu\nVERSION_ID="26.04"\n' \
	'ID=linuxmint\nID_LIKE="ubuntu debian"\nUBUNTU_CODENAME=noble\n' 'ID=linuxmint\nID_LIKE=debian\nDEBIAN_CODENAME=trixie\n'; do
	system "$s"
	grep -q "Choose 1, 2 or 3" $T/out && ! grep -q "CirrusUX supports" <<<"$NOTES" || fail "refused $s: $(cat $T/out) $NOTES"
done
echo "8 a new setup stops on older and other systems, with nothing written; a machine already set up is only warned"
