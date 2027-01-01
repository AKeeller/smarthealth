#!/usr/bin/env bash
set -euo pipefail
version=$1
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 4
export COPYFILE_DISABLE=1
umask 022
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
scripts=internal/cli/completions
artifacts=()
for arch in amd64 arm64 armhf i386; do
  root="$work/$arch"
  mkdir -p "$root"/{DEBIAN,usr/bin,usr/share/man/man1,usr/share/doc/smarthealth}
  mkdir -p "$root/usr/share"/{bash-completion/completions,zsh/vendor-completions,fish/vendor_completions.d}
  install -m644 "$scripts/smarthealth.bash" "$root/usr/share/bash-completion/completions/smarthealth"
  install -m644 "$scripts/_smarthealth" "$root/usr/share/zsh/vendor-completions/"
  install -m644 "$scripts/smarthealth.fish" "$root/usr/share/fish/vendor_completions.d/"
  install -m755 "dist/$arch/smarthealth" "$root/usr/bin/"
  { cat LICENSE; echo; cat THIRD_PARTY_NOTICES; } > "$root/usr/share/doc/smarthealth/copyright"
  gzip -n -9 -c man/smarthealth.1 > "$root/usr/share/man/man1/smarthealth.1.gz"
  cat > "$root/DEBIAN/control" <<CONTROL
Package: smarthealth
Version: $version
Section: utils
Priority: optional
Architecture: $arch
Maintainer: Smarthealth contributors <alberto@amoruso.dev>
Depends: smartmontools (>= 7.0)
Description: Read-only SMART disk health reports
 Interpret SMART data for SATA, NVMe and SAS disks in a terminal or JSON.
CONTROL
  deb="smarthealth_${version}_${arch}.deb"
  archive="smarthealth_${version}_linux_${arch}.tar.gz"
  dpkg-deb --root-owner-group -Zgzip --build "$root" "dist/$deb"
  tar -czf "dist/$archive" LICENSE THIRD_PARTY_NOTICES man/smarthealth.1 -C "dist/$arch" smarthealth
  test "$(dpkg-deb -f "dist/$deb" Architecture)" = "$arch"
  test "$(dpkg-deb -f "dist/$deb" Version)" = "$version"
  dpkg-deb -x "dist/$deb" "$work/check-$arch"
  cmp "$work/check-$arch/usr/bin/smarthealth" "dist/$arch/smarthealth"
  tar -xOzf "dist/$archive" smarthealth | cmp - "dist/$arch/smarthealth"
  artifacts+=("$deb" "$archive")
done
cd dist
shasum -a 256 "${artifacts[@]}" > checksums.txt
shasum -a 256 -c checksums.txt
