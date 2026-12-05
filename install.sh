#!/usr/bin/env bash
# LightWarp installer: downloads the latest release, creates a system user,
# writes /etc/lightwarp/config.yaml and installs a systemd service.
#
#   curl -fsSL https://raw.githubusercontent.com/iprodev/LightWarp/main/install.sh | sudo bash
#   sudo bash install.sh --count 12 --listen 0.0.0.0 --user me --pass secret
#   sudo bash install.sh --count 12 --listen 0.0.0.0   (a password is generated)
#   sudo bash install.sh --app       (manage this server from the LightWarp app)
#   sudo bash install.sh --uninstall [--purge]
set -euo pipefail

REPO="iprodev/LightWarp"
BIN="/usr/local/bin/lightwarp"
CONF_DIR="/etc/lightwarp"
DATA_DIR="/var/lib/lightwarp"
UNIT="/etc/systemd/system/lightwarp.service"
SYSCTL_CONF="/etc/sysctl.d/60-lightwarp.conf"
UDP_BUFFER_LIMIT=4194304

COUNT=4
LISTEN="127.0.0.1"
SOCKS_BASE=40001
AUTH_USER=""
AUTH_PASS=""
OPEN=0
GENERATED=0
VERSION="latest"
LOCAL_BIN=""
UNINSTALL=0
PURGE=0
TUNE_SYSCTL=1
APP=0
APP_PORT=9090

c_green=$'\033[32m'; c_yellow=$'\033[33m'; c_red=$'\033[31m'; c_off=$'\033[0m'
info() { echo "${c_green}==>${c_off} $*"; }
warn() { echo "${c_yellow}warning:${c_off} $*" >&2; }
die()  { echo "${c_red}error:${c_off} $*" >&2; exit 1; }

usage() {
  cat <<EOF
Usage: install.sh [options]
  --count N          number of WARP tunnels (default ${COUNT})
  --listen IP        proxy listen address (default ${LISTEN}; 0.0.0.0 exposes them)
  --port N           first per-tunnel SOCKS5 port (default ${SOCKS_BASE}); pool SOCKS5 = N-1
  --user U --pass P  require proxy authentication (with a non-local --listen and no
                     --user/--pass, a random password is generated and printed)
  --open             no password even on a non-local --listen (allow_open_proxy;
                     only behind a firewall that protects the ports)
  --version vX.Y.Z   install a specific release (default: latest)
  --binary PATH      install a local binary instead of downloading
  --no-sysctl        do not raise the kernel's UDP buffer limits (net.core.rmem_max
                     and wmem_max; small buffers drop bursts and slow transfers)
  --app              let the LightWarp app manage this server over the Internet:
                     the API listens on 0.0.0.0:${APP_PORT} with TLS and a token, and the
                     installer prints the link to paste into the app
  --app-port N       API port for --app (default ${APP_PORT})
  --uninstall        remove the service and binary (keeps ${DATA_DIR})
  --purge            with --uninstall: also delete config and accounts
  -y, --yes          accepted for compatibility (the installer never prompts)
EOF
}

while [ $# -gt 0 ]; do
  case "$1" in
    --count) COUNT="$2"; shift 2 ;;
    --listen) LISTEN="$2"; shift 2 ;;
    --port|--start-port) SOCKS_BASE="$2"; shift 2 ;;
    --user) AUTH_USER="$2"; shift 2 ;;
    --pass) AUTH_PASS="$2"; shift 2 ;;
    --open) OPEN=1; shift ;;
    --version) VERSION="$2"; shift 2 ;;
    --binary) LOCAL_BIN="$2"; shift 2 ;;
    --no-sysctl) TUNE_SYSCTL=0; shift ;;
    --app) APP=1; shift ;;
    --app-port) APP_PORT="$2"; APP=1; shift 2 ;;
    --uninstall) UNINSTALL=1; shift ;;
    --purge) PURGE=1; shift ;;
    -y|--yes) shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage; die "unknown option $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "run as root (sudo)"
