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
# The unit, out of the module, for a key made in the container.
sed -n '/cirrusux-passwords.service 644/,/^EOF/p' "$H/deploy/host/modules/backup.sh" | sed '1d;$d' > "$T/unit"

cat > "$T/pass-cli" <<'SH'
#!/bin/sh
echo "$1 $2" >> "$HOME/calls"
case "$1 $2" in
"login ")
	[ "$PROTON_PASS_PERSONAL_ACCESS_TOKEN" = pst_hush-hush-0123456789 ] || { echo "wrong token" >&2; exit 1; }
	[ "$(id -u)" != 0 ] || { echo "running as root" >&2; exit 1; }
	for f in /etc/cirrusux/helper.env /var/lib/cirrusux/passwords/token /etc/shadow; do
		! cat $f >/dev/null 2>&1 || { echo "can read $f" >&2; exit 1; }
	done
	! touch /var/tmp/x /etc/x /var/lib/cirrusux/x 2>/dev/null || { echo "can write outside its folder" >&2; exit 1; }
	[ "$(stat -f -c %T "$HOME")" = tmpfs ] || { echo "its folder isn't in memory" >&2; exit 1; }
	[ ! -e "$HOME/token" ] || { echo "the token's file is still there" >&2; exit 1; } ;;
"vault list") echo '{"vaults":[{"name":"Personal"}]}' ;;
"item list") echo '{"items":[{"content":{"password":"correct horse"}}]}' ;;
"export archive") for a; do case "$a" in --output=*) echo page > "${a#--output=}" ;; esac; done ;;
esac
SH

cat > "$T/Dockerfile" <<'SH'
ARG BASE
FROM $BASE
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
	systemd systemd-sysv dbus age >/dev/null
COPY cirrusux-helper /usr/local/sbin/
COPY pass-cli /
COPY unit /unit
RUN chmod 755 /usr/local/sbin/cirrusux-helper /pass-cli \
	&& mkdir -p /etc/cirrusux /var/lib/cirrusux && age-keygen -o /identity 2>/dev/null \
	&& sed "s/\$rcpt/$(age-keygen -y /identity)/" /unit > /etc/systemd/system/cirrusux-passwords.service \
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

$C exec $NAME sh -c 'mkdir -p -m 700 /run/cirrusux-agent/requests && echo "{\"token\":\"pst_hush-hush-0123456789\"}" > /run/cirrusux-agent/requests/0123456789abcdef.json'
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
