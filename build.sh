#!/bin/sh
# Builds bin/Chyron.app (Mac) and bin/chyron.exe (Windows). Needs a Mac with the Command Line Tools and Go.
set -e
cd "$(dirname "$0")"
command -v go >/dev/null || exec nix shell github:NixOS/nixpkgs/nixpkgs-unstable#go_1_27 -c "$0" "$@"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION:-} -H windowsgui" -o bin/chyron.exe . & windows=$!
app=bin/Chyron.app/Contents
mkdir -p $app/MacOS $app/Resources
cp icon/Chyron.icns $app/Resources/
export MACOSX_DEPLOYMENT_TARGET=14.0 CGO_CFLAGS=-mmacosx-version-min=14.0 CGO_LDFLAGS=-mmacosx-version-min=14.0
go build -trimpath -ldflags "-s -w -X main.version=${VERSION:-} -extldflags=-Wl,-w" -o $app/MacOS/chyron .
cat > $app/Info.plist <<X
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Chyron</string>
<key>CFBundleIdentifier</key><string>com.github.ewilazarus.chyron</string>
<key>CFBundleExecutable</key><string>chyron</string>
<key>CFBundleIconFile</key><string>Chyron</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleVersion</key><string>${VERSION:-0.0.0}</string>
<key>CFBundleShortVersionString</key><string>${VERSION:-0.0.0}</string>
<key>LSMinimumSystemVersion</key><string>14.0</string>
<key>LSUIElement</key><true/>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
X
codesign --force --sign - bin/Chyron.app 2>/dev/null
wait $windows
