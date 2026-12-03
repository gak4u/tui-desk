#!/bin/sh
# Sets up desk on a Debian or Ubuntu machine: the Start menu apps, desk and desk-admin, and the
# `desk` account, whose SSH login opens the desktop. Idempotent. Run as root in a clone of the
# repository:
#
#   sudo sh install/install-debian.sh               # then: ssh desk@this-machine
#   sudo sh install/install-debian.sh --uninstall   # remove it again
#
# desk comes from dist/ when you built it (./build.sh), else from the latest GitHub release,
# checked against its SHA256SUMS. The desk account accepts the SSH keys in root's
# authorized_keys, or in the file named by DESK_AUTHORIZED_KEYS. It may run desk-admin as root
# through sudo (time zone, automatic time, the clock, and NetworkManager's nmtui) and nothing else.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
repo=gak4u/tui-desk
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
. /etc/os-release
case " $ID $ID_LIKE " in
  *" debian "*|*" ubuntu "*) ;;
  *) echo "this is for Debian and Ubuntu (install.sh is for Alpine)" >&2; exit 1 ;;
esac

sshd_snippet=/etc/ssh/sshd_config.d/50-desk.conf
reload_sshd() { systemctl try-reload-or-restart ssh 2>/dev/null || systemctl try-reload-or-restart sshd; }

if [ "${1:-}" = --uninstall ]; then
  rm -f "$sshd_snippet" /etc/sudoers.d/desk
  sshd -t && reload_sshd
  pkill -u desk 2>/dev/null || true
  rm -f /usr/local/bin/desk /usr/local/bin/desk-web /usr/local/libexec/desk-admin
  rm -rf /etc/desk
  echo "desk removed. The desk account and its files are kept: userdel -r desk removes them."
  exit 0
fi

# yazi is not packaged before Debian 13 and Ubuntu 25.04; then it comes from its release,
# pinned and checked against the SHA-256 digests GitHub publishes for v26.9.1.
yazi_version=26.9.1
case $(uname -m) in
  x86_64) arch=amd64 yarch=x86_64 ysum=9b9c39decccf8cb0ff53a7d637d38f8a79d93bbd0099f4ea9c619ef6bb392f5d ;;
  aarch64) arch=arm64 yarch=aarch64 ysum=dd569daecaae914185f295634109295ccd25c1b42b02eb89a74f651970024f2e ;;
  *) echo "unsupported machine $(uname -m)" >&2; exit 1 ;;
esac

export DEBIAN_FRONTEND=noninteractive
apt-get update -q

# What desk needs from the system: SSH logins, sudo for desk-admin, the time zone list, and
# curl and unzip to fetch yazi. NetworkManager and systemd (timedatectl) come with the system.
apt-get install -y -q --no-install-recommends openssh-server sudo tzdata ca-certificates curl unzip

# The Start menu apps: Files (yazi, with its preview helpers), Web Browser (w3m; browsh and
# chawan are not packaged), Text Editor (micro), System Monitor (btop), Commander (mc). Helpers
# a release does not have are skipped.
want="micro btop mc w3m file jq ffmpegthumbnailer poppler-utils chafa fd-find ripgrep fzf zoxide 7zip"
have=""
for p in $want; do
  [ -n "$(apt-cache policy "$p" 2>/dev/null | awk '/Candidate:/ && $2 != "(none)"')" ] && have="$have $p"
done
# shellcheck disable=SC2086
apt-get install -y -q --no-install-recommends $have
# Debian names fd's command fdfind; yazi looks for fd.
if ! command -v fd >/dev/null && command -v fdfind >/dev/null; then ln -sf "$(command -v fdfind)" /usr/local/bin/fd; fi

if [ -n "$(apt-cache policy yazi 2>/dev/null | awk '/Candidate:/ && $2 != "(none)"')" ]; then
  apt-get install -y -q --no-install-recommends yazi
elif ! /usr/local/bin/yazi --version 2>/dev/null | grep -q " $yazi_version"; then
  d=$(mktemp -d)
  curl -fsSL -o "$d/yazi.zip" "https://github.com/sxyazi/yazi/releases/download/v$yazi_version/yazi-$yarch-unknown-linux-musl.zip"
  echo "$ysum  $d/yazi.zip" | sha256sum -c - >/dev/null
  unzip -q "$d/yazi.zip" -d "$d"
  install -m 0755 "$d/yazi-$yarch-unknown-linux-musl/yazi" "$d/yazi-$yarch-unknown-linux-musl/ya" /usr/local/bin/
  rm -rf "$d"
