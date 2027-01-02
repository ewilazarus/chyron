#!/bin/sh
# Installs or updates Chyron on a Mac. CHYRON_VERSION=v1.2.3 picks a release; the default is the latest.
set -eu

main() {
  repo=ewilazarus/chyron
  file=Chyron-mac.zip
  version=${CHYRON_VERSION:-}
  fail() { echo "chyron: $1" >&2; exit 1; }

  [ "$(uname -s)" = Darwin ] || fail "this installer is for macOS; on Windows use install.ps1"
  [ "$(sysctl -n hw.optional.arm64 2>/dev/null)" = 1 ] || fail "the download is for Apple silicon; build it from source on an Intel Mac"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  if [ -n "$version" ]; then from=download/$version; else from=latest/download; fi
  echo "Downloading Chyron..."
  curl -fsSL -o "$tmp/$file" "https://github.com/$repo/releases/$from/$file" || fail "the download failed"
  ditto -x -k "$tmp/$file" "$tmp"
  codesign --verify "$tmp/Chyron.app" || fail "the download is damaged"

  # Only the bar itself, not a chyron command that happens to run. Without -a, pkill spares the bar if that started this.
  pkill -a -f '/Chyron\.app/Contents/MacOS/chyron( -|$)' || true
  pkill -a -f '^([^ ]*/)?chyron( -|$)' || true # started in a terminal, such as chyron --plugin
  rm -rf /Applications/Chyron.app
  mv "$tmp/Chyron.app" /Applications/
  mkdir -p "$HOME/.local/bin"
  ln -sf /Applications/Chyron.app/Contents/MacOS/chyron "$HOME/.local/bin/chyron"
  sleep 1 # the old one has to give up its port
  open /Applications/Chyron.app

  echo "Installed. The bar shows once something is posted:"
  echo '  chyron set hello --text "Hello"'
  case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) echo "For the chyron command, add ~/.local/bin to your PATH." ;; esac
}

main # at the end, so that half a download runs nothing
