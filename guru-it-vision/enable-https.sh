#!/usr/bin/env bash
# Guru IT Vision - HTTPS with Caddy (single binary, free, open source), added in front of the app.
# Nothing else on the server is changed. Two modes, which can be used together:
#
#   A) Inside the LAN (needed for the "talk" button, browsers only allow the microphone on https):
#        sudo bash enable-https.sh --lan            # https://<server IP>:18443, own certificate
#        sudo bash enable-https.sh --remove-lan
#      The certificate is made by this server (not by a public authority), so each device
#      must trust it once: open http://<server IP>:18080/ca.crt and install it.
#
#   B) From the internet, with a domain (like a cloud app; Let's Encrypt certificate, automatic):
#        sudo bash enable-https.sh vision.example.com
#      Before running: DNS A record -> the office's fixed public IP; router: forward TCP 443 (and 80).
#
# Undo everything: sudo bash enable-https.sh --remove
set -euo pipefail

APP_ID="guru-it-vision"
APP_USER="guru-vision"
INSTALL_DIR="${INSTALL_DIR:-/opt/guru-it-vision}"
UNIT="/etc/systemd/system/$APP_ID-https.service"
SITES="$INSTALL_DIR/config/caddy-sites"
LAN_PORT="${LAN_HTTPS_PORT:-18443}"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "ต้องรันด้วย sudo"
[[ -f "$INSTALL_DIR/.installed" ]] || die "ยังไม่ได้ติดตั้ง Guru IT Vision (รัน install.sh ก่อน)"
# shellcheck disable=SC1091
source "$INSTALL_DIR/config/install.conf"

port_busy() { ss -Hltn "sport = :$1" | grep -q .; }