HAVE_SYSTEMD=0
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then HAVE_SYSTEMD=1; fi

if [ "$UNINSTALL" -eq 1 ]; then
  if [ "$HAVE_SYSTEMD" -eq 1 ] && [ -f "$UNIT" ]; then
    systemctl disable --now lightwarp.service || true
    rm -f "$UNIT"; systemctl daemon-reload
  fi
  rm -f "$BIN" "$SYSCTL_CONF"
  if [ "$PURGE" -eq 1 ]; then
    rm -rf "$CONF_DIR" "$DATA_DIR"
    userdel lightwarp 2>/dev/null || true
    info "LightWarp, its config and accounts were removed"
  else
    info "LightWarp removed (config in ${CONF_DIR} and accounts in ${DATA_DIR} kept; use --purge to delete)"
  fi
  exit 0
fi

[[ "$COUNT" =~ ^[0-9]+$ ]] && [ "$COUNT" -ge 1 ] || die "--count must be a positive number"
[[ "$SOCKS_BASE" =~ ^[0-9]+$ ]] && [ "$SOCKS_BASE" -gt 1 ] || die "--port must be a number"
for v in "$AUTH_USER" "$AUTH_PASS"; do
  [[ "$v" =~ ^[A-Za-z0-9._~!@%^*+=:,-]*$ ]] || die "--user/--pass may only use letters, digits and ._~!@%^*+=:,-"
done
is_local() { case "$1" in 127.*|::1|localhost) return 0 ;; *) return 1 ;; esac; }
if ! is_local "$LISTEN" && [ -z "$AUTH_USER$AUTH_PASS" ] && [ "$OPEN" -eq 0 ]; then
  AUTH_USER="lightwarp"
  AUTH_PASS="$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 20 || true)"
  [ ${#AUTH_PASS} -eq 20 ] || die "could not generate a password; pass --user and --pass"
  GENERATED=1
fi

detect_asset() {
  local os arch
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    i386|i686) arch=386 ;;
    aarch64|arm64) arch=arm64 ;;
    armv7*|armv8l) arch=armv7 ;;
    armv6*) arch=armv6 ;;
    mips) arch=mips-softfloat ;;
    mipsel|mipsle) arch=mipsle-softfloat ;;
    mips64) arch=mips64 ;;
    mips64el|mips64le) arch=mips64le ;;
    riscv64) arch=riscv64 ;;
    loongarch64) arch=loong64 ;;
    *) die "unsupported architecture: $arch" ;;
  esac
  [ "$os" = linux ] || die "this installer supports Linux; download a binary from https://github.com/${REPO}/releases"
  echo "lightwarp-${os}-${arch}"
}

fetch() { # url dest
  if command -v curl >/dev/null 2>&1; then curl -fsSL --retry 3 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then wget -qO "$2" "$1"
  else die "curl or wget is required"; fi
}

TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
if [ -n "$LOCAL_BIN" ]; then
  cp "$LOCAL_BIN" "$TMP/lightwarp"
