# Maintainer: William Pring <williampring at pm dot me>
pkgname=apptray
pkgver=1.0.0
pkgrel=1
pkgdesc='Launcher, window switcher, command runner and power menu for i3 and sway'
arch=('x86_64' 'aarch64')
url='https://github.com/WilliamPring/apptray'
license=('MIT')
depends=('glibc' 'libglvnd' 'libx11' 'libxcursor' 'libxrandr' 'libxinerama' 'libxi' 'libxxf86vm')
# Fyne builds via cgo: gcc + pkg-config and the X11/GL header set are needed
# at build time (and by the full test suite in check()). Verified against a
# clean archlinux container; without these a clean-chroot AUR build fails.
makedepends=('go' 'gcc' 'pkg-config' 'libxkbcommon' 'libxcursor' 'libxrandr'
             'libxinerama' 'libxi' 'libxxf86vm' 'mesa')
optdepends=('i3-wm: window switching and focus'
            'sway: window switching and focus under sway'
            'i3lock: Lock screen under i3'
            'swaylock: Lock screen under sway')
source=("${pkgname}-${pkgver}.tar.gz::${url}/archive/refs/tags/v${pkgver}.tar.gz")
sha256sums=('SKIP')

prepare() {
  cd "${pkgname}-${pkgver}"
  export GOPATH="${srcdir}/gopath"
  go mod download
}

build() {
  cd "${pkgname}-${pkgver}"
  export GOPATH="${srcdir}/gopath"
  export CGO_CPPFLAGS="${CPPFLAGS}"
  export CGO_CFLAGS="${CFLAGS}"
  export CGO_CXXFLAGS="${CXXFLAGS}"
  export CGO_LDFLAGS="${LDFLAGS}"
  export GOFLAGS="-buildmode=pie -trimpath -mod=readonly -modcacherw"
  go build -o apptray .
}

check() {
  cd "${pkgname}-${pkgver}"
  export GOPATH="${srcdir}/gopath"
  go test ./...
}

package() {
  cd "${pkgname}-${pkgver}"
  install -Dm755 apptray "${pkgdir}/usr/bin/apptray"
  install -Dm644 LICENSE "${pkgdir}/usr/share/licenses/${pkgname}/LICENSE"
  install -Dm644 README.md "${pkgdir}/usr/share/doc/${pkgname}/README.md"
  install -Dm644 apptray.conf "${pkgdir}/usr/share/doc/${pkgname}/apptray.conf.example"
  install -Dm644 docs/i3.md "${pkgdir}/usr/share/doc/${pkgname}/i3.md"
}
