#!/bin/sh
# tui-desk installer: desk, the apps its Start menu opens, and on Linux the `desk` SSH login.
#
#   curl -fsSL https://github.com/gak4u/tui-desk/releases/latest/download/install.sh | sh
#
# Options (after `sh -s --` when piping):
#   --no-apps     only desk itself; skip the Start menu apps (yazi, micro, btop, mc, a browser)
#   --no-login    Linux: skip the `desk` account whose SSH login opens the desktop
#   --uninstall   remove desk again (settings and the desk account are kept)
#
# macOS installs into ~/.local/bin, with the apps from Homebrew. Debian, Ubuntu and Alpine
# install system-wide, using sudo or doas for the steps that need root. The binary comes from
# the GitHub release and is checked against its SHA256SUMS.
#
# Environment: DESK_VERSION (a release tag such as v0.7.0; default the latest),
# DESK_AUTHORIZED_KEYS (the SSH keys for the desk login; default yours), DESK_BINARY (install
# this local binary instead of downloading one), DESK_RELEASE_URL (download from this base URL
# instead of the GitHub release, to try a release before publishing it).
set -eu

repo=gak4u/tui-desk
version=${DESK_VERSION:-latest}
apps=yes login=yes uninstall=no
for a in "$@"; do
  case $a in
    --no-apps) apps=no ;;
    --no-login) login=no ;;
    --uninstall) uninstall=yes ;;
    -h|--help) sed -n '2,20p' "$0" 2>/dev/null || echo "see https://github.com/$repo"; exit 0 ;;
    *) echo "tui-desk: unknown option $a" >&2; exit 2 ;;
  esac
done

say() { printf '\033[1m==>\033[0m %s\n' "$*"; }
fail() { printf 'tui-desk: %s\n' "$*" >&2; exit 1; }
warn() { printf '\033[1;33m==>\033[0m %s\n' "$*" >&2; }
have() { command -v "$1" >/dev/null 2>&1; }

fetch() { # url file
  if have curl; then curl -fsSL -o "$2" "$1"; elif have wget; then wget -q -O "$2" "$1"; else fail "needs curl or wget"; fi
}
sha256() { if have sha256sum; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }

case $(uname -m) in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) fail "unsupported machine $(uname -m)" ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# desk_binary OS: the release binary for this machine in $tmp/desk, checked against SHA256SUMS.
desk_binary() {
  name=desk-$1-$arch
  if [ -n "${DESK_BINARY:-}" ]; then
    cp "$DESK_BINARY" "$tmp/desk"
  else
    if [ -n "${DESK_RELEASE_URL:-}" ]; then base=${DESK_RELEASE_URL%/}
    elif [ "$version" = latest ]; then base=https://github.com/$repo/releases/latest/download
    else base=https://github.com/$repo/releases/download/$version; fi
    say "Downloading desk ($name, $version)"
    fetch "$base/$name" "$tmp/desk"
    fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS"
    want=$(awk -v n="$name" '$2 == n {print $1}' "$tmp/SHA256SUMS")
    [ -n "$want" ] && [ "$want" = "$(sha256 "$tmp/desk")" ] || fail "$name does not match SHA256SUMS"
  fi
  chmod 0755 "$tmp/desk"
}

# The Start menu: one app per line, "Name|command|icon" (icon optional). Apps that are not
# installed are hidden, so one list fits every system.
write_apps() { # file mac|linux
  {
    echo "# Start menu: one app per line, \"Name|command|icon\" (icon optional; an empty command opens your shell)."
    echo "# Apps whose program is not installed are not shown. Right-click any program to pin it here."
    echo "Files|yazi"
    if [ "$2" = mac ]; then echo "Web Browser|cha https://duckduckgo.com/lite"; else echo "Web Browser|/usr/local/bin/desk-web"; fi
    echo "Terminal|"
    echo "Text Editor|micro"
    if [ "$2" = mac ]; then echo "Text Editor (Vim)|vim"; fi
    echo "System Monitor|btop"
    if [ "$2" = mac ]; then echo "System Monitor (htop)|htop"; fi
    echo "Commander|mc"
  } > "$1"
}

