#!/bin/sh
# Builds the Debian packages into dist/. Needs Go and dpkg-deb.
#   sh installer/linux/build-deb.sh
set -eu
umask 022
here=$(cd "$(dirname "$0")" && pwd); root=$(cd "$here/../.." && pwd); cd "$root"
version=$(sed -n 's/.*appVersion = "\([^"]*\)".*/\1/p' server.go)
export CGO_ENABLED=0 GOOS=linux SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || date +%s)}"
mkdir -p dist
for arch in amd64 arm64 armhf; do
  d=$(mktemp -d)
  case $arch in armhf) export GOARCH=arm GOARM=6;; *) export GOARCH=$arch;; esac # ARMv6: every Raspberry Pi
  mkdir -p "$d/DEBIAN" "$d/usr/bin" "$d/usr/share/applications" "$d/usr/share/doc/dipdesk" "$d/usr/lib/udev/rules.d" \
    "$d/usr/share/icons/hicolor/256x256/apps" "$d/usr/share/icons/hicolor/scalable/apps" "$d/usr/share/man/man1"
  go build -trimpath -ldflags "-s -w" -o "$d/usr/bin/dipdesk" .
  install -m 644 "$here/dipdesk.desktop" "$d/usr/share/applications/"
  install -m 644 "$here/60-dipdesk.rules" "$d/usr/lib/udev/rules.d/"
  install -m 644 "$here/dipdesk.png" "$d/usr/share/icons/hicolor/256x256/apps/"
  install -m 644 "$here/dipdesk.svg" "$d/usr/share/icons/hicolor/scalable/apps/"
  install -m 644 README.md docs/DipDesk-User-Guide.pdf "$d/usr/share/doc/dipdesk/"
  install -m 644 "$here/copyright" "$d/usr/share/doc/dipdesk/copyright"
  gzip -9n < "$here/dipdesk.1" > "$d/usr/share/man/man1/dipdesk.1.gz"
  printf 'dipdesk (%s) unstable; urgency=low\n\n  * See https://github.com/myqrplife/DipDesk\n\n -- myqrplife <370959889+myqrplife@users.noreply.github.com>  %s\n' \
    "$version" "$(date -uR -d "@$SOURCE_DATE_EPOCH")" | gzip -9n > "$d/usr/share/doc/dipdesk/changelog.gz"
  for s in postinst postrm; do install -m 755 "$here/$s" "$d/DEBIAN/$s"; done
  cat > "$d/DEBIAN/control" <<C
Package: dipdesk
Version: $version
Architecture: $arch
Maintainer: myqrplife <370959889+myqrplife@users.noreply.github.com>
Installed-Size: $(du -sk "$d/usr" | cut -f1)
Recommends: chromium | chromium-browser | google-chrome-stable | www-browser, xdg-utils, xdg-user-dirs
Section: hamradio
Priority: optional
Homepage: https://github.com/myqrplife/DipDesk
Description: antenna analyzer for the NanoVNA
 DipDesk measures antennas, coax and filters with a NanoVNA connected by USB.
 It shows SWR, impedance, Smith charts, cable length and loss, and filter
 response, and saves Touchstone files, CSV files and one-page reports.
 .
 It is in the style of the DipStick firmware, and works with a NanoVNA running
 the stock NanoVNA-D firmware. A demo mode needs no NanoVNA.
C
  (cd "$d" && find usr -type f -exec md5sum {} + > DEBIAN/md5sums)
  dpkg-deb --root-owner-group -Zxz --build "$d" "dist/dipdesk_${version}_$arch.deb"
  rm -rf "$d"
done
