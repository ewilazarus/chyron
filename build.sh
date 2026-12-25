#!/bin/sh
# Builds bin/chyron (Mac) and bin/chyron.exe (Windows).
cd "$(dirname "$0")" && exec nix shell github:NixOS/nixpkgs/nixpkgs-unstable#go_1_27 -c sh -c '
gofmt -w *.go
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H windowsgui" -o bin/chyron.exe . & w=$!
export MACOSX_DEPLOYMENT_TARGET=14.0 CGO_CFLAGS=-mmacosx-version-min=14.0 CGO_LDFLAGS=-mmacosx-version-min=14.0
go build -ldflags "-extldflags=-Wl,-w" -o bin/chyron . || exit 1
wait $w'
