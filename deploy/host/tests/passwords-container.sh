#!/bin/bash
# The password manager's copy in its real unit: a container whose PID 1 is
# systemd, the unit as the backup module writes it, and a script in the
# place of Proton's tool. The tool must not be root, must find no other
# secret, and must leave nothing readable behind.
# Needs podman (or CONTAINER=docker) and the network (packages); run.sh runs
# it when CIRRUS_CONTAINER_TESTS=1. TEST_IMAGE is another Debian-like image.
set -eu
umask 022
H=$(cd "$(dirname "$0")/../../.." && pwd)
C=${CONTAINER:-podman}
T=$(mktemp -d)
NAME=cirrusux-passwords-test-$$
trap '$C rm -f $NAME >/dev/null 2>&1; $C rmi -f $NAME >/dev/null 2>&1; rm -rf "$T"' EXIT
fail() { echo "FAIL: $*"; $C exec $NAME journalctl -u cirrusux-passwords --no-pager -n 40 2>/dev/null; exit 1; }

(cd "$H" && CGO_ENABLED=0 go build -trimpath -o "$T/cirrusux-helper" ./cmd/helper)
# The units, as the module writes them, for a key made in the container.
# shellcheck source=/dev/null
(. "$H/deploy/host/modules/backup.sh" && _passwords_unit @KEY@ > "$T/unit" && _passwords_setup_unit > "$T/setup-unit")

cat > "$T/pass-cli" <<'SH'
#!/bin/sh
echo "$1 $2" >> "$HOME/calls"

case "$1 $2" in
"login ")
	if [ -z "$PROTON_PASS_PERSONAL_ACCESS_TOKEN" ]; then
		[ "$(id -u)" != 0 ] && [ "$(stat -f -c %T "$HOME")" = tmpfs ] || { echo "root, or not in memory" >&2; exit 1; }
		! cat /etc/shadow /var/lib/cirrusux/passwords/state.json >/dev/null 2>&1 || { echo "can read root's files" >&2; exit 1; }
		[ "$PROTON_PASS_EXTRA_PASSWORD" = extra-hush ] || { echo "wrong extra password" >&2; exit 1; }
		echo "Open https://account.proton.me/desktop/login?app=pass#abc in your browser"
		while [ ! -e /var/cache/cirrusux-passwords/signed-in ]; do sleep 0.2; done
		exit 0
	fi
	[ "$PROTON_PASS_PERSONAL_ACCESS_TOKEN" = pst_hush-hush::0123456789 ] || { echo "wrong token" >&2; exit 1; }
	[ "$(id -u)" != 0 ] || { echo "running as root" >&2; exit 1; }
	for f in /etc/cirrusux/helper.env /var/lib/cirrusux/passwords/token /etc/shadow; do
		! cat $f >/dev/null 2>&1 || { echo "can read $f" >&2; exit 1; }
	done
	! touch /var/tmp/x /etc/x /var/lib/cirrusux/x 2>/dev/null || { echo "can write outside its folder" >&2; exit 1; }
	[ "$(stat -f -c %T "$HOME")" = tmpfs ] || { echo "its folder isn't in memory" >&2; exit 1; }
	[ ! -e "$HOME/token" ] || { echo "the token's file is still there" >&2; exit 1; } ;;
"vault list") echo '{"vaults":[{"name":"Family-Vault"}]}' ;;
"logout ") echo out ;;
"pat create") echo "PROTON_PASS_PERSONAL_ACCESS_TOKEN=pst_hush-hush::0123456789" ;;
"pat access") case "$*" in *"--role viewer --vault-name=Family-Vault") ;; *) echo "bad grant $*" >&2; exit 1 ;; esac ;;
"pat list") echo '{"tokens":[]}' ;;
"item list") echo '{"items":[{"content":{"password":"correct horse"}}]}' ;;
"export archive") for a; do case "$a" in --output=*) echo page > "${a#--output=}" ;; esac; done ;;
esac
SH

cat > "$T/Dockerfile" <<'SH'
ARG BASE
FROM $BASE
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
	systemd systemd-sysv dbus age openssl >/dev/null
COPY cirrusux-helper /usr/local/sbin/
COPY pass-cli /
COPY unit setup-unit /
RUN chmod 755 /usr/local/sbin/cirrusux-helper /pass-cli \
	&& mkdir -p /etc/cirrusux /var/lib/cirrusux && age-keygen -o /identity 2>/dev/null \
	&& sed "s/@KEY@/$(age-keygen -y /identity)/" /unit > /etc/systemd/system/cirrusux-passwords.service \
	&& cp /setup-unit /etc/systemd/system/cirrusux-passwords-setup.service \
	&& printf 'BACKUP_UNIT=cirrusux-backup.service\nBACKUP_DIR=/srv/backups\nBACKUP_PREFIX=t-\n' > /etc/cirrusux/helper.env && chmod 600 /etc/cirrusux/helper.env
CMD ["/sbin/init"]
SH
$C build -q --network host --build-arg "BASE=${TEST_IMAGE:-docker.io/library/debian:trixie-slim}" -t $NAME "$T" >/dev/null || fail "building the container"
opts=(--privileged --add-host proton.me:127.0.0.1 -e container=oci --tmpfs /run --tmpfs /tmp)
if [ "$C" = podman ]; then opts+=(--systemd=always); else opts+=(--cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw); fi
$C run -d --name $NAME "${opts[@]}" $NAME >/dev/null
for _ in $(seq 30); do
	case "$($C exec $NAME systemctl is-system-running 2>/dev/null || true)" in running | degraded) break ;; esac
	sleep 1
