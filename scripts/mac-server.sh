#!/usr/bin/env bash
set -euo pipefail

# mac-server.sh — Manage yo-git as an always-on macOS Home Server (+ optional Cloudflare Tunnel)
# Usage:
#   ./scripts/mac-server.sh install [public_url]       Install & start yo-git launchd daemon (default: http://localhost:3000)
#   ./scripts/mac-server.sh tunnel-setup [domain]      Configure Cloudflare Tunnel + launchd for git.chris-shih.com
#   ./scripts/mac-server.sh status                     Show daemon, tunnel, health, and disk usage
#   ./scripts/mac-server.sh backup [dest_dir]          Create timestamped tar.gz backup of ./data
#   ./scripts/mac-server.sh prevent-sleep              Print/apply macOS pmset settings for always-on Mac server
#   ./scripts/mac-server.sh uninstall                  Unload & remove launchd agents (keeps ./data safe)

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BIN_PATH="${HOME}/.local/bin/yo-git"
DATA_DIR="${YO_GIT_DATA_DIR:-${ROOT_DIR}/data}"
LOG_DIR="${DATA_DIR}/logs"
OWNER="${YO_GIT_DEFAULT_OWNER:-yoshih}"
ADDR="${YO_GIT_ADDR:-127.0.0.1:3000}"
LAUNCH_DIR="${HOME}/Library/LaunchAgents"
SERVER_LABEL="com.chris-shih.yo-git"
TUNNEL_LABEL="com.chris-shih.yo-git-tunnel"
SERVER_PLIST="${LAUNCH_DIR}/${SERVER_LABEL}.plist"
TUNNEL_PLIST="${LAUNCH_DIR}/${TUNNEL_LABEL}.plist"
TUNNEL_NAME="${YO_GIT_TUNNEL_NAME:-yo-git}"

