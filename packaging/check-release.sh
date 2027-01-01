#!/usr/bin/env bash
# Run on the amd64 release runner. Emulate the other static Linux binaries.
set -euo pipefail
version=${1:?expected release version}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for arch in amd64 arm64 armhf i386; do
  deb="dist/smarthealth_${version}_${arch}.deb"
  package_version=$(dpkg-deb -f "$deb" Version)
  dpkg-deb -x "$deb" "$work/$arch"
  binary="$work/$arch/usr/bin/smarthealth"
  case "$arch" in
    amd64) command=("$binary") ;;
    arm64) command=(qemu-aarch64 "$binary") ;;
    armhf) command=(qemu-arm "$binary") ;;
    i386)  command=(qemu-i386 "$binary") ;;
  esac
  reported=$("${command[@]}" --version)
  echo "$arch: package $package_version, $reported"
  if [[ $package_version != "$version" || $reported != "smarthealth $version "* ]]; then
    echo "Expected package and executable version $version for $arch" >&2
    exit 1
  fi
done
