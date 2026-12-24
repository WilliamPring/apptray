# Maintainer: will <will@example.com>
pkgname='apptray'
pkgver='1.0.0'
pkgrel=1
pkgdesc='A fast, keyboard-driven application launcher for Linux'
arch=('x86_64' 'aarch64')
url='https://github.com/will/apptray'
license=('MIT')
depends=('go' 'xclip')
makedepends=('go')
source=("${pkgname}-${pkgver}.tar.gz::https://github.com/will/apptray/archive/refs/tags/v${pkgver}.tar.gz")
sha256sums=('SKIP')

build() {
  cd "${pkgname}-${pkgver}"
  go build -o apptray .
}

package() {
  cd "${pkgname}-${pkgver}"
  install -Dm755 apptray "${pkgdir}/usr/local/bin/apptray"
}