done
helper() { $C exec $NAME /usr/local/sbin/cirrusux-helper "$@"; }

$C exec $NAME systemctl start cirrusux-passwords.service
helper passwords-status | grep -q '"on":false' || fail "on before a token was entered"

$C exec $NAME sh -c 'mkdir -p -m 700 /run/cirrusux-agent/requests && echo "{\"token\":\"pst_hush-hush::0123456789\"}" > /run/cirrusux-agent/requests/0123456789abcdef.json'
helper passwords-set 0123456789abcdef >/dev/null || fail "saving the token"
# ended waits for a run to end; $T/out is what the panel gets.
ended() {
	for _ in $(seq 60); do
		helper passwords-status > "$T/out"
		grep -q '"running":true' "$T/out" || ! grep -q '"last"' "$T/out" || return 0
		sleep 0.5
	done
	fail "it doesn't end"
}
says() { grep -q "$1" "$T/out" || { cat "$T/out"; fail "no $1"; }; }
# A new token fetches Proton's tool, which has no address here: that is a
# failed run, told as one. From then on the stand-in is there.
ended
says '"ok":false,"error":"asking Proton for its tool'
$C exec $NAME sh -c 'mkdir -p /var/cache/cirrusux-passwords && cp /pass-cli /var/cache/cirrusux-passwords/'
$C exec $NAME systemctl start cirrusux-passwords.service || { ended; cat "$T/out"; fail "the run failed"; }
ended
says '"ok":true'
says '"items":1'
! grep -q '"missing"' "$T/out" || fail "something is missing from the copy"
$C exec $NAME sh -c 'mkdir /x && age -d -i /identity /var/lib/cirrusux/passwords/copies/*.tar.age | tar -xf - -C /x && grep -q "correct horse" /x/vaults/1.json && grep -qx page /x/archive.html && rm -r /x' || fail "the copy doesn't open with the key"
! $C exec $NAME grep -rlE --exclude=pass-cli 'correct horse|pst_hush' /var /etc /run /tmp /srv || fail "something readable was left behind"
[ -z "$($C exec $NAME ls /run/private/cirrusux-passwords 2>/dev/null)" ] || fail "its folder in memory is still there"
[ "$($C exec $NAME stat -c '%U %a' /var/lib/cirrusux/passwords)" = "root 700" ] || fail "the copies aren't for root only"
echo "password copy: made by an account that isn't root, opens with the owner's key, leaves nothing readable"

helper passwords-off >/dev/null || fail "switching off"
helper passwords-status | grep -q '"on":false.*"copies":1' || fail "off should keep the copies"
! $C exec $NAME ls /var/lib/cirrusux/passwords/token /var/cache/cirrusux-passwords 2>/dev/null || fail "the token or the tool stayed"
echo "password copy: switched off, the token is gone and the copy stays"

# Signing in from the panel. Proton's tool can't be fetched here, so a small
# server answers in its place, with the certificate the container trusts.
$C exec -i $NAME sh -s <<'SH' || fail "the stand-in for proton.me"
mkdir -p /www/download/pass-cli && cp /pass-cli /www/download/pass-cli/tool && cd /www
case $(uname -m) in aarch64) a=aarch64 ;; *) a=x86_64 ;; esac
printf '{"passCliVersions":{"urls":{"linux":{"%s":{"url":"https://proton.me/download/pass-cli/tool","hash":"%s"}}}}}' $a "$(sha256sum /pass-cli | cut -d' ' -f1)" > download/pass-cli/versions.json
openssl req -x509 -newkey rsa:2048 -nodes -keyout /key.pem -out /etc/ssl/certs/ca-certificates.crt -days 2 -subj /CN=proton.me -addext subjectAltName=DNS:proton.me 2>/dev/null
cp /etc/ssl/certs/ca-certificates.crt /cert.pem
systemd-run -q --unit=stand-in -p WorkingDirectory=/www openssl s_server -accept 443 -cert /cert.pem -key /key.pem -WWW
SH
signin() {
	$C exec $NAME sh -c 'echo "{\"extra\":\"extra-hush\"}" > /run/cirrusux-agent/requests/0123456789abcdef.json'
	helper passwords-signin 0123456789abcdef >/dev/null || fail "starting the sign-in"
}
step() {
	for _ in $(seq 100); do
		helper passwords-progress > "$T/out"
		! grep -q "step.....$1" "$T/out" || return 0
		sleep 0.2
	done
	cat "$T/out"
	fail "never got to $1"
}
unread() { ! $C exec $NAME grep -rlE --exclude=pass-cli --exclude=tool 'extra-hush|pst_hush|Family-Vault' /var /etc /run /tmp /srv || fail "the sign-in left something readable"; }
signin
step open
says 'https://account.proton.me/desktop/login?app=pass#abc'
! helper passwords-choose 0 >/dev/null 2>&1 || fail "chose before signing in"
helper passwords-cancel >/dev/null
step failed
says cancelled
unread
helper passwords-status | grep -q '"on":false' || fail "a cancelled sign-in switched it on"

signin
step open
$C exec $NAME touch /var/cache/cirrusux-passwords/signed-in
step choose
says Family-Vault
helper passwords-choose 0 >/dev/null || fail "choosing"
step "done"
ended
says '"ok":true'
says '"copies":2'
unread
[ -z "$($C exec $NAME ls /run/private/cirrusux-passwords-setup /run/cirrusux-passwords-extra 2>/dev/null)" ] || fail "the sign-in's folder is still there"
echo "sign-in: makes its own token for the chosen vaults, seals it, copies, and leaves nothing readable"
