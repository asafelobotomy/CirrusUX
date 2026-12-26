#!/bin/bash
# cli-bundles.sh VERSION OUT: make the command line tool's own downloads,
# OUT/cirrusux-cli-vVERSION-SYSTEM-ARCH.tar.gz for linux, macos and windows
# on amd64 and arm64. Each holds the one file and the licence. Windows has
# had tar since Windows 10, so it needs no .zip.
#
# release-local.sh and .cirrus/release.yml run it beside bundle.sh.
set -euo pipefail
[ $# = 2 ] || { echo "usage: scripts/cli-bundles.sh VERSION OUT" >&2; exit 64; }
version=$1
mkdir -p "$2"
out=$(cd "$2" && pwd)
cd "$(dirname "$0")/.."

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
for system in linux macos windows; do
	os=$system file=cirrusux
	case "$system" in macos) os=darwin ;; windows) file=cirrusux.exe ;; esac
	for arch in amd64 arm64; do
		dir=$stage/$system-$arch
		mkdir "$dir"
		GOOS=$os GOARCH=$arch make --no-print-directory build-cli CLI="$dir/$file" >/dev/null
		cp LICENSE "$dir/"
		chmod 755 "$dir/$file"
		chmod 644 "$dir/LICENSE"
		name=cirrusux-cli-v$version-$system-$arch.tar.gz
		tar -C "$dir" --owner=0 --group=0 --numeric-owner --sort=name -czf "$out/$name" LICENSE "$file"
		echo "$out/$name"
	done
done