write_server_plist() {
  local public_url="$1"
  mkdir -p "${LAUNCH_DIR}" "${DATA_DIR}" "${LOG_DIR}"
  cat > "${SERVER_PLIST}" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${SERVER_LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>${BIN_PATH}</string>
    <string>serve</string>
    <string>-addr</string>
    <string>${ADDR}</string>
    <string>-data</string>
    <string>${DATA_DIR}</string>
    <string>-public-url</string>
    <string>${public_url}</string>
    <string>-owner</string>
    <string>${OWNER}</string>
  </array>
  <key>WorkingDirectory</key>
  <string>${ROOT_DIR}</string>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:${HOME}/.local/bin</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>${LOG_DIR}/yo-git.log</string>
  <key>StandardErrorPath</key>
  <string>${LOG_DIR}/yo-git.log</string>
</dict>
</plist>
EOF
}

cmd_install() {
  local public_url="${1:-http://localhost:3000}"
  echo "→ Building and installing yo-git binary..."
  (cd "${ROOT_DIR}" && make install)

  write_server_plist "${public_url}"

  launchctl bootout "gui/$(id -u)" "${SERVER_PLIST}" 2>/dev/null || true
  launchctl bootstrap "gui/$(id -u)" "${SERVER_PLIST}"
  launchctl kickstart -k "gui/$(id -u)/${SERVER_LABEL}" 2>/dev/null || true

  sleep 0.5
  echo "✓ Installed & started ${SERVER_LABEL}"
  echo "  Public URL: ${public_url}"
  echo "  Data dir:   ${DATA_DIR}"
  echo "  Logs:       ${LOG_DIR}/yo-git.log"
  curl -sf "http://${ADDR}/api/health" && echo "" || echo "  (waiting for server to bind ${ADDR})"
}

cmd_tunnel_setup() {
  local domain="${1:-git.chris-shih.com}"
  if ! command -v cloudflared >/dev/null 2>&1; then
    echo "cloudflared not found. Install it first with:"
    echo "  brew install cloudflared"
    exit 1
  fi
  local cf_bin
  cf_bin="$(command -v cloudflared)"

  if [[ ! -f "${HOME}/.cloudflared/cert.pem" ]]; then
    echo "→ Opening Cloudflare login in your browser..."
    "${cf_bin}" tunnel login
  fi

  if ! "${cf_bin}" tunnel list | awk '{print $2}' | grep -qx "${TUNNEL_NAME}"; then
    echo "→ Creating Cloudflare Tunnel '${TUNNEL_NAME}'..."
    "${cf_bin}" tunnel create "${TUNNEL_NAME}"
  fi

  echo "→ Routing DNS ${domain} -> tunnel '${TUNNEL_NAME}'..."
  "${cf_bin}" tunnel route dns --overwrite-dns "${TUNNEL_NAME}" "${domain}"

  # Reconfigure yo-git LaunchAgent with https://<domain> as public URL
  cmd_install "https://${domain}"

  # Install cloudflared LaunchAgent
  cat > "${TUNNEL_PLIST}" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>${TUNNEL_LABEL}</string>
  <key>ProgramArguments</key>
  <array>
    <string>${cf_bin}</string>
    <string>tunnel</string>
    <string>run</string>
    <string>--url</string>
    <string>http://${ADDR}</string>
    <string>${TUNNEL_NAME}</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>${LOG_DIR}/cloudflared.log</string>
  <key>StandardErrorPath</key>
  <string>${LOG_DIR}/cloudflared.log</string>
</dict>
</plist>
EOF

  launchctl bootout "gui/$(id -u)" "${TUNNEL_PLIST}" 2>/dev/null || true
  launchctl bootstrap "gui/$(id -u)" "${TUNNEL_PLIST}"

  echo ""
  echo "✓ Cloudflare Tunnel live -> https://${domain}"
  echo "  Next: lock down remote writes by creating your first access token:"
  echo "    yo-git config set-url https://${domain}"
  echo "    TOKEN=\$(yo-git auth token create mac-admin)"
  echo "    yo-git auth login --url https://${domain} --owner ${OWNER} --token \"\$TOKEN\""
}

cmd_status() {
  echo "=== yo-git Mac Home Server Status ==="
  if launchctl print "gui/$(id -u)/${SERVER_LABEL}" >/dev/null 2>&1; then
    echo "Server daemon (${SERVER_LABEL}): LOADED"
  else
    echo "Server daemon (${SERVER_LABEL}): not installed"
  fi
  if launchctl print "gui/$(id -u)/${TUNNEL_LABEL}" >/dev/null 2>&1; then
    echo "Tunnel daemon (${TUNNEL_LABEL}): LOADED"
  else
    echo "Tunnel daemon (${TUNNEL_LABEL}): not installed (local-only mode)"
  fi
  echo -n "Health check (http://${ADDR}/api/health): "
  curl -sf "http://${ADDR}/api/health" && echo "" || echo "UNREACHABLE"
  if [[ -d "${DATA_DIR}" ]]; then
    echo "Data disk usage: $(du -sh "${DATA_DIR}" | awk '{print $1}') (${DATA_DIR})"
  fi
}

cmd_backup() {
  local dest="${1:-${HOME}/yo-git-backups}"
  mkdir -p "${dest}"
  local out="${dest}/yo-git-backup-$(date +%Y%m%d-%H%M%S).tar.gz"
  tar czf "${out}" -C "${DATA_DIR}" --exclude='logs' --exclude='snapshot-cache' .
  echo "✓ Backup written to ${out} ($(du -sh "${out}" | awk '{print $1}'))"
}

cmd_prevent_sleep() {
  echo "To keep this Mac awake 24/7 on AC power (and auto-boot after power loss), run:"
  echo "  sudo pmset -c sleep 0 displaysleep 10 disksleep 0 autorestart 1 womp 1"
}

cmd_uninstall() {
  launchctl bootout "gui/$(id -u)" "${TUNNEL_PLIST}" 2>/dev/null || true
  launchctl bootout "gui/$(id -u)" "${SERVER_PLIST}" 2>/dev/null || true
  rm -f "${TUNNEL_PLIST}" "${SERVER_PLIST}"
  echo "✓ Uninstalled launchd agents (your data in ${DATA_DIR} was preserved)"
}

case "${1:-status}" in
  install)       cmd_install "${2:-http://localhost:3000}" ;;
  tunnel-setup)  cmd_tunnel_setup "${2:-git.chris-shih.com}" ;;
  status)        cmd_status ;;
  backup)        cmd_backup "${2:-}" ;;
  prevent-sleep) cmd_prevent_sleep ;;
  uninstall)     cmd_uninstall ;;
  *)
    echo "Usage: $0 {install [public_url]|tunnel-setup [domain]|status|backup [dir]|prevent-sleep|uninstall}"
    exit 1
    ;;
esac