# ---------------------------------------------------------------- macOS
install_mac() {
  bin=$HOME/.local/bin
  conf=${XDG_CONFIG_HOME:-$HOME/.config}/desk
  if [ "$uninstall" = yes ]; then
    rm -f "$bin/desk"
    say "Removed $bin/desk. Your settings are in $conf (rm -rf it to remove them too)."
    return
  fi
  desk_binary darwin
  mkdir -p "$bin" "$conf"
  mv "$tmp/desk" "$bin/desk"
  [ -e "$conf/apps" ] || write_apps "$conf/apps" mac
  if [ "$apps" = yes ]; then
    if have brew; then
      missing=""
      for p in yazi:yazi micro:micro btop:btop mc:mc cha:chawan; do
        if ! have "${p%%:*}"; then missing="$missing ${p#*:}"; fi
      done
      if [ -n "$missing" ]; then
        say "Installing the Start menu apps with Homebrew:$missing"
        # shellcheck disable=SC2086
        brew install $missing </dev/null
      fi
    else
      say "Homebrew is not installed, so the Start menu apps were skipped (https://brew.sh, then run this again)."
    fi
  fi
  say "Installed $("$bin/desk" version) in $bin/desk"
  case ":$PATH:" in *":$bin:"*) ;; *) say "Add $bin to your PATH, or run $bin/desk" ;; esac
  say "Run desk in your terminal. Ghostty, kitty and WezTerm show its icons as they are; with another terminal, use a Nerd Font or pick Plain icons in Personalize."
}

# ---------------------------------------------------------------- Linux
if [ "$(id -u)" = 0 ]; then
  as_root=""
elif have sudo; then
  as_root="sudo"
elif have doas; then
  as_root="doas"
fi
root() {
  if [ -z "${as_root+set}" ]; then fail "run as root, or install sudo or doas"; fi
  $as_root "$@"
}

sshd_snippet=/etc/ssh/sshd_config.d/50-desk.conf

reload_sshd() {
  if have systemctl && [ -d /run/systemd/system ]; then
    root systemctl try-reload-or-restart ssh 2>/dev/null || root systemctl try-reload-or-restart sshd
  else
    root rc-update add sshd default >/dev/null 2>&1 || true
    if root rc-service sshd status >/dev/null 2>&1; then root rc-service sshd reload >/dev/null; else root rc-service sshd start >/dev/null; fi
  fi
}

# Debian and Ubuntu: what desk needs from the system (SSH, sudo for desk-admin, the time zone
# list) and the Start menu apps. yazi is not packaged before Debian 13 and Ubuntu 25.04; then it
# comes from its v26.9.1 release, checked against GitHub's SHA-256 digests.
packages_debian() {
  say "Installing packages with apt"
  root env DEBIAN_FRONTEND=noninteractive apt-get update -q >/dev/null </dev/null
  root env DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends \
    openssh-server sudo tzdata ca-certificates curl unzip >/dev/null </dev/null
  [ "$apps" = yes ] || return 0
  have_pkgs=""
  for p in micro btop mc w3m file jq ffmpegthumbnailer poppler-utils chafa fd-find ripgrep fzf zoxide 7zip yazi; do
    if [ -n "$(apt-cache policy "$p" 2>/dev/null | awk '/Candidate:/ && $2 != "(none)"')" ]; then have_pkgs="$have_pkgs $p"; fi
  done
  # shellcheck disable=SC2086
  root env DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends $have_pkgs >/dev/null </dev/null
  if ! have fd && have fdfind; then root ln -sf "$(command -v fdfind)" /usr/local/bin/fd; fi # yazi looks for fd
  if ! have yazi; then
    case $arch in
      amd64) y=x86_64 s=9b9c39decccf8cb0ff53a7d637d38f8a79d93bbd0099f4ea9c619ef6bb392f5d ;;
      arm64) y=aarch64 s=dd569daecaae914185f295634109295ccd25c1b42b02eb89a74f651970024f2e ;;
    esac
    say "Installing yazi 26.9.1 from its release"
    if ! fetch "https://github.com/sxyazi/yazi/releases/download/v26.9.1/yazi-$y-unknown-linux-musl.zip" "$tmp/yazi.zip"; then
      warn "could not download yazi, so Files is left out; run this again later to add it"
    elif [ "$(sha256 "$tmp/yazi.zip")" != "$s" ]; then
      warn "the yazi download does not match its checksum, so it was not installed"
    else
      unzip -q "$tmp/yazi.zip" -d "$tmp"
      root install -m 0755 "$tmp/yazi-$y-unknown-linux-musl/yazi" "$tmp/yazi-$y-unknown-linux-musl/ya" /usr/local/bin/
    fi
  fi
}

