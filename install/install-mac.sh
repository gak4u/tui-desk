#!/bin/sh
# Installs desk on this Mac: builds it natively and puts it in ~/.local/bin.
# Run `desk` in a terminal (Ghostty, kitty, WezTerm, iTerm2…) to open the desktop.
#
#   sh install/install-mac.sh          desk only; lists the Start menu apps that are missing
#   sh install/install-mac.sh --apps   also installs the missing apps with Homebrew
#
# Needs Go and the Xcode Command Line Tools (xcode-select --install) to build.
# Uninstall: rm ~/.local/bin/desk, and ~/.config/desk if you want the settings gone.
set -eu
cd "$(dirname "$0")/.."

# The Start menu apps on macOS, as "program:Homebrew formula".
apps="yazi:yazi micro:micro btop:btop mc:mc cha:chawan"

with_apps=no
case "${1:-}" in
  --apps) with_apps=yes ;;
  "") ;;
  *) echo "usage: $0 [--apps]" >&2; exit 2 ;;
esac

bin="$HOME/.local/bin"
conf="$HOME/.config/desk"
mkdir -p "$bin" "$conf"

go build -trimpath -ldflags="-s -w" -o "$bin/desk.new" ./cmd/desk
mv "$bin/desk.new" "$bin/desk"

# The Start menu. Apps that are not installed are left out, so installing one
# later makes it appear.
if [ ! -e "$conf/apps" ]; then
  cat > "$conf/apps" <<'EOF'
# Start menu: one app per line, "Name|command|icon" (icon optional; an empty command opens your shell).
# Apps whose program is not installed are not shown.
Files|yazi
Web Browser|cha https://duckduckgo.com/lite
Terminal|
Text Editor|micro
Text Editor (Vim)|vim
System Monitor|btop
System Monitor (htop)|htop
Commander|mc
EOF
fi

missing=""
for a in $apps; do
  command -v "${a%%:*}" >/dev/null 2>&1 || missing="$missing ${a#*:}"
done
if [ -n "$missing" ]; then
  if [ "$with_apps" = yes ]; then
    command -v brew >/dev/null || { echo "Homebrew is needed for --apps: https://brew.sh" >&2; exit 1; }
    # shellcheck disable=SC2086
    brew install $missing
  else
    echo "Start menu apps not installed:$missing"
    echo "  install them with: brew install$missing   (or: sh install/install-mac.sh --apps)"
  fi
fi

case ":$PATH:" in
  *":$bin:"*) ;;
  *) echo "note: $bin is not on your PATH; add it, or run $bin/desk" ;;
esac
echo "installed: $("$bin/desk" version) at $bin/desk"
