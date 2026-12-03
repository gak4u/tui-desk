#!/bin/sh
# Sets up desk on Alpine Linux: the Start menu apps, desk and desk-admin, and the `desk`
# account, whose SSH login opens the desktop. Idempotent. Run as root in a clone of the
# repository:
#
#   doas sh install/install-alpine.sh               # then: ssh desk@this-machine
#   doas sh install/install-alpine.sh --uninstall   # remove it again
#
# desk comes from dist/ when you built it (./build.sh), else from the latest GitHub release,
# checked against its SHA256SUMS. The desk account accepts the SSH keys in root's
# authorized_keys, or in the file named by DESK_AUTHORIZED_KEYS. It may run desk-admin as root
# through doas (network, time zone, automatic time, the clock) and nothing else.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
repo=gak4u/tui-desk
[ "$(id -u)" = 0 ] || { echo "run as root" >&2; exit 1; }
[ -f /etc/alpine-release ] || { echo "this is for Alpine (install-debian.sh is for Debian and Ubuntu)" >&2; exit 1; }

sshd_snippet=/etc/ssh/sshd_config.d/50-desk.conf

if [ "${1:-}" = --uninstall ]; then
  rm -f "$sshd_snippet" /etc/doas.d/desk.conf
  sshd -t && rc-service sshd reload >/dev/null
  pkill -u desk 2>/dev/null || true
  rm -f /usr/local/bin/desk /usr/local/bin/desk-web /usr/local/libexec/desk-admin
  rm -rf /etc/desk
  echo "desk removed. The desk account and its files are kept: deluser --remove-home desk removes them."
  exit 0
fi

case $(uname -m) in
  x86_64) arch=amd64 browsh=browsh_1.8.2_linux_amd64 ;;
  aarch64) arch=arm64 browsh=browsh_1.8.2_linux_arm64 ;;
  *) echo "unsupported machine $(uname -m)" >&2; exit 1 ;;
esac

# What desk needs from the system: SSH logins, doas for desk-admin, and what Settings manages
# (ifupdown-ng and dhcpcd for the network, chrony and tzdata for the clock).
apk add -q openssh-server doas ifupdown-ng dhcpcd chrony tzdata

# The Start menu apps: Files (yazi, with its preview helpers), Text Editor (micro), System
# Monitor (btop), Commander (mc), and the web browser: browsh drives Firefox (the fonts are for
# its pages), chawan is the fallback.
apk add -q yazi file ffmpegthumbnailer poppler-utils chafa jq fd ripgrep fzf zoxide 7zip \
  micro btop mc \
  firefox font-dejavu font-noto font-noto-emoji chawan

# browsh 1.8.2, the last release with a Linux binary, checked against its published checksums.
if [ ! -x /usr/local/bin/browsh ]; then
  d=$(mktemp -d)
  b=https://github.com/browsh-org/browsh/releases/download/v1.8.2
  wget -q -O "$d/$browsh" "$b/$browsh"
  wget -q -O "$d/sums" "$b/browsh_1.8.2_checksums.txt"
  (cd "$d" && grep " $browsh\$" sums | sha256sum -c - >/dev/null)
  install -m 0755 "$d/$browsh" /usr/local/bin/browsh
  rm -rf "$d"
fi

# desk, its Start menu, the web browser wrapper, and desk-admin (the same binary under another
# name, which only does the jobs Settings needs as root).
bin=$(mktemp -d)
if [ -x "$root/dist/desk-linux-$arch" ]; then
  cp "$root/dist/desk-linux-$arch" "$bin/"
else
  base=https://github.com/$repo/releases/latest/download
  wget -q -O "$bin/desk-linux-$arch" "$base/desk-linux-$arch"
  wget -q -O "$bin/SHA256SUMS" "$base/SHA256SUMS"
  (cd "$bin" && grep " desk-linux-$arch\$" SHA256SUMS | sha256sum -c - >/dev/null)
fi
install -m 0755 "$bin/desk-linux-$arch" /usr/local/bin/desk
install -d -m 0755 /etc/desk /usr/local/libexec /etc/doas.d
install -m 0644 "$here/apps" /etc/desk/apps
install -m 0755 "$here/desk-web" /usr/local/bin/desk-web
install -m 0755 "$bin/desk-linux-$arch" /usr/local/libexec/desk-admin
rm -rf "$bin"
install -m 0600 /dev/null /etc/doas.d/desk.conf
echo "permit nopass desk as root cmd /usr/local/libexec/desk-admin" > /etc/doas.d/desk.conf

# The desk account: key login only (no password), desk instead of a shell. BusyBox marks new
# accounts '!' (locked), which OpenSSH without PAM refuses even for keys, so set '*' instead.
if ! id desk >/dev/null 2>&1; then
  adduser -D -s /bin/ash -g "Desktop (desk)" desk
  echo 'desk:*' | chpasswd -e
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
install -d -m 0755 /etc/ssh/sshd_config.d
grep -q '^Include /etc/ssh/sshd_config.d/' /etc/ssh/sshd_config ||
  sed -i '1i Include /etc/ssh/sshd_config.d/*.conf' /etc/ssh/sshd_config
new=$(mktemp)
cat > "$new" <<'EOF'
# desk: this account's SSH login opens the desktop instead of a shell (tui-desk install/install-alpine.sh).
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
rc-update add sshd default >/dev/null 2>&1 || true
rc-update add chronyd default >/dev/null 2>&1 || true
rc-service chronyd start >/dev/null 2>&1 || true
rc-service sshd status >/dev/null 2>&1 && rc-service sshd reload >/dev/null || rc-service sshd start >/dev/null

echo "desk $(/usr/local/bin/desk version | cut -d' ' -f2) installed. Log in: ssh desk@$(hostname)"
