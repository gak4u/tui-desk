#!/bin/sh
# Try desk in a local Alpine Linux VM on an Apple Silicon Mac (QEMU with Hypervisor.framework).
# The VM's SSH is forwarded to localhost:2222; your SSH public key is put on its accounts.
#
#   vm/run-mac.sh create    # first time: disk, boot, install desk (a few minutes)
#   ssh -p 2222 desk@localhost
#   vm/run-mac.sh start | stop | status | console
#
# Needs: brew install qemu. The VM lives in ~/VMs/tui-desk (TUI_DESK_DIR); delete that folder
# to start over. TUI_DESK_PORT changes the port, TUI_DESK_MEM the memory in MB (default 3072),
# TUI_DESK_KEY the public key file (default: the first of ~/.ssh/id_ed25519.pub, id_ecdsa.pub,
# id_rsa.pub). The memory balloon hands memory the VM is not using back to macOS.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
root=$(dirname "$here")
vm=${TUI_DESK_DIR:-$HOME/VMs/tui-desk}
img=alpine-3.24.4-aarch64-cloudinit-r0
url=https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/cloud
port=${TUI_DESK_PORT:-2222}
# The VM's host key lives in its own known_hosts, so a recreated VM (a new key) is not refused.
ssh_opts="-p $port -o UserKnownHostsFile=$vm/known_hosts -o StrictHostKeyChecking=accept-new -o BatchMode=yes -o ConnectTimeout=5"
ssh_admin="ssh $ssh_opts admin@127.0.0.1"

running() { [ -f "$vm/qemu.pid" ] && kill -0 "$(cat "$vm/qemu.pid")" 2>/dev/null; }

start() {
  if running; then echo "already running (pid $(cat "$vm/qemu.pid"))"; return; fi
  qemu-system-aarch64 \
    -name tui-desk -machine virt,highmem=on -accel hvf -cpu host -smp 4 -m "${TUI_DESK_MEM:-3072}" \
    -bios "$(brew --prefix qemu)/share/qemu/edk2-aarch64-code.fd" \
    -drive if=virtio,format=qcow2,file="$vm/disk.qcow2" \
    -drive if=virtio,format=raw,readonly=on,file="$vm/seed.iso" \
    -netdev user,id=net0,hostfwd=tcp:127.0.0.1:"$port"-:22 -device virtio-net-pci,netdev=net0 \
    -device virtio-rng-pci \
    -device virtio-balloon-pci,free-page-reporting=on \
    -display none -serial file:"$vm/console.log" \
    -monitor unix:"$vm/monitor.sock",server,nowait \
    -daemonize -pidfile "$vm/qemu.pid"
  echo "started (pid $(cat "$vm/qemu.pid")); ssh on 127.0.0.1:$port"
}

wait_ssh() {
  printf "waiting for ssh"
  for _ in $(seq 1 90); do
    if $ssh_admin true 2>/dev/null; then echo " ok"; return 0; fi
    printf "."; sleep 4
  done
  echo " timed out (see $vm/console.log)"; return 1
}

pubkey() {
  for k in "${TUI_DESK_KEY:-}" "$HOME/.ssh/id_ed25519.pub" "$HOME/.ssh/id_ecdsa.pub" "$HOME/.ssh/id_rsa.pub"; do
    if [ -n "$k" ] && [ -f "$k" ]; then cat "$k"; return; fi
  done
  echo "no SSH public key found: set TUI_DESK_KEY to your .pub file" >&2
  exit 1
}

