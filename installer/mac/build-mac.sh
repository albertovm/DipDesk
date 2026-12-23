#!/bin/sh
# Builds DipDesk.app (Apple Silicon and Intel in one) and a .dmg holding it.
# Runs on a Mac with Xcode's command line tools and Go: GitHub Actions does it for
# each release (.github/workflows/mac.yml). Output: dist/DipDesk-VERSION-Mac.dmg
set -eu
cd "$(dirname "$0")/../.."
version=$(sed -n 's/.*appVersion = "\([^"]*\)".*/\1/p' server.go)
export CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=11.0
work=$(mktemp -d)
for arch in arm64 amd64; do
  a=$arch; [ "$arch" = amd64 ] && a=x86_64
  CC="clang -arch $a" CXX="clang++ -arch $a" GOOS=darwin GOARCH=$arch \
    go build -trimpath -ldflags "-s -w" -o "$work/DipDesk-$arch" .
done
app="$work/DipDesk.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/DipDesk" "$work/DipDesk-arm64" "$work/DipDesk-amd64"
sed "s/@VERSION@/$version/g" installer/mac/Info.plist > "$app/Contents/Info.plist"
cp installer/mac/DipDesk.icns "$app/Contents/Resources/DipDesk.icns"
plutil -lint "$app/Contents/Info.plist"
# Not from an Apple Developer account: signed only so macOS will run it at all.
codesign --force --deep --sign - "$app"
codesign --verify --verbose "$app"
lipo -info "$app/Contents/MacOS/DipDesk"
mkdir -p "$work/dmg" dist
cp -R "$app" "$work/dmg/"
ln -s /Applications "$work/dmg/Applications"
cp installer/mac/first-open.txt "$work/dmg/Opening DipDesk the first time.txt"
rm -f "dist/DipDesk-$version-Mac.dmg"
hdiutil create -volname "DipDesk $version" -srcfolder "$work/dmg" -ov -format UDZO "dist/DipDesk-$version-Mac.dmg"
rm -rf "$work"
echo "dist/DipDesk-$version-Mac.dmg"