fi

# desk, its Start menu, the web browser wrapper, and desk-admin (the same binary under another
# name, which only does the jobs Settings needs as root).
bin=$(mktemp -d)
if [ -x "$root/dist/desk-linux-$arch" ]; then
  cp "$root/dist/desk-linux-$arch" "$bin/"
else
  base=https://github.com/$repo/releases/latest/download
  curl -fsSL -o "$bin/desk-linux-$arch" "$base/desk-linux-$arch"
  curl -fsSL -o "$bin/SHA256SUMS" "$base/SHA256SUMS"
  (cd "$bin" && grep " desk-linux-$arch\$" SHA256SUMS | sha256sum -c - >/dev/null)
fi
install -m 0755 "$bin/desk-linux-$arch" /usr/local/bin/desk
install -d -m 0755 /etc/desk /usr/local/libexec
install -m 0644 "$here/apps" /etc/desk/apps
install -m 0755 "$here/desk-web" /usr/local/bin/desk-web
install -m 0755 "$bin/desk-linux-$arch" /usr/local/libexec/desk-admin
rm -rf "$bin"
rule=$(mktemp)
echo "desk ALL=(root) NOPASSWD: /usr/local/libexec/desk-admin" > "$rule"
visudo -cf "$rule" >/dev/null
install -m 0440 "$rule" /etc/sudoers.d/desk
rm -f "$rule"

# The desk account: key login only (no password), desk instead of a shell.
if ! id desk >/dev/null 2>&1; then
  useradd --create-home --shell /bin/bash --comment "Desktop (desk)" desk
  usermod -p '*' desk
fi
keys=${DESK_AUTHORIZED_KEYS:-/root/.ssh/authorized_keys}
install -d -m 0700 -o desk -g desk /home/desk/.ssh
if [ ! -s /home/desk/.ssh/authorized_keys ]; then
  # Keys tied to a forced command (as cloud images give root) would not open the desktop.
  if ! grep -v 'command="' "$keys" 2>/dev/null | grep -q .; then
    echo "no usable SSH keys in $keys: set DESK_AUTHORIZED_KEYS to a file with your public key" >&2
    exit 1
  fi
  grep -v 'command="' "$keys" > /home/desk/.ssh/authorized_keys
  chown desk:desk /home/desk/.ssh/authorized_keys
  chmod 0600 /home/desk/.ssh/authorized_keys
fi
for d in Desktop Documents Downloads Pictures Music Videos; do
  install -d -o desk -g desk "/home/desk/$d"
done

# SSH: the desk login runs desk. It needs a UTF-8 locale (btop refuses to start without one)
# and truecolor (SSH does not pass COLORTERM); ForceCommand skips the profile, so set them here.
# "Match all" at the end keeps the rest of sshd_config global, whatever order files load in.
new=$(mktemp)
cat > "$new" <<'EOF'
# desk: this account's SSH login opens the desktop instead of a shell (tui-desk install/install-debian.sh).
Match User desk
    ForceCommand /usr/bin/env LANG=C.UTF-8 LC_ALL=C.UTF-8 EDITOR=micro VISUAL=micro COLORTERM=truecolor /usr/local/bin/desk
    AllowTcpForwarding no
    X11Forwarding no
    PermitTunnel no
Match all
EOF
old=$(mktemp)
[ -f "$sshd_snippet" ] && cp "$sshd_snippet" "$old"
install -m 0644 "$new" "$sshd_snippet"
if ! sshd -t; then
  echo "sshd rejected the new settings; putting the old ones back" >&2
  if [ -s "$old" ]; then install -m 0644 "$old" "$sshd_snippet"; else rm -f "$sshd_snippet"; fi
  rm -f "$new" "$old"
  exit 1
fi
rm -f "$new" "$old"
reload_sshd

echo "desk $(/usr/local/bin/desk version | cut -d' ' -f2) installed. Log in: ssh desk@$(hostname)"