case ${1:-status} in
  create)
    [ "$(uname -s)" = Darwin ] && [ "$(uname -m)" = arm64 ] || { echo "this script is for Apple Silicon Macs"; exit 1; }
    command -v qemu-system-aarch64 >/dev/null || { echo "install QEMU first: brew install qemu"; exit 1; }
    [ -e "$vm/disk.qcow2" ] && { echo "$vm/disk.qcow2 exists; delete $vm to recreate"; exit 1; }
    key=$(pubkey)
    mkdir -p "$vm/base" "$vm/seed"
    if [ ! -f "$vm/base/$img.qcow2" ]; then
      curl -fsS -o "$vm/base/$img.yaml" "$url/$img.yaml"
      curl -fsS -o "$vm/base/$img.qcow2" "$url/$img.qcow2"
    fi
    want=$(awk '/^  qcow2:/{f=1} f&&/sha512:/{print $2; exit}' "$vm/base/$img.yaml")
    echo "$want  $vm/base/$img.qcow2" | shasum -a 512 -c - >/dev/null
    # An admin account with your key and doas; install-alpine.sh adds the desk account.
    cat > "$vm/seed/user-data" <<EOF
#cloud-config
hostname: tui-desk
ssh_pwauth: false
disable_root: true
users:
  - name: admin
    gecos: Admin
    groups: [wheel]
    shell: /bin/ash
    ssh_authorized_keys: ["$key"]
package_update: true
packages: [openssh-server, doas, bash, less, htop, vim]
write_files:
  - path: /etc/doas.d/admin.conf
    permissions: "0600"
    content: |
      permit nopass admin
runcmd:
  # BusyBox marks new accounts '!' (locked), which OpenSSH without PAM refuses even for keys.
  - echo 'admin:*' | chpasswd -e
  - rc-update add sshd default
  - rc-service sshd restart
EOF
    printf 'instance-id: tui-desk-1\nlocal-hostname: tui-desk\n' > "$vm/seed/meta-data"
    rm -f "$vm/seed.iso"
    hdiutil makehybrid -quiet -o "$vm/seed.iso" -iso -joliet \
      -iso-volume-name cidata -joliet-volume-name cidata "$vm/seed"
    qemu-img create -q -f qcow2 -F qcow2 -b "$vm/base/$img.qcow2" "$vm/disk.qcow2" 12G
    start
    wait_ssh
    printf "waiting for cloud-init"
    until $ssh_admin 'cloud-init status 2>/dev/null' 2>/dev/null | grep -qE "done|error"; do printf "."; sleep 5; done; echo
    # Install desk with install.sh from this checkout: with a local build if there is one,
    # else from the latest release. It runs as admin and uses doas for the system parts.
    $ssh_admin 'rm -rf /tmp/tui-desk && mkdir -p /tmp/tui-desk'
    scp -q -P "$port" -o UserKnownHostsFile="$vm/known_hosts" -o BatchMode=yes "$root/install.sh" admin@127.0.0.1:/tmp/tui-desk/
    binary=""
    if [ -f "$root/dist/desk-linux-arm64" ]; then
      scp -q -P "$port" -o UserKnownHostsFile="$vm/known_hosts" -o BatchMode=yes "$root/dist/desk-linux-arm64" admin@127.0.0.1:/tmp/tui-desk/
      binary="DESK_BINARY=/tmp/tui-desk/desk-linux-arm64"
    fi
    $ssh_admin "env $binary ${TUI_DESK_INSTALL_ENV:-} sh /tmp/tui-desk/install.sh"
    echo "ready: ssh -p $port desk@localhost"
    echo "(if ssh says the host key changed, this is a new VM: ssh-keygen -R '[localhost]:$port')"
    ;;
  start)   start; wait_ssh ;;
  stop)
    if running; then
      $ssh_admin 'doas poweroff' 2>/dev/null || true
      for _ in $(seq 1 30); do running || break; sleep 1; done
      running && kill "$(cat "$vm/qemu.pid")"
      echo stopped
    else echo "not running"; fi
    ;;
  status)  if running; then echo "running (pid $(cat "$vm/qemu.pid")), ssh on 127.0.0.1:$port"; else echo "stopped"; fi ;;
  console) tail -f "$vm/console.log" ;;
  *) echo "usage: $0 create|start|stop|status|console"; exit 2 ;;
esac
