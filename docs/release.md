# Releasing

Releases are cut from `main`. The whole flow is: bump the changelog, run
`scripts/release.sh`, review and push, let CI publish, then submit to the AUR.

## 1. Write the changelog

Move the entries under **Unreleased** in [CHANGELOG.md](../CHANGELOG.md) into a new
`## <version>` section (e.g. `## 1.1.0`), give Unreleased its empty subsections back, and
commit the result on its own. The release script checks the changelog but never edits it.

## 2. Run the release script

```sh
scripts/release.sh 1.1.0
```

The script fails fast, with a message, on anything off: a dirty tree, a branch other than
`main`, an existing `v1.1.0` tag, a missing changelog section, or a failing
`go vet ./...`, `go test ./...` or `go build -o apptray .`. When all checks pass it bumps
the version const in `main.go` and `pkgver`/`pkgrel` in `PKGBUILD`, commits
`chore: release v1.1.0`, and creates the annotated tag `v1.1.0`. It never pushes.

## 3. Review and push

Look the commit and tag over, then push both by hand:

```sh
git push origin main
git push origin v1.1.0
```

## 4. CI builds and publishes

Pushing the tag triggers [.github/workflows/release.yml](../.github/workflows/release.yml).
It rebuilds and tests on Arch Linux, shellchecks the scripts and PKGBUILD, computes the
sha256 of the source tarball for the tag, generates the `.SRCINFO` the AUR commit needs,
and creates the GitHub release with the `## <version>` changelog section as notes,
attaching the filled-in PKGBUILD, `.SRCINFO` and `sha256sums.txt`.

## 5. AUR

If the repository secret `AUR_SSH_PRIVATE_KEY` is configured, CI pushes the filled-in
PKGBUILD and `.SRCINFO` to the AUR package automatically. Otherwise the workflow prints
manual submission instructions; follow them. The AUR package must exist first — register
it at <https://aur.archlinux.org/> if this is the first release.

When updating the package by hand, take the filled-in PKGBUILD and `.SRCINFO` from the
GitHub release assets, test the build, then submit:

```sh
makepkg -si                          # build, run the test suite, install
makepkg --printsrcinfo > .SRCINFO    # regenerate if you edited the PKGBUILD
git add PKGBUILD .SRCINFO
git commit -m "apptray 1.1.0" && git push
```

To fill the checksum locally instead of using the release asset, run
`scripts/aur-sum.sh 1.1.0` (the tag must be pushed first, and the version must match
`pkgver`) or `updpkgsums`, then regenerate `.SRCINFO` as above.

**Don't re-tag after pushing.** The checksum depends on the tag's tarball, so a new tag
means a new checksum and a new CI run. If a release goes wrong, fix forward with a new
version instead.