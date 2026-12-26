#!/bin/bash
# check-deadcode.sh GO DEADCODE: fail when deadcode finds a function that
# nothing reaches, tests included. `make lint` runs it.
set -euo pipefail

go=${1:?usage: check-deadcode.sh GO DEADCODE}
tool=${2:?usage: check-deadcode.sh GO DEADCODE}

dead=$("$go" run "$tool" -test ./...)
if [ -n "$dead" ]; then
	printf '%s\n' "$dead"
	echo "unreachable code: remove it, or use it" >&2
	exit 1
fi
echo "deadcode: nothing unreachable"
