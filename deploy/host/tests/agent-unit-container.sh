#!/bin/bash
# The helper from inside the agent's real unit: a container whose PID 1 is
# systemd, with cirrusux-agent.service and the sudoers rules as shipped, and
# a script in the agent's place. SSH keys, accounts and DNS must work there
# while the agent itself still can't see home folders or write to /etc.
# Needs podman (or CONTAINER=docker) and the network (packages); run.sh runs
# it when CIRRUS_CONTAINER_TESTS=1. TEST_IMAGE is another Debian-like image.
set -eu
umask 022
H=$(cd "$(dirname "$0")/../../.." && pwd)
C=${CONTAINER:-podman}
T=$(mktemp -d)
NAME=cirrusux-agent-unit-test-$$
trap '$C rm -f $NAME >/dev/null 2>&1; $C rmi -f $NAME >/dev/null 2>&1; rm -rf "$T"' EXIT
fail() { echo "FAIL: $*"; cat "$T/out" 2>/dev/null; exit 1; }

(cd "$H" && CGO_ENABLED=0 go build -trimpath -o "$T/cirrusux-helper" ./cmd/helper)
cp "$H/deploy/server/cirrusux-agent.service" "$H/deploy/server/sudoers-cirrusux" "$T/"

cat > "$T/agent.sh" <<'SH'
#!/bin/bash
# In the agent's place: each line of /cmds through sudo, as the agent does.
while read -r line; do
	echo "> ${line%% *}"
	# shellcheck disable=SC2086
	sudo -n /usr/local/sbin/cirrusux-helper $line 2>&1 </dev/null || echo "exit $?"
done < /cmds
[ -z "$(ls -A /home 2>/dev/null)" ] && echo "agent: home hidden"
(: > /etc/cirrusux/probe) 2>/dev/null || echo "agent: etc read-only"
SH

cat > "$T/Dockerfile" <<'SH'
ARG BASE
FROM $BASE
RUN apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
	systemd systemd-sysv systemd-resolved dbus sudo openssh-server >/dev/null
COPY cirrusux-helper /usr/local/sbin/
COPY cirrusux-agent.service /etc/systemd/system/
COPY sudoers-cirrusux /etc/sudoers.d/cirrusux
COPY agent.sh /agent.sh
RUN chown root:root /etc/sudoers.d/cirrusux && chmod 440 /etc/sudoers.d/cirrusux && chmod 755 /agent.sh /usr/local/sbin/cirrusux-helper \
	&& mkdir -p /etc/cirrusux /var/lib/cirrusux /srv/people /etc/systemd/system/cirrusux-agent.service.d \
	&& touch /etc/cirrusux/agent.env && printf 'ACCESS=yes\nNETWORK_EDIT=yes\n' > /etc/cirrusux/helper.env \
	&& printf '[Service]\nType=oneshot\nRestart=no\nExecStart=\nExecStart=/agent.sh\nStandardOutput=truncate:/out\n' > /etc/systemd/system/cirrusux-agent.service.d/test.conf \
	&& useradd --system cirrusux && useradd -m -s /bin/bash alice && useradd -m -d /srv/people/carol -s /bin/bash carol \
	&& ssh-keygen -q -t ed25519 -N '' -C alice@laptop -f /key
CMD ["/sbin/init"]
SH
$C build -q --network host --build-arg "BASE=${TEST_IMAGE:-docker.io/library/debian:trixie-slim}" -t $NAME "$T" >/dev/null || fail "building the container"
opts=(--privileged -e container=oci --tmpfs /run --tmpfs /tmp)
if [ "$C" = podman ]; then opts+=(--systemd=always); else opts+=(--cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw); fi
$C run -d --name $NAME "${opts[@]}" $NAME >/dev/null
for _ in $(seq 30); do
	case "$($C exec $NAME systemctl is-system-running 2>/dev/null || true)" in running | degraded) break ;; esac
	sleep 1
done
$C exec $NAME mkdir -p -m 755 /run/sshd

# agent runs the lines on its input in the agent's unit; $T/out is the answer.
agent() {
	$C exec -i $NAME sh -c 'cat > /cmds; systemctl restart cirrusux-agent.service || true; cat /out' > "$T/out"
}
says() { grep -qF -- "$1" "$T/out" || fail "no \"$1\" in:"; }
never() { ! grep -qF -- "$1" "$T/out" || fail "\"$1\" in:"; }

key=$($C exec $NAME cat /key.pub | tr -d '\n' | base64 -w0 | tr '+/' '-_' | tr -d '=')
fp=$($C exec $NAME ssh-keygen -lf /key.pub | cut -d' ' -f2)

agent <<< "ssh-key-add alice $key
ssh-key-add carol $key
access-status"
says "added ssh-ed25519 key $fp for alice"
says "added ssh-ed25519 key $fp for carol"
says '"comment":"alice@laptop"'
never keysError
never "exit "
says "agent: home hidden"
says "agent: etc read-only"
[ "$($C exec $NAME stat -c '%U %a' /home/alice/.ssh/authorized_keys)" = "alice 600" ] || fail "alice's authorized_keys"
echo "ssh keys: read and added, in /home and elsewhere, from the agent's unit"

agent <<< "ssh-key-remove alice $fp
ssh-key-add nobody $key
account-lock alice
account-unlock alice
account-create dave user
account-remove dave
net-dns 192.0.2.53 -
net-revert"
says "removed key $fp from alice"
says "no account named nobody" # a refusal's reason and exit code come back
[ "$(grep -c '^exit ' "$T/out")" = 1 ] || fail "a command failed:"
says "created dave"
says "removed dave"
says "DNS 192.0.2.53 applied"
says "DNS 192.0.2.53 undone"
[ -z "$($C exec $NAME systemctl list-units --all --plain --no-legend 'cirrusux-helper-*')" ] || fail "a helper unit was left behind"
echo "accounts and DNS: changed from the agent's unit, which still can't write /etc itself"
