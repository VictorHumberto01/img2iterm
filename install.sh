#!/bin/sh
# Installs img2iterm and keeps the "img2iterm Wallpaper" iTerm2 profile in
# sync with the wallpaper while iTerm2 is open.
#
#   ./install.sh               install, or update after pulling changes
#   ./install.sh -d 30         install with a hue deviation (see README)
#   ./install.sh --uninstall   remove everything this script installed
set -eu
cd "$(dirname "$0")"

SUPPORT="$HOME/Library/Application Support/iTerm2"
LAUNCHER="$SUPPORT/Scripts/AutoLaunch/img2iterm.py"
PROFILE="$SUPPORT/DynamicProfiles/img2iterm.json"
CONFIG="$HOME/.config/img2iterm"
USAGE="usage: ./install.sh [-d <0-180>] | --uninstall"

die() {
  printf 'img2iterm: %s\n' "$*" >&2
  exit 1
}

[ "$(uname)" = Darwin ] || die "img2iterm needs macOS and iTerm2"

if [ "${1:-}" = "--uninstall" ]; then
  pkill -f "img2iterm -watch" 2>/dev/null || true
  rm -f "$LAUNCHER" "$PROFILE"
  rm -rf "$CONFIG"
  if command -v go >/dev/null 2>&1; then
    rm -f "$(go env GOPATH)/bin/img2iterm"
  fi
  echo "Removed img2iterm, its AutoLaunch script and the profile."
  echo 'If "img2iterm Wallpaper" was your default profile, choose another one in iTerm2 > Settings > Profiles.'
  exit 0
fi

DEVIATION=""
case "$#:${1:-}" in
  0:) ;;
  2:-d) DEVIATION="$2" ;;
  *) die "$USAGE" ;;
esac
case "$DEVIATION" in
  *[!0-9.]*) die "-d takes a number from 0 to 180" ;;
esac

command -v go >/dev/null 2>&1 || die "Go is required to build img2iterm: brew install go, or https://go.dev/dl/"

echo "Building img2iterm..."
go install .
BIN="$(go env GOPATH)/bin/img2iterm"

# Writes the profile now, so it can be selected right away. Also checks -d
"$BIN" ${DEVIATION:+-d "$DEVIATION"}

ARGS='"-watch"'
[ -n "$DEVIATION" ] && ARGS="$ARGS, \"-d\", \"$DEVIATION\""

mkdir -p "$(dirname "$LAUNCHER")"
cat >"$LAUNCHER" <<EOF
#!/usr/bin/env python3
# Starts img2iterm with iTerm2. It keeps the "img2iterm Wallpaper" profile in
# sync with the wallpaper and exits when iTerm2 quits.
# Installed by img2iterm's install.sh; run it again to change the options.
import os

BIN = "$BIN"
os.execv(BIN, [BIN, $ARGS])
EOF
echo "Installed $LAUNCHER"

cat <<'EOF'

Next steps:
  1. iTerm2 > Settings > Profiles: select "img2iterm Wallpaper", then
     Other Actions... > Set as Default.
  2. iTerm2 runs AutoLaunch scripts with its Python runtime. If it is not
     installed, use Scripts > Manage > Install Python Runtime.
  3. Start it with Scripts > AutoLaunch > img2iterm.py, or restart iTerm2.
     If it was already running, restart it there to use the new version.
EOF

# Older versions applied colors from the shell startup file, which would now
# override the profile in every new session
OLD=$(grep -n 'img2iterm' "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile" 2>/dev/null || true)
if [ -n "$OLD" ]; then
  printf '\n  4. Remove these lines, from an older img2iterm setup:\n'
  printf '%s\n' "$OLD" | sed 's/^/       /'
fi
