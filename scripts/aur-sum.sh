#!/usr/bin/env bash
#
# Compute the sha256 of the tagged source tarball apptray is released from
# and fill it into the sha256sums line of PKGBUILD.
#
# Usage: scripts/aur-sum.sh [version]
#
# The version defaults to pkgver parsed from PKGBUILD and, if given, must
# match it. The tag v<version> must already be pushed to GitHub for the
# download to succeed. This script never pushes anything.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

die() {
  echo "aur-sum.sh: $1" >&2
  exit 1
}

case "${1:-}" in
  -h | --help)
    cat <<'EOF'
Usage: scripts/aur-sum.sh [version]          (version is X.Y.Z, e.g. 1.1.0)

Downloads the tagged source tarball
  https://github.com/WilliamPring/apptray/archive/refs/tags/v<version>.tar.gz
(the same URL the PKGBUILD source uses), computes its sha256, rewrites the
sha256sums=('...') line in PKGBUILD in place and prints the value.

The version defaults to the pkgver parsed from PKGBUILD and, if given, must
match it (run scripts/release.sh <version> first to bump pkgver). The tag
must already be pushed to GitHub. Nothing is pushed by this script. Manual
alternative: updpkgsums.
EOF
    exit 0
    ;;
esac

pkgbuild="PKGBUILD"
[ -f "$pkgbuild" ] || die "PKGBUILD not found in $(pwd)"

pkgver="$(sed -n 's/^pkgver=//p' "$pkgbuild" | head -n 1)"
[ -n "$pkgver" ] || die "could not parse pkgver from PKGBUILD"

version="${1:-$pkgver}"

if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  die "malformed version '$version'; expected X.Y.Z (e.g. 1.1.0)"
fi

# The checksum is only valid for the tarball the PKGBUILD source= line
# points at (v<pkgver>). A version that disagrees with pkgver would
# silently write a checksum for a different tarball.
if [ "$version" != "$pkgver" ]; then
  die "version '$version' does not match pkgver '$pkgver' in PKGBUILD; run scripts/release.sh ${version} first to bump pkgver, or pass no argument to use pkgver"
fi

url="$(sed -n "s/^url='\([^']*\)'\$/\1/p" "$pkgbuild" | head -n 1)"
[ -n "$url" ] || die "could not parse url from PKGBUILD"

# Fail early if there is no sha256sums line to update, before downloading.
grep -q "^sha256sums=(" "$pkgbuild" ||
  die "PKGBUILD has no sha256sums=(...) line to update"

tarball_url="${url}/archive/refs/tags/v${version}.tar.gz"

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

if ! curl -fsSL -o "$tmp" "$tarball_url"; then
  die "download failed for ${tarball_url}; has tag v${version} been pushed?"
fi

sum="$(sha256sum "$tmp" | awk '{print $1}')"

sed -i "s/^sha256sums=(.*)\$/sha256sums=('${sum}')/" "$pkgbuild"
grep -q "^sha256sums=('${sum}')\$" "$pkgbuild" ||
  die "failed to update sha256sums in PKGBUILD"

echo "$sum"