#!/bin/bash
# Runs the host-module tests: shellcheck, then each test in a private user
# namespace (and network namespace for the firewall), never as real root.
set -eu
cd "$(dirname "$0")/.."
shellcheck -x -s bash cirrusux-setup lib.sh keys.sh local.sh init.sh init-next.sh settings.sh tailscale.sh pair.sh release.sh addresses.sh system.sh modules/*.sh files/cirrusux-backup ../../install.sh ../../scripts/bundle.sh ../../scripts/sign-release.sh ../../scripts/verify-release.sh tests/release-signing.sh
shellcheck ../gateway/cirrusux-router-check ../gateway/runit/run ../gateway/runit/log/run
echo "shellcheck: ok"
# Needs no namespace: it runs as you, with a scratch ssh-agent.
echo "release signing:"
bash tests/release-signing.sh || { echo "FAILED: the release-signing test (exit $?)" >&2; exit 1; }
if ! unshare -r true 2>/dev/null; then
	echo "skipping module tests: unprivileged user namespaces are off" >&2
	exit 0
fi
# Every failure names its test, even one that stops without saying why.
failed() {
	echo "FAILED: the $1 test (exit $2)" >&2
	exit 1
}
for t in base cirrusux modules runit extras ssh-unit install pairing settings; do
	echo "$t:"
	unshare -r bash "tests/$t.sh" 2> >(grep -v 'sudo.conf' >&2) || failed "$t" $?
done
if command -v go >/dev/null; then
	echo "keys:"
	helper=$(mktemp -d)
	CGO_ENABLED=0 go build -C ../.. -o "$helper/cirrusux-helper" ./cmd/helper
	HELPER_BIN=$helper/cirrusux-helper unshare -r bash tests/keys.sh || failed keys $?
	rm -rf "$helper"
fi
if command -v python3 >/dev/null && command -v curl >/dev/null; then
	echo "router check:"
	bash tests/router-check.sh || failed router-check $?
fi
if [ "${CIRRUS_CONTAINER_TESTS:-}" = 1 ] && command -v podman >/dev/null; then
	echo "runit in a container:"
	bash tests/runit-container.sh || failed runit-container $?
	echo "the agent's unit in a container:"
	bash tests/agent-unit-container.sh || failed agent-unit-container $?
	echo "the password copy in a container:"
	bash tests/passwords-container.sh || failed passwords-container $?
fi
if command -v nft >/dev/null; then
	if command -v python3 >/dev/null; then
		echo "init at a terminal:"
		unshare -rn bash tests/init.sh || failed init $?
	fi
	echo "firewall:"
	unshare -rn bash tests/firewall.sh || failed firewall $?
else
	echo "skipping the firewall test: nft is not installed" >&2
fi