# Alpine: SSH, doas, what Settings manages (ifupdown-ng and dhcpcd for the network, chrony and
# tzdata for the clock), and the Start menu apps; browsh drives Firefox, chawan is the fallback.
packages_alpine() {
  say "Installing packages with apk"
  root apk add -q openssh-server doas ifupdown-ng dhcpcd chrony tzdata </dev/null
  root rc-update add chronyd default >/dev/null 2>&1 || true
  root rc-service chronyd start >/dev/null 2>&1 || true
  [ "$apps" = yes ] || return 0
  root apk add -q yazi file ffmpegthumbnailer poppler-utils chafa jq fd ripgrep fzf zoxide 7zip \
    micro btop mc firefox font-dejavu font-noto font-noto-emoji chawan </dev/null
  if [ ! -x /usr/local/bin/browsh ]; then
    b=browsh_1.8.2_linux_$arch
    say "Installing browsh 1.8.2 from its release"
    if ! fetch "https://github.com/browsh-org/browsh/releases/download/v1.8.2/$b" "$tmp/browsh" ||
       ! fetch "https://github.com/browsh-org/browsh/releases/download/v1.8.2/browsh_1.8.2_checksums.txt" "$tmp/browsh.sums"; then
      warn "could not download browsh, so Web Browser uses chawan; run this again later to add it"
    elif [ "$(awk -v n="$b" '$2 == n {print $1}' "$tmp/browsh.sums")" != "$(sha256 "$tmp/browsh")" ]; then
      warn "the browsh download does not match its checksum, so it was not installed"
    else
      root install -m 0755 "$tmp/browsh" /usr/local/bin/browsh
    fi
  fi
}

