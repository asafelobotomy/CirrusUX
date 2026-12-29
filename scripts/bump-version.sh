#!/bin/sh
# Writes a new version everywhere it lives: VERSION, web/package.json (and its
# lock file), the download example in docs/CLI.md, and a dated CHANGELOG.md
# section that takes over the Unreleased notes. Doesn't commit or tag; the script prints the next steps.
set -eu

v=${1:?usage: scripts/bump-version.sh X.Y.Z}
if ! printf '%s' "$v" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
	echo "not a semantic version (X.Y.Z): $v" >&2
	exit 2
fi
cd "$(dirname "$0")/.."

if grep -q "^## \[$v\]" CHANGELOG.md; then
	echo "CHANGELOG.md already has a $v section" >&2
	exit 1
fi
if git rev-parse -q --verify "refs/tags/v$v" >/dev/null; then
	echo "tag v$v already exists" >&2
	exit 1
fi

printf '%s\n' "$v" > VERSION
(cd web && npm version "$v" --no-git-tag-version --allow-same-version >/dev/null)
# docs/CLI.md's example downloads this release.
sed -i -E "s/^v=v[0-9]+\\.[0-9]+\\.[0-9]+ /v=v$v /; s/cirrusux-cli-v[0-9]+\\.[0-9]+\\.[0-9]+-/cirrusux-cli-v$v-/g" docs/CLI.md
grep -q "^v=v$v " docs/CLI.md || { echo "docs/CLI.md's download example wasn't found" >&2; exit 1; }
today=$(date -u +%Y-%m-%d)
sed -i "s/^## \[Unreleased\]\$/## [Unreleased]\n\n## [$v] - $today/" CHANGELOG.md

echo "Version is now $v. Check CHANGELOG.md, then:"
echo "  make test"
echo "  git commit -am 'Release v$v'"
echo "  git tag -a v$v -m 'CirrusUX $v'"
echo "  git push origin main v$v"
