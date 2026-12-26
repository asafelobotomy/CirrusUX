#!/bin/bash
# release-local.sh vX.Y.Z [--publish [NOTES]]: build a release on this
# machine. It checks the tag against VERSION and that install.sh holds a
# release key, builds the UI, a bundle for each CPU and the command line
# tool's downloads, and writes SHA256SUMS.
#
# Without --publish it stops there, with everything in dist/ to look at.
# With --publish it also creates the GitHub release from those files (gh,
# signed in), with the text of the file NOTES if one is given; keep that
# file outside the checkout. Nothing is signed here: afterwards run
#
#   scripts/sign-release.sh vX.Y.Z --no-attestation
#   scripts/verify-release.sh vX.Y.Z
#
# --no-attestation because GitHub attests only what its own workflows build.
# Your signature is what install.sh checks, so sign only a release you built
# yourself from a checkout you trust.
#
# It builds the tag, not whatever is in the working tree: the checkout must
# be clean and HEAD must be the tag, so the release matches the tagged code.
#
#   CIRRUS_REPO   the repository to publish to (default asafelobotomy/CirrusUX)
#   CIRRUS_DIST   where the files go (default dist/, which must be empty)
set -euo pipefail
REPO=${CIRRUS_REPO:-asafelobotomy/CirrusUX}
cd "$(dirname "$0")/.."
die() {
	echo "release-local: $*" >&2
	exit 1
}

usage="usage: scripts/release-local.sh vX.Y.Z [--publish [NOTES]]"
version="" publish=no notes=""
for a; do
	case "$a" in
	--publish) publish=yes ;;
	v[0-9]*) version=$a ;;
	*)
		if [ "$publish" = no ] || [ -n "$notes" ] || [ ! -s "$a" ]; then die "$usage"; fi
		notes=$(realpath "$a")
		;;
	esac
done
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "$usage"
dist=${CIRRUS_DIST:-dist}

[ "v$(cat VERSION)" = "$version" ] || die "$version doesn't match VERSION ($(cat VERSION)): run make bump first"
# A release whose install.sh holds no release key would install unsigned bundles.
grep -q "^RELEASE_KEY='release@cirrusux namespaces=\"cirrusux-release\" ssh-" install.sh ||
	die "install.sh holds no release key (RELEASE_KEY)"
[ -z "$(git status --porcelain)" ] || die "the checkout has changes that aren't committed: a release is built from the tag alone"
tagged=$(git rev-parse -q --verify "refs/tags/$version^{commit}") || die "there is no tag $version here: git tag -a $version -m 'CirrusUX ${version#v}'"
[ "$tagged" = "$(git rev-parse HEAD)" ] || die "HEAD isn't the commit tagged $version: check the tag out first"
if [ "$publish" = yes ]; then
	command -v gh >/dev/null || die "--publish needs gh, signed in"
	git ls-remote --exit-code --tags origin "refs/tags/$version" >/dev/null ||
		die "the tag $version isn't on GitHub yet: git push origin main $version"
fi

make --no-print-directory web
mkdir -p "$dist"
[ -z "$(ls -A "$dist")" ] || die "$dist/ isn't empty: clear it first, so only this build's files are published"
for arch in amd64 arm64; do
	scripts/bundle.sh "${version#v}" "$arch" "$dist"
done
scripts/cli-bundles.sh "${version#v}" "$dist"
cp install.sh "$dist/"
(cd "$dist" && sha256sum ./*.tar.gz install.sh | sed 's|\./||' >SHA256SUMS && cat SHA256SUMS)

if [ "$publish" != yes ]; then
	echo "Built $version in $dist/. Nothing was published; add --publish to create the release."
	exit 0
fi
text=(--notes "Ready-to-install bundles (static binaries and setup, amd64 and arm64). Install with install.sh, which checks their signature (SHA256SUMS.sig, added once the maintainers have signed the release) and SHA256SUMS; see docs/INSTALL.md.")
[ -z "$notes" ] || text=(--notes-file "$notes")
gh release create "$version" "$dist"/*.tar.gz "$dist/install.sh" "$dist/SHA256SUMS" -R "$REPO" \
	--title "CirrusUX ${version#v}" --verify-tag "${text[@]}"
echo "Published $version. It installs nowhere until it is signed:"
echo "  scripts/sign-release.sh $version --no-attestation && scripts/verify-release.sh $version"