# The web browser wrapper: browsh (real Firefox drawn as text) when it can run, else a text
# browser.
write_desk_web() {
  cat > "$1" <<'EOF'
#!/bin/sh
# Web browser for desk: browsh (Firefox drawn as text) when it can run, else chawan, w3m or lynx.
url=${1:-https://duckduckgo.com/lite}
if command -v browsh >/dev/null && command -v firefox >/dev/null; then
  browsh --firefox.path "$(command -v firefox)" --startup-url "$url" && exit 0
  printf '\nbrowsh exited with an error; falling back to a text browser.\n'; sleep 2
fi
for b in cha w3m lynx; do command -v "$b" >/dev/null && exec "$b" "$url"; done
echo "No web browser is installed (browsh, chawan, w3m or lynx)."; sleep 5
EOF
}

# The desk login: an account whose SSH login runs desk, with your SSH keys.
setup_login() {
  say "Setting up the desk login"
  if ! id desk >/dev/null 2>&1; then
    if have useradd; then
      sh=/bin/sh
      if [ -x /bin/bash ]; then sh=/bin/bash; fi
      root useradd --create-home --shell "$sh" --comment "Desktop (desk)" desk
      root usermod -p '*' desk     # no password, not locked: key login only
    else
      root adduser -D -s /bin/ash -g "Desktop (desk)" desk
      echo 'desk:*' | root chpasswd -e
    fi
  fi
  for d in .ssh Desktop Documents Downloads Pictures Music Videos; do
    root install -d -o desk -g desk /home/desk/$d
  done
  root chmod 0700 /home/desk/.ssh
  # Keys: DESK_AUTHORIZED_KEYS, else those of the account that ran this (through sudo too),
  # else root's. Keys tied to a forced command (cloud images give root those) are left out.
  if ! root test -s /home/desk/.ssh/authorized_keys; then
    user_home=$(getent passwd "${SUDO_USER:-${DOAS_USER:-$(id -un)}}" 2>/dev/null | cut -d: -f6)
    keys=""
    for k in "${DESK_AUTHORIZED_KEYS:-}" "$user_home/.ssh/authorized_keys" /root/.ssh/authorized_keys; do
      if [ -n "$k" ] && root test -s "$k"; then keys=$k; break; fi
    done
    if [ -n "$keys" ] && root grep -v 'command="' "$keys" > "$tmp/keys" && [ -s "$tmp/keys" ]; then
      root install -m 0600 -o desk -g desk "$tmp/keys" /home/desk/.ssh/authorized_keys
    else
      say "No SSH keys found for the desk login: add yours to /home/desk/.ssh/authorized_keys"
    fi
  fi
  # SSH: the desk login runs desk with a UTF-8 locale and truecolor (SSH passes neither, and
  # ForceCommand skips the profile). "Match all" keeps the rest of sshd_config global.
  root install -d -m 0755 /etc/ssh/sshd_config.d
  if ! root grep -q '^Include /etc/ssh/sshd_config.d/' /etc/ssh/sshd_config 2>/dev/null; then
    root sed -i '1i Include /etc/ssh/sshd_config.d/*.conf' /etc/ssh/sshd_config
  fi
  cat > "$tmp/sshd" <<'EOF'
# desk: this account's SSH login opens the desktop instead of a shell (tui-desk install.sh).
Match User desk
    ForceCommand /usr/bin/env LANG=C.UTF-8 LC_ALL=C.UTF-8 EDITOR=micro VISUAL=micro COLORTERM=truecolor /usr/local/bin/desk
    AllowTcpForwarding no
    X11Forwarding no
    PermitTunnel no
Match all
EOF
  if [ -f "$sshd_snippet" ]; then cp "$sshd_snippet" "$tmp/sshd.old"; fi
  root install -m 0644 "$tmp/sshd" "$sshd_snippet"
  if ! root sshd -t; then
    if [ -f "$tmp/sshd.old" ]; then root install -m 0644 "$tmp/sshd.old" "$sshd_snippet"; else root rm -f "$sshd_snippet"; fi
    fail "sshd rejected the desk settings; put the old ones back"
  fi
  reload_sshd
}

install_linux() {
  # shellcheck source=/dev/null
  [ -r /etc/os-release ] && . /etc/os-release
  case " ${ID:-} ${ID_LIKE:-} " in
    *" alpine "*) distro=alpine ;;
    *" debian "*|*" ubuntu "*) distro=debian ;;
    *) distro=other ;;
  esac

  if [ "$uninstall" = yes ]; then
    root rm -f "$sshd_snippet" /etc/sudoers.d/desk /etc/doas.d/desk.conf
    if root sshd -t 2>/dev/null; then reload_sshd; fi
    root pkill -u desk 2>/dev/null || true
    root rm -f /usr/local/bin/desk /usr/local/bin/desk-web /usr/local/libexec/desk-admin
    root rm -rf /etc/desk
    say "desk removed. The desk account is kept (userdel -r desk, or deluser --remove-home desk, removes it)."
    return
  fi

  desk_binary linux
  case $distro in
    debian) packages_debian ;;
    alpine) packages_alpine ;;
    *) say "Not Debian, Ubuntu or Alpine: installing desk only; install the Start menu apps (yazi, micro, btop, mc) yourself." ;;
  esac

  say "Installing desk"
  root install -d -m 0755 /etc/desk /usr/local/bin /usr/local/libexec
  root install -m 0755 "$tmp/desk" /usr/local/bin/desk
  # desk-admin: the same binary under another name, which only does the jobs Settings needs as
  # root (network, time zone, time sync, the clock). The desk account may run it, nothing else.
  root install -m 0755 "$tmp/desk" /usr/local/libexec/desk-admin
  write_apps "$tmp/apps" linux
  root install -m 0644 "$tmp/apps" /etc/desk/apps
  write_desk_web "$tmp/desk-web"
  root install -m 0755 "$tmp/desk-web" /usr/local/bin/desk-web
  if have doas || [ "$distro" = alpine ]; then
    root install -d -m 0755 /etc/doas.d
    echo "permit nopass desk as root cmd /usr/local/libexec/desk-admin" > "$tmp/doas"
    root install -m 0600 "$tmp/doas" /etc/doas.d/desk.conf
  fi
  if have sudo && [ -d /etc/sudoers.d ]; then
    echo "desk ALL=(root) NOPASSWD: /usr/local/libexec/desk-admin" > "$tmp/sudoers"
    root visudo -cf "$tmp/sudoers" >/dev/null || fail "visudo rejected the desk rule"
    root install -m 0440 "$tmp/sudoers" /etc/sudoers.d/desk
  fi

  if [ "$login" = yes ]; then setup_login; fi
  say "Installed $(/usr/local/bin/desk version)"
  if [ "$login" = yes ]; then
    say "Log in from another computer: ssh desk@$(hostname)   (or run desk here, in any terminal)"
  else
    say "Run desk in a terminal"
  fi
}

case $(uname -s) in
  Darwin) install_mac ;;
  Linux) install_linux ;;
  *) fail "unsupported system $(uname -s) (macOS and Linux are)" ;;
esac
