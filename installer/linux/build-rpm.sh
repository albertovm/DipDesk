#!/bin/sh
# Builds the RPM packages into dist/, for Fedora, openSUSE, RHEL and the like.
# Needs Go and rpmbuild (on Debian or Ubuntu: apt install rpm).
#   sh installer/linux/build-rpm.sh
set -eu
umask 022
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd); cd "$root"
version=$(sed -n 's/.*appVersion = "\([^"]*\)".*/\1/p' server.go)
export CGO_ENABLED=0 GOOS=linux SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}"
mkdir -p dist
for arch in x86_64 aarch64 armv7hl; do
  w=$(mktemp -d); s="$w/src"; mkdir -p "$s/linux"
  case $arch in x86_64) export GOARCH=amd64;; aarch64) export GOARCH=arm64;; armv7hl) export GOARCH=arm GOARM=7;; esac
  go build -trimpath -ldflags "-s -w" -o "$s/dipdesk" .
  cp "$here"/dipdesk.desktop "$here"/60-dipdesk.rules "$here"/dipdesk.png "$here"/dipdesk.svg "$here"/dipdesk.1 "$s/linux/"
  cp README.md LICENSE docs/DipDesk-User-Guide.pdf "$s/"; cp ui/fonts/LICENSE.txt "$s/OFL.txt"
  rpmbuild -bb --quiet --target "$arch-linux" --define "_topdir $w/rpm" --define "ddversion $version" --define "ddsrc $s" \
    --define "use_source_date_epoch_as_buildtime 1" --define "clamp_mtime_to_source_date_epoch 1" --define "_buildhost dipdesk" \
    "$here/dipdesk.spec"
  find "$w/rpm/RPMS" -name '*.rpm' -exec cp {} dist/ \;
  rm -rf "$w"
done
ls -la dist/*.rpm