else
  ASSET="$(detect_asset)"
  if [ "$VERSION" = latest ]; then BASE="https://github.com/${REPO}/releases/latest/download"
  else BASE="https://github.com/${REPO}/releases/download/${VERSION}"; fi
  info "downloading ${ASSET} (${VERSION})"
  fetch "${BASE}/${ASSET}" "$TMP/lightwarp" || die "download failed; is there a release for ${ASSET}? See https://github.com/${REPO}/releases"
  if fetch "${BASE}/sha256sums.txt" "$TMP/sha256sums.txt" 2>/dev/null && command -v sha256sum >/dev/null 2>&1; then
    want="$(grep " ${ASSET}\$" "$TMP/sha256sums.txt" | awk '{print $1}')"
    got="$(sha256sum "$TMP/lightwarp" | awk '{print $1}')"
    [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for ${ASSET}"
    info "checksum ok"
  else
    warn "could not verify the checksum"
  fi
fi
chmod 0755 "$TMP/lightwarp"
if [ -f "$CONF_DIR/config.yaml" ]; then
  # Check the existing config with the new binary before replacing the old
  # one: since v0.3.0 an exposed proxy without a password does not start.
  if ! check_out="$("$TMP/lightwarp" config check -c "$CONF_DIR/config.yaml" 2>&1)"; then
    echo "$check_out" >&2
    die "the new version would not start with ${CONF_DIR}/config.yaml (nothing was changed).
Set auth.username/auth.password there, or allow_open_proxy: true if a firewall protects the ports, then run the installer again."
  fi
fi
install -m 0755 "$TMP/lightwarp" "$BIN"
info "installed $("$BIN" version) to ${BIN}"

if ! id lightwarp >/dev/null 2>&1; then
  useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin lightwarp 2>/dev/null \
    || useradd -r -d "$DATA_DIR" -s /sbin/nologin lightwarp
fi
install -d -m 0750 -o lightwarp -g lightwarp "$DATA_DIR"
# The service may rewrite its config (settings changed in the app), so the
# directory and the file are writable for the lightwarp group.
install -d -m 0770 -o root -g lightwarp "$CONF_DIR"

if [ -f "$CONF_DIR/config.yaml" ]; then
  info "keeping existing ${CONF_DIR}/config.yaml"
  chgrp lightwarp "$CONF_DIR/config.yaml"; chmod 0660 "$CONF_DIR/config.yaml"
else
  POOL_SOCKS="${LISTEN}:$((SOCKS_BASE - 1))"
  POOL_HTTP="${LISTEN}:$((SOCKS_BASE + 999))"
  "$BIN" config | sed \
    -e "s#^data_dir: .*#data_dir: ${DATA_DIR}#" \
    -e "s#^count: [0-9]*#count: ${COUNT}#" \
    -e "s#^listen: 127.0.0.1 #listen: ${LISTEN} #" \
    -e "s#^socks_base_port: [0-9]*#socks_base_port: ${SOCKS_BASE}#" \
    -e "s#^  socks: 127.0.0.1:40000 #  socks: ${POOL_SOCKS} #" \
    -e "s#^  http: 127.0.0.1:41000 #  http: ${POOL_HTTP} #" \
    -e "s#^  username: \"\"#  username: \"${AUTH_USER}\"#" \
    -e "s#^  password: \"\"#  password: \"${AUTH_PASS}\"#" \
    -e "s#^allow_open_proxy: false#allow_open_proxy: $([ "$OPEN" -eq 1 ] && echo true || echo false)#" \
    > "$CONF_DIR/config.yaml"
  chown root:lightwarp "$CONF_DIR/config.yaml"; chmod 0660 "$CONF_DIR/config.yaml"
  info "wrote ${CONF_DIR}/config.yaml (${COUNT} tunnels, SOCKS5 ${LISTEN}:${SOCKS_BASE}+, pool ${POOL_SOCKS})"
  if [ "$OPEN" -eq 1 ] && ! is_local "$LISTEN"; then
    warn "proxies listen on ${LISTEN} without a password (--open); make sure a firewall protects the ports"
  fi
fi

if [ "$APP" -eq 1 ]; then
  [[ "$APP_PORT" =~ ^[0-9]+$ ]] && [ "$APP_PORT" -ge 1 ] && [ "$APP_PORT" -le 65535 ] || die "--app-port must be a port number"
  APP_TOKEN="$("$BIN" config get -c "$CONF_DIR/config.yaml" api.token 2>/dev/null || true)"
  if [ -z "$APP_TOKEN" ]; then
    APP_TOKEN="$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 32 || true)"
  fi
  "$BIN" config set -c "$CONF_DIR/config.yaml" "api.listen=0.0.0.0:${APP_PORT}" api.tls=true "api.token=${APP_TOKEN}" >/dev/null \
    || die "could not enable the API for the app in ${CONF_DIR}/config.yaml"
  info "API for the app: 0.0.0.0:${APP_PORT} (TLS, token in ${CONF_DIR}/config.yaml)"
fi

# The kernel's default UDP buffers (~208 KiB) overflow on bursts of WireGuard
# and QUIC packets; every drop slows TCP inside the tunnel down. Only raise
# limits that are lower than ours, so a bigger value set elsewhere stays.
tune_udp_buffers() {
  local key cur lines=""
  for key in rmem_max wmem_max; do
    cur="$(cat "/proc/sys/net/core/${key}" 2>/dev/null)" || return 0
    [[ "$cur" =~ ^[0-9]+$ ]] || return 0
    if [ "$cur" -lt "$UDP_BUFFER_LIMIT" ]; then lines+="net.core.${key} = ${UDP_BUFFER_LIMIT}"$'\n'; fi
  done
  [ -n "$lines" ] || return 0
  printf '# Written by the LightWarp installer: room for bursts of tunnel packets.\n%s' "$lines" > "$SYSCTL_CONF"
  if sysctl -q -p "$SYSCTL_CONF" >/dev/null 2>&1; then
    info "raised the UDP buffer limits to 4 MiB (${SYSCTL_CONF})"
  else
    rm -f "$SYSCTL_CONF"
    warn "could not raise the UDP buffer limits (a container?); transfers may be slower. See: lightwarp doctor"
  fi
}
if [ "$TUNE_SYSCTL" -eq 1 ]; then tune_udp_buffers; fi

if [ "$HAVE_SYSTEMD" -eq 0 ]; then
  warn "systemd not found; start it yourself:  ${BIN} run -c ${CONF_DIR}/config.yaml"
  exit 0
fi

cat > "$UNIT" <<EOF
[Unit]
Description=LightWarp - Cloudflare WARP SOCKS5/HTTP proxy pool
Documentation=https://github.com/${REPO}
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=lightwarp
Group=lightwarp
Environment=LIGHTWARP_CONFIG=${CONF_DIR}/config.yaml
ExecStart=${BIN} run
ExecReload=/bin/kill -HUP \$MAINPID
Restart=on-failure
RestartSec=5
LimitNOFILE=65535
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
ReadWritePaths=${DATA_DIR} ${CONF_DIR}
CapabilityBoundingSet=
AmbientCapabilities=

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable lightwarp.service >/dev/null 2>&1
systemctl restart lightwarp.service
sleep 2
if systemctl is-active --quiet lightwarp.service; then
  info "lightwarp.service is running"
else
  die "service failed to start; see: journalctl -u lightwarp -n 50"
fi

if [ "$GENERATED" -eq 1 ]; then
  cat <<EOF

  The proxies listen on ${LISTEN}, so a password was generated:
    username: ${AUTH_USER}
    password: ${AUTH_PASS}
  (stored in ${CONF_DIR}/config.yaml; "lightwarp export" prints ready-to-use URLs)
EOF
fi
if [ "$APP" -eq 1 ]; then
  LINK="$("$BIN" link -c "$CONF_DIR/config.yaml" 2>/dev/null || true)"
  if [ -n "$LINK" ]; then
    cat <<EOF

  Add this server to the LightWarp app (Servers > Add > paste the link):

    ${LINK}

  Keep the link private: it gives full control over this server.
  TCP port ${APP_PORT} must be open in the firewall (e.g. ufw allow ${APP_PORT}/tcp).
  Print it again any time with: sudo lightwarp link
EOF
  else
    warn "could not build the app link yet; run: sudo lightwarp link"
  fi
fi
cat <<EOF

  Accounts are registered in the background (Cloudflare allows a few per burst,
  so a large pool can take some minutes). Useful commands:

    lightwarp status            tunnels, exit IPs, RAM
    lightwarp test              health-check all tunnels now
    lightwarp doctor            find out what blocks WARP on this network
    lightwarp export            proxy URLs
    journalctl -u lightwarp -f  logs
    sudo nano ${CONF_DIR}/config.yaml && sudo systemctl reload lightwarp

EOF
