#!/usr/bin/env bash
# Submits a package to a stand-in for the AUR over real SSH, in a throwaway
# container: checks the key in memory, the pinned host key and the sandbox with
# OpenSSH itself (internal/githost/aur_test.go, TestAurOverSSH). Needs Docker.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=0 go test -c -o "$tmp/githost.test" ./internal/githost
cat >"$tmp/run.sh" <<'EOF'
set -eu
ssh-keygen -q -t ed25519 -N '' -f /etc/ssh/ssh_host_ed25519_key
adduser -D -s /bin/sh -h /srv/aur aur
sed -i 's/^aur:!/aur:*/' /etc/shadow
git init -q --bare /srv/aur/notes.git
chown -R aur /srv/aur
cat >/tmp/sshd_config <<'CONF'
HostKey /etc/ssh/ssh_host_ed25519_key
AuthorizedKeysFile /srv/aur-keys
StrictModes no
PasswordAuthentication no
CONF
# The AUR serves its repositories at the top: aur@…/notes.git.
echo 'ForceCommand git-shell -c "$(printf %s "$SSH_ORIGINAL_COMMAND" | sed "s#'"'"'/#'"'"'/srv/aur/#")"' >>/tmp/sshd_config
/usr/sbin/sshd -f /tmp/sshd_config -E /tmp/sshd.log
export CIRRUS_TEST_AUR_HOST_KEY="$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub)" CIRRUS_TEST_AUR_KEYS=/srv/aur-keys
/t/githost.test -test.run 'TestAurOverSSH' -test.v -test.timeout 30s || { cat /tmp/sshd.log; exit 1; }
EOF
docker run --rm --network none --add-host aur.archlinux.org:127.0.0.1 -v "$tmp:/t:ro" --entrypoint sh alpine/git /t/run.sh
