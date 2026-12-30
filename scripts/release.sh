#!/usr/bin/env bash
#
# Prepare an apptray release: verify readiness, bump the version in the
# places it is recorded, commit and create an annotated tag.
#
# The script never pushes anything. Review the commit and the tag, then
# push main and the tag by hand (see docs/release.md); CI publishes the
# release.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

usage() {
  cat <<'EOF'
Usage: scripts/release.sh <version>          (version is X.Y.Z, e.g. 1.1.0)

Prepares a release of apptray:
  - checks the tree is clean on branch main and the repo is intact
  - checks v<version> does not exist yet and CHANGELOG.md has a
    '## <version>' section (the changelog itself is never edited)
  - runs go vet ./..., go test ./... and go build -o apptray .
  - bumps the version const in main.go and pkgver/pkgrel in PKGBUILD
  - commits 'chore: release v<version>' and creates annotated tag v<version>

It never pushes. Afterwards, review the commit and tag, then push main
and the tag to origin by hand. CI (.github/workflows/release.yml) then
builds and publishes the release. See docs/release.md for the full flow.
EOF
}

die() {
  echo "release.sh: $1" >&2
  exit 1
}

case "${1:-}" in
  -h | --help)
    usage
    exit 0
    ;;
esac

version="${1:-}"

if [ -z "$version" ]; then
  die "missing version argument; usage: scripts/release.sh <version> (e.g. 1.1.0), or --help"
fi

if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  die "malformed version '$version'; expected X.Y.Z (e.g. 1.1.0)"
fi

git rev-parse --git-dir >/dev/null 2>&1 || die "not inside a git repository"

branch="$(git branch --show-current)"
if [ "$branch" != "main" ]; then
  die "not on branch main (currently on '$branch'); releases are cut from main"
fi

if [ -n "$(git status --porcelain)" ]; then
  die "working tree is dirty; commit or stash your changes first"
fi

if git rev-parse -q --verify "refs/tags/v${version}" >/dev/null; then
  die "tag v${version} already exists"
fi

# The changelog is checked, never edited: move the Unreleased entries under
# a '## <version>' heading and commit before running this script.
escaped_version="${version//./\\.}"
if ! grep -q "^## ${escaped_version}\$" CHANGELOG.md; then
  die "CHANGELOG.md has no '## ${version}' section; add it before releasing"
fi

go vet ./... || die "go vet ./... failed"
go test ./... || die "go test ./... failed"
go build -o apptray . || die "go build -o apptray . failed"

# Bump the version in the two places it is recorded. Only these two files
# are staged, so unrelated changes stay out of the release commit.
sed -i "s/^const version = \".*\"\$/const version = \"${version}\"/" main.go
grep -q "^const version = \"${version}\"\$" main.go ||
  die "failed to update the version const in main.go"

sed -i -e "s/^pkgver=.*/pkgver=${version}/" -e "s/^pkgrel=.*/pkgrel=1/" PKGBUILD
grep -q "^pkgver=${version}\$" PKGBUILD ||
  die "failed to update pkgver in PKGBUILD"

git add main.go PKGBUILD
git commit -m "chore: release v${version}"
git tag -a "v${version}" -m "apptray v${version}"

echo
echo "Release v${version} prepared locally. Nothing was pushed."
echo "Next steps (see docs/release.md):"
echo "  1. Review the commit and tag: git show --stat HEAD, git tag -n v${version}"
echo "  2. Push main and tag v${version} to origin by hand (see docs/release.md)"
echo "  3. CI (.github/workflows/release.yml) verifies, builds and publishes the release."