case "${1:-}" in
  --remove)
    systemctl disable --now "$APP_ID-https.service" 2>/dev/null || true
    rm -rf "$UNIT" "$INSTALL_DIR/config/Caddyfile" "$SITES" "$INSTALL_DIR/bin/caddy" "$INSTALL_DIR/data/caddy" "$INSTALL_DIR/data/lan-ca.crt"
    systemctl daemon-reload
    say "ปิด HTTPS ทั้งหมดแล้ว (ใช้ http ใน LAN เหมือนเดิม)"
    exit 0 ;;
  --remove-lan)
    rm -f "$SITES/lan.caddy" "$INSTALL_DIR/data/lan-ca.crt"
    if ls "$SITES"/*.caddy >/dev/null 2>&1; then systemctl restart "$APP_ID-https.service"
    else systemctl disable --now "$APP_ID-https.service" 2>/dev/null || true; fi
    say "ปิด HTTPS ใน LAN แล้ว"
    exit 0 ;;
esac

MODE=domain
DOMAIN=""
LAN_IP=""
if [[ "${1:-}" == "--lan" ]]; then
  MODE=lan
  LAN_IP="${2:-$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}')}"
  [[ "$LAN_IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "หา IP ของเครื่องไม่ได้ ระบุเอง: sudo bash enable-https.sh --lan 192.168.x.x"
else
  DOMAIN="${1:-}"
  [[ "$DOMAIN" =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}$ ]] || die "ใส่โดเมน เช่น: sudo bash enable-https.sh vision.example.com   (หรือ --lan สำหรับใน LAN)"
fi

if ! systemctl is-active --quiet "$APP_ID-https.service"; then
  if [[ $MODE == lan ]]; then ports=("$LAN_PORT"); else ports=(443 80); fi
  for p in "${ports[@]}"; do
    port_busy "$p" && die "พอร์ต $p ถูกโปรแกรมอื่นใช้อยู่ — หยุดไว้ก่อน ไม่แก้อะไร"
  done
elif [[ $MODE == domain ]]; then
  # the service is already ours; domain mode needs 443/80 only if it is not serving them yet
  [[ -f "$SITES/domain.caddy" ]] || for p in 443 80; do
    port_busy "$p" && die "พอร์ต $p ถูกโปรแกรมอื่นใช้อยู่ — หยุดไว้ก่อน ไม่แก้อะไร"
  done
fi

case "$(uname -m)" in
  x86_64) ARCH=amd64 ;;
  aarch64) ARCH=arm64 ;;
  *) die "ไม่รองรับ $(uname -m)" ;;
esac

if [[ ! -x "$INSTALL_DIR/bin/caddy" || "${UPDATE_RUNTIME:-0}" == 1 ]]; then
  say "ดาวน์โหลด Caddy (ตัวทำ HTTPS)"
  TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
  TAG="$(curl -fsSL https://api.github.com/repos/caddyserver/caddy/releases/latest | grep -oE '"tag_name": *"v[0-9.]+"' | grep -oE 'v[0-9.]+')"
  [[ -n "$TAG" ]] || die "หาเวอร์ชัน Caddy ไม่ได้"
  VER="${TAG#v}"
  BASE="https://github.com/caddyserver/caddy/releases/download/$TAG"
  FILE="caddy_${VER}_linux_${ARCH}.tar.gz"
  curl -fL --progress-bar "$BASE/$FILE" -o "$TMP/$FILE"
  curl -fsSL "$BASE/caddy_${VER}_checksums.txt" -o "$TMP/sums.txt"
  (cd "$TMP" && grep " $FILE\$" sums.txt | sha512sum -c -) || die "checksum ของ Caddy ไม่ตรง"
  tar -xzf "$TMP/$FILE" -C "$TMP" caddy
  install -m 755 -o root -g root "$TMP/caddy" "$INSTALL_DIR/bin/caddy"
fi
say "$("$INSTALL_DIR/bin/caddy" version | head -n1)"

mkdir -p "$SITES"
if [[ $MODE == lan ]]; then
  say "ตั้งค่า HTTPS ใน LAN: https://$LAN_IP:$LAN_PORT"
  cat > "$SITES/lan.caddy" <<EOF
https://$LAN_IP:$LAN_PORT {
	tls internal
	encode gzip
	header -Server
	reverse_proxy 127.0.0.1:$WEB_PORT
}
EOF
else
  say "ตั้งค่า HTTPS สำหรับ $DOMAIN"
  cat > "$SITES/domain.caddy" <<EOF
$DOMAIN {
	encode gzip
	header {
		Strict-Transport-Security "max-age=31536000"
		-Server
	}
	reverse_proxy 127.0.0.1:$WEB_PORT
}
EOF
fi
cat > "$INSTALL_DIR/config/Caddyfile" <<EOF
{
	admin off
}

import $SITES/*.caddy
EOF
chown -R root:"$APP_USER" "$INSTALL_DIR/config/Caddyfile" "$SITES"
chmod 750 "$SITES"
chmod 640 "$INSTALL_DIR/config/Caddyfile" "$SITES"/*.caddy
mkdir -p "$INSTALL_DIR/data/caddy"
chown -R "$APP_USER":"$APP_USER" "$INSTALL_DIR/data/caddy"
chmod 700 "$INSTALL_DIR/data/caddy"

cat > "$UNIT" <<EOF
[Unit]
Description=Guru IT Vision - HTTPS (Caddy)
After=network-online.target $APP_ID.service
Wants=network-online.target

[Service]
Type=simple
User=$APP_USER
Group=$APP_USER
Environment=XDG_DATA_HOME=$INSTALL_DIR/data/caddy
Environment=XDG_CONFIG_HOME=$INSTALL_DIR/data/caddy
ExecStart=$INSTALL_DIR/bin/caddy run --config $INSTALL_DIR/config/Caddyfile --adapter caddyfile
Restart=always
RestartSec=5
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$INSTALL_DIR/data

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --quiet "$APP_ID-https.service"
systemctl restart "$APP_ID-https.service"
sleep 3

if systemctl is-active --quiet "$APP_ID-https.service"; then
  say "เปิด HTTPS แล้ว ✓"
else
  warn "Caddy ยังไม่ทำงาน ดู log: journalctl -u $APP_ID-https -n 50 --no-pager"
fi
echo
if [[ $MODE == lan ]]; then
  # publish the certificate authority (a public certificate, no secrets) so devices can trust it
  CA="$INSTALL_DIR/data/caddy/caddy/pki/authorities/local/root.crt"
  for _ in 1 2 3 4 5 6 7 8 9 10; do [[ -f "$CA" ]] && break; sleep 1; done
  if [[ -f "$CA" ]]; then
    install -m 644 -o "$APP_USER" -g "$APP_USER" "$CA" "$INSTALL_DIR/data/lan-ca.crt"
  else
    warn "ยังไม่เจอใบรับรอง ลองรันคำสั่งนี้อีกครั้งใน 1 นาที"
  fi
  echo "  เปิดเว็บแบบ https: https://$LAN_IP:$LAN_PORT"
  echo "  ครั้งแรกเบราว์เซอร์จะเตือนว่า 'ไม่ปลอดภัย' เพราะใบรับรองออกโดยเซิร์ฟเวอร์นี้เอง ทำอย่างใดอย่างหนึ่ง:"
  echo "    - กด ขั้นสูง > ดำเนินการต่อ (ใช้ไมค์ได้เลย) หรือ"
  echo "    - เปิด http://$LAN_IP:$WEB_PORT/ca.crt ติดตั้งใบรับรองลงเครื่อง (จะไม่เตือนอีก)"
  command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q 'Status: active' && echo "  ไฟร์วอลล์เปิดอยู่: ต้องอนุญาตพอร์ตนี้เอง  sudo ufw allow $LAN_PORT/tcp"
  echo "  ปิด: sudo bash $INSTALL_DIR/enable-https.sh --remove-lan"
else
  echo "  ลิงก์จากข้างนอก:  https://$DOMAIN"
  echo "  ใบรับรอง HTTPS จะออกให้อัตโนมัติภายใน 1–2 นาที ถ้า DNS และ port-forward ถูกต้อง"
  echo "  เช็กความคืบหน้า:  journalctl -u $APP_ID-https -f"
  echo "  ปิดการเข้าถึงจากข้างนอก: sudo bash $INSTALL_DIR/enable-https.sh --remove"
fi
echo "  ใน LAN ยังใช้ http://<IP เครื่องนี้>:$WEB_PORT ได้เหมือนเดิม"
