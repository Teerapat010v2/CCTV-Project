#!/usr/bin/env bash
# GuruView - native installer for Ubuntu/Debian (no Docker, no apt packages).
# Everything goes into one folder ($INSTALL_DIR) plus two systemd units.
# Re-run the same script to upgrade: your data (users, devices) is kept.
#
#   sudo bash install.sh
#   sudo WEB_PORT=18080 WEBRTC_PORT=18555 bash install.sh   # optional overrides
set -euo pipefail

APP_ID="guru-it-vision"
APP_USER="guru-vision"
INSTALL_DIR="${INSTALL_DIR:-/opt/guru-it-vision}"
WEB_PORT="${WEB_PORT:-18080}"
WEBRTC_PORT="${WEBRTC_PORT:-18555}"
GO2RTC_API_PORT="${GO2RTC_API_PORT:-11984}"
NODE_MAJOR="${NODE_MAJOR:-24}"
SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m!!\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "ต้องรันด้วย sudo:  sudo bash install.sh"
command -v systemctl >/dev/null || die "เครื่องนี้ไม่มี systemd"
for c in curl tar ss sha256sum; do command -v "$c" >/dev/null || die "ไม่พบคำสั่ง $c"; done

case "$(uname -m)" in
  x86_64)  GO_ARCH=amd64; NODE_ARCH=x64 ;;
  aarch64) GO_ARCH=arm64; NODE_ARCH=arm64 ;;
  *) die "ไม่รองรับสถาปัตยกรรม $(uname -m)" ;;
esac

# Go build (tools/build-go.sh) next to this script: run the single binary. Otherwise the Node app is installed.
GIV_BIN="$SRC_DIR/giv-linux-$GO_ARCH"
GO_MODE=0
[[ -f "$GIV_BIN" ]] && GO_MODE=1
[[ $GO_MODE -eq 1 || -f "$SRC_DIR/server/app.js" ]] || die "ไม่พบไฟล์แอปใน $SRC_DIR (ต้องมี server/app.js หรือ giv-linux-$GO_ARCH)"

UPGRADE=0
[[ -f "$INSTALL_DIR/.installed" ]] && UPGRADE=1

# a new install needs the seller's key; an upgrade does not. Checked before anything is changed.
if [[ $UPGRADE -eq 0 && $GO_MODE -eq 1 ]]; then
  [[ -x "$GIV_BIN" ]] || chmod +x "$GIV_BIN"
  KEY="${LICENSE_KEY:-}"
  [[ -n "$KEY" ]] || read -rp "รหัสติดตั้ง: " KEY || true
  "$GIV_BIN" check-key "$KEY" >/dev/null || die "รหัสติดตั้งไม่ถูกต้องหรือหมดอายุ — ติดต่อผู้ขายเพื่อขอรหัส (หรือ: sudo LICENSE_KEY=... bash install.sh)"
fi

port_busy() { ss -Hltn "sport = :$1" | grep -q . || ss -Hlun "sport = :$1" | grep -q .; }

RTSP_PORT_DEFAULT="${RTSP_PORT:-18554}"
if [[ $UPGRADE -eq 1 ]]; then
  say "พบการติดตั้งเดิมใน $INSTALL_DIR -> อัปเกรด (เก็บข้อมูลเดิมไว้)"
  # keep the ports chosen at first install
  unset RTSP_PORT
  # shellcheck disable=SC1091
  source "$INSTALL_DIR/config/install.conf"
  if [[ -z "${RTSP_PORT:-}" ]]; then # added in the recording release
    RTSP_PORT="$RTSP_PORT_DEFAULT"
    port_busy "$RTSP_PORT" && die "พอร์ต $RTSP_PORT (ภายในเครื่อง สำหรับบันทึก) ถูกใช้งานอยู่ ระบุพอร์ตอื่น: sudo RTSP_PORT=18564 bash install.sh"
  fi
else
  RTSP_PORT="$RTSP_PORT_DEFAULT"
  say "ตรวจสอบพอร์ต"
  for p in "$WEB_PORT" "$WEBRTC_PORT" "$GO2RTC_API_PORT" "$RTSP_PORT"; do
    port_busy "$p" && die "พอร์ต $p ถูกใช้งานอยู่แล้ว เลือกพอร์ตอื่น เช่น: sudo WEB_PORT=18090 bash install.sh"
  done
fi

# FFmpeg records the video (stream copy, no re-encoding). Ubuntu's own package is used.
if ! command -v ffmpeg >/dev/null; then
  if [[ "${INSTALL_FFMPEG:-ask}" == ask ]]; then
    read -rp "ยังไม่มี FFmpeg (จำเป็นสำหรับการบันทึกวิดีโอ) ติดตั้งด้วย apt ตอนนี้ไหม? [Y/n]: " ans
    [[ "${ans:-Y}" =~ ^[Yy]$ ]] && INSTALL_FFMPEG=1 || INSTALL_FFMPEG=0
  fi
  if [[ "$INSTALL_FFMPEG" == 1 ]]; then
    say "ติดตั้ง FFmpeg (apt)"
    apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq ffmpeg >/dev/null || die "ติดตั้ง FFmpeg ไม่สำเร็จ"
  else
    warn "ข้ามการติดตั้ง FFmpeg — ดูสดได้ แต่จะยังไม่บันทึกวิดีโอ (ติดตั้งทีหลัง: sudo apt install ffmpeg)"
  fi
fi
command -v ffmpeg >/dev/null && say "$(ffmpeg -hide_banner -version | head -n1 | cut -c1-60)"

SERVER_IP="${SERVER_IP:-$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}')}"
[[ -n "$SERVER_IP" ]] || die "หา IP ของเครื่องไม่ได้ ระบุเองด้วย SERVER_IP=x.x.x.x"

# ---------------------------------------------------------------- user + folders
if ! id "$APP_USER" >/dev/null 2>&1; then
  say "สร้างบัญชีระบบ $APP_USER (ล็อกอินไม่ได้)"
  useradd --system --no-create-home --home-dir "$INSTALL_DIR" --shell /usr/sbin/nologin "$APP_USER"
fi
mkdir -p "$INSTALL_DIR"/{bin,runtime,config,data}
chmod 755 "$INSTALL_DIR"

# ---------------------------------------------------------------- downloads
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

ensure_node() {
if [[ ! -x "$INSTALL_DIR/runtime/node/bin/node" || "${UPDATE_RUNTIME:-0}" == 1 ]]; then
  command -v xz >/dev/null || die "ต้องมีคำสั่ง xz เพื่อแตกไฟล์ Node.js:  sudo apt install xz-utils"
  say "ดาวน์โหลด Node.js v${NODE_MAJOR} (เก็บในโฟลเดอร์แอป ไม่แตะ Node ของระบบ)"
  BASE_URL="https://nodejs.org/dist/latest-v${NODE_MAJOR}.x"
  curl -fsSL "$BASE_URL/SHASUMS256.txt" -o "$TMP/SHASUMS256.txt"
  NODE_FILE="$(grep -oE "node-v[0-9.]+-linux-${NODE_ARCH}\.tar\.xz" "$TMP/SHASUMS256.txt" | head -n1)"
  [[ -n "$NODE_FILE" ]] || die "หาไฟล์ Node.js ไม่เจอ"
  curl -fL --progress-bar "$BASE_URL/$NODE_FILE" -o "$TMP/$NODE_FILE"
  (cd "$TMP" && grep " $NODE_FILE\$" SHASUMS256.txt | sha256sum -c -) || die "checksum ของ Node.js ไม่ตรง"
  rm -rf "$INSTALL_DIR/runtime/node"
  mkdir -p "$INSTALL_DIR/runtime/node"
  tar -xJf "$TMP/$NODE_FILE" -C "$INSTALL_DIR/runtime/node" --strip-components=1
fi
say "Node.js $("$NODE" --version)"
}
NODE="$INSTALL_DIR/runtime/node/bin/node"
[[ $GO_MODE -eq 0 ]] && ensure_node # the Go build needs Node only for the AI helper

if [[ ! -x "$INSTALL_DIR/bin/go2rtc" || "${UPDATE_RUNTIME:-0}" == 1 ]]; then
  say "ดาวน์โหลด go2rtc (ระบบรับภาพจากกล้อง)"
  curl -fL --progress-bar "https://github.com/AlexxIT/go2rtc/releases/latest/download/go2rtc_linux_${GO_ARCH}" -o "$TMP/go2rtc"
  install -m 755 "$TMP/go2rtc" "$INSTALL_DIR/bin/go2rtc"
fi
say "$("$INSTALL_DIR/bin/go2rtc" -version | head -n1)"

# ---------------------------------------------------------------- AI detection (optional)
# ONNX Runtime (MIT) + YOLOX-tiny model (Apache-2.0, trained on the public COCO dataset).
AI_DIR="$INSTALL_DIR/ai"
ORT_VERSION="1.22.0"
MODEL_SHA="427cc366d34e27ff7a03e2899b5e3671425c262ea2291f88bb942bc1cc70b0f7"
if [[ ! -f "$AI_DIR/yolox_tiny.onnx" || ! -d "$AI_DIR/node_modules/onnxruntime-node" || "${UPDATE_RUNTIME:-0}" == 1 ]]; then
  if [[ "${INSTALL_AI:-ask}" == ask ]]; then
    read -rp "ติดตั้ง AI ตรวจจับคน/รถ/สัตว์ ไหม? (ดาวน์โหลดประมาณ 150 MB ใช้ดิสก์ ~350 MB) [Y/n]: " ans
    [[ "${ans:-Y}" =~ ^[Yy]$ ]] && INSTALL_AI=1 || INSTALL_AI=0
  fi
  if [[ "$INSTALL_AI" == 1 ]]; then
    say "ดาวน์โหลดตัวรัน AI (ONNX Runtime) และโมเดล YOLOX"
    mkdir -p "$AI_DIR"
    [[ $GO_MODE -eq 1 ]] && ensure_node
    if (cd "$AI_DIR" && env PATH="$INSTALL_DIR/runtime/node/bin:$PATH" ONNXRUNTIME_NODE_INSTALL_CUDA=skip \
          npm install --no-audit --no-fund --loglevel=error --cache "$TMP/npm" "onnxruntime-node@$ORT_VERSION") &&
       curl -fL --progress-bar "https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/yolox_tiny.onnx" -o "$TMP/yolox_tiny.onnx" &&
       echo "$MODEL_SHA  $TMP/yolox_tiny.onnx" | sha256sum -c - >/dev/null; then
      install -m 644 "$TMP/yolox_tiny.onnx" "$AI_DIR/yolox_tiny.onnx"
      chown -R root:root "$AI_DIR"
      chmod -R u=rwX,go=rX "$AI_DIR"
      say "ติดตั้ง AI แล้ว"
    else
      warn "ติดตั้ง AI ไม่สำเร็จ — ระบบอื่นใช้งานได้ตามปกติ รัน install.sh อีกครั้งเพื่อลองใหม่"
    fi
  else
    warn "ข้ามการติดตั้ง AI (ติดตั้งทีหลังได้โดยรัน install.sh อีกครั้ง)"
  fi
fi

# The other model levels (fast / accurate / best, 4, 36 and 101 MB) so the admin can switch in the web UI.
if [[ -d "$AI_DIR/node_modules/onnxruntime-node" ]]; then
  for entry in "yolox_nano.onnx:c789161ed43c8269fcd4e67c67eeeb4e80c622da2eb296a20bc6007bd18a0b7d" "yolox_s.onnx:c5c2d13e59ae883e6af3b45daea64af4833a4951c92d116ec270d9ddbe998063" "yolox_m.onnx:21ff6cfdeb53b013bac2249599e55f00bff3cfdfdab37ed7a4620818c1d15b3f"; do
    m="${entry%%:*}"; sha="${entry##*:}"
    [[ -f "$AI_DIR/$m" ]] && continue
    say "ดาวน์โหลดโมเดล AI เพิ่ม: $m"
    if curl -fL --progress-bar "https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/$m" -o "$TMP/$m" && echo "$sha  $TMP/$m" | sha256sum -c - >/dev/null; then
      install -m 644 "$TMP/$m" "$AI_DIR/$m"
    else
      warn "โหลด $m ไม่สำเร็จ — ระดับ AI นี้จะยังเลือกไม่ได้ (รัน install.sh อีกครั้งเพื่อลองใหม่)"
    fi
  done
fi

# ---------------------------------------------------------------- app files
say "ติดตั้งไฟล์แอป"
rm -rf "$INSTALL_DIR/app.new"
mkdir -p "$INSTALL_DIR/app.new"
if [[ $GO_MODE -eq 1 ]]; then
  install -m 755 "$GIV_BIN" "$INSTALL_DIR/bin/giv.new" && mv -f "$INSTALL_DIR/bin/giv.new" "$INSTALL_DIR/bin/giv"
  mkdir -p "$AI_DIR" && install -m 644 "$SRC_DIR/ai/helper.js" "$AI_DIR/helper.js" # AI runs in a Node helper next to the model
else
  cp -a "$SRC_DIR/server" "$SRC_DIR/public" "$SRC_DIR/package.json" "$INSTALL_DIR/app.new/"
fi
rm -rf "$INSTALL_DIR/app"
mv "$INSTALL_DIR/app.new" "$INSTALL_DIR/app"
# the service runs this copy (the service user may replace it: signed self-update); $INSTALL_DIR/bin/giv stays root-only for the CLI
[[ $GO_MODE -eq 1 ]] && install -m 755 "$GIV_BIN" "$INSTALL_DIR/app/giv"
install -m 755 "$SRC_DIR/uninstall.sh" "$INSTALL_DIR/uninstall.sh"
install -m 755 "$SRC_DIR/enable-https.sh" "$INSTALL_DIR/enable-https.sh"
install -m 755 "$SRC_DIR/prepare-disk.sh" "$INSTALL_DIR/prepare-disk.sh"
[[ -f "$SRC_DIR/update-public.pem" ]] && install -m 644 "$SRC_DIR/update-public.pem" "$INSTALL_DIR/config/update-public.pem"
for f in LICENSE THIRD_PARTY_NOTICES.md; do [[ -f "$SRC_DIR/$f" ]] && install -m 644 "$SRC_DIR/$f" "$INSTALL_DIR/$f"; done # licence texts travel with the program
chown -R root:root "$INSTALL_DIR/app" "$INSTALL_DIR/bin" "$INSTALL_DIR/runtime"
# Files copied from Windows (scp) can arrive as 0700/0600; the service user must be able to read them.
chmod -R u=rwX,go=rX "$INSTALL_DIR/app"
[[ $GO_MODE -eq 1 ]] && chown "$APP_USER":"$APP_USER" "$INSTALL_DIR/app" "$INSTALL_DIR/app/giv"

# ---------------------------------------------------------------- config
cat > "$INSTALL_DIR/config/install.conf" <<EOF
WEB_PORT=$WEB_PORT
WEBRTC_PORT=$WEBRTC_PORT
GO2RTC_API_PORT=$GO2RTC_API_PORT
RTSP_PORT=$RTSP_PORT
EOF

REC_DIR="$INSTALL_DIR/recordings" # mount the recording disk here (prepare-disk.sh does it)
cat > "$INSTALL_DIR/config/app.env" <<EOF
GIV_PORT=$WEB_PORT
GIV_DATA_DIR=$INSTALL_DIR/data
GIV_GO2RTC_URL=http://127.0.0.1:$GO2RTC_API_PORT
GIV_RTSP_URL=rtsp://127.0.0.1:$RTSP_PORT
GIV_REC_DIR=$REC_DIR
GIV_AI_DIR=$AI_DIR
GIV_SELF_UPDATE=1
$([[ $GO_MODE -eq 1 && -x "$NODE" ]] && echo "GIV_NODE=$NODE")
GIV_FFMPEG=$(command -v ffmpeg || echo ffmpeg)
NODE_ENV=production
EOF
mkdir -p "$REC_DIR"
chown "$APP_USER":"$APP_USER" "$REC_DIR"
chmod 750 "$REC_DIR"
chown root:"$APP_USER" "$INSTALL_DIR/config" "$INSTALL_DIR/config/app.env" "$INSTALL_DIR/config/install.conf"
chmod 750 "$INSTALL_DIR/config"
chmod 640 "$INSTALL_DIR/config/app.env" "$INSTALL_DIR/config/install.conf"

# go2rtc keeps its stream list in this file (it contains camera passwords -> 0600, data dir).
G2C="$INSTALL_DIR/data/go2rtc.yaml"
if [[ ! -f "$G2C" ]]; then
  cat > "$G2C" <<EOF
api:
  listen: "127.0.0.1:$GO2RTC_API_PORT"
rtsp:
  listen: "127.0.0.1:$RTSP_PORT"
webrtc:
  listen: ":$WEBRTC_PORT"
  candidates:
    - $SERVER_IP:$WEBRTC_PORT
log:
  level: info
EOF
else
  # Older installs had go2rtc's RTSP server off; the recorder needs it (local only, no camera passwords).
  sed -i -E '/^rtsp:/,/^[a-z]/ s#^(\s+listen:\s*).*$#\1"127.0.0.1:'"$RTSP_PORT"'"#' "$G2C"
fi
chown -R "$APP_USER":"$APP_USER" "$INSTALL_DIR/data"
chmod 700 "$INSTALL_DIR/data"
chmod 600 "$G2C"

# ---------------------------------------------------------------- systemd
say "สร้าง systemd services"
cat > "/etc/systemd/system/$APP_ID-go2rtc.service" <<EOF
[Unit]
Description=GuruView - stream engine (go2rtc)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$APP_USER
Group=$APP_USER
WorkingDirectory=$INSTALL_DIR/data
ExecStart=$INSTALL_DIR/bin/go2rtc -config $INSTALL_DIR/data/go2rtc.yaml
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$INSTALL_DIR/data

[Install]
WantedBy=multi-user.target
EOF

cat > "/etc/systemd/system/$APP_ID.service" <<EOF
[Unit]
Description=GuruView - web app
After=network-online.target $APP_ID-go2rtc.service
Wants=network-online.target $APP_ID-go2rtc.service

[Service]
Type=simple
User=$APP_USER
Group=$APP_USER
EnvironmentFile=$INSTALL_DIR/config/app.env
WorkingDirectory=$INSTALL_DIR/app
ExecStart=$([[ $GO_MODE -eq 1 ]] && echo "$INSTALL_DIR/app/giv" || echo "$NODE $INSTALL_DIR/app/server/app.js")
Restart=always
RestartSec=3
# stop the FFmpeg recorders together with the app
KillMode=control-group
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=$INSTALL_DIR/data $REC_DIR$([[ $GO_MODE -eq 1 ]] && echo " $INSTALL_DIR/app")

[Install]
WantedBy=multi-user.target
EOF

if [[ $GO_MODE -eq 0 ]]; then
# Software update: the web app downloads and verifies a package into data/update; this root-only unit
# (started by the path unit below) checks the signature again and swaps the files.
cat > "/etc/systemd/system/$APP_ID-update.service" <<UNIT
[Unit]
Description=GuruView - apply a downloaded update

[Service]
Type=oneshot
Environment=GIV_DATA_DIR=$INSTALL_DIR/data GIV_SERVICE=$APP_ID
ExecStart=$NODE $INSTALL_DIR/app/server/apply-update.js
UNIT
cat > "/etc/systemd/system/$APP_ID-update.path" <<UNIT
[Unit]
Description=GuruView - watch for a downloaded update

[Path]
PathExists=$INSTALL_DIR/data/update/pending.json

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now "$APP_ID-update.path" >/dev/null
else
  # the Go binary updates itself (ReadWritePaths covers its folder); the path/oneshot units of the Node build are not needed
  systemctl disable --now "$APP_ID-update.path" >/dev/null 2>&1 || true
  rm -f "/etc/systemd/system/$APP_ID-update.path" "/etc/systemd/system/$APP_ID-update.service"
  systemctl daemon-reload
fi

# ---------------------------------------------------------------- first admin
if [[ $GO_MODE -eq 1 ]]; then CLI=("$INSTALL_DIR/bin/giv"); else CLI=("$NODE" "$INSTALL_DIR/app/server/cli.js"); fi
run_cli() { runuser -u "$APP_USER" -- env GIV_DATA_DIR="$INSTALL_DIR/data" "${CLI[@]}" "$@"; }

[[ -n "${KEY:-}" ]] && run_cli set-key "$KEY" >/dev/null # kept so the program knows its end date

if [[ -z "$(run_cli list-users)" ]]; then
  say "ตั้งบัญชีผู้ดูแลระบบ (Admin) สำหรับเข้าหน้าเว็บ"
  read -rp "  ชื่อผู้ใช้ [admin]: " ADMIN_USER
  ADMIN_USER="${ADMIN_USER:-admin}"
  while true; do
    read -rsp "  รหัสผ่าน (อย่างน้อย 8 ตัว): " P1; echo
    read -rsp "  ยืนยันรหัสผ่าน: " P2; echo
    if [[ "$P1" == "$P2" && ${#P1} -ge 8 ]]; then break; fi
    warn "รหัสไม่ตรงกันหรือสั้นกว่า 8 ตัว ลองใหม่"
  done
  printf '%s' "$P1" | run_cli set-user "$ADMIN_USER" admin
  unset P1 P2
fi

# join a central server in one go: sudo HUB_URL=https://cctv.example.com PAIR_CODE=ABCD-1234 bash install.sh
if [[ -n "${HUB_URL:-}" && -n "${PAIR_CODE:-}" ]]; then
  if [[ $GO_MODE -eq 1 ]]; then
    say "เชื่อมต่อเซิร์ฟเวอร์กลาง"
    run_cli connect "$HUB_URL" "$PAIR_CODE" || warn "เชื่อมต่อเซิร์ฟเวอร์กลางไม่สำเร็จ (รหัสผิดหรือหมดอายุ?) เชื่อมต่อทีหลังได้ในหน้าตั้งค่า"
  else
    warn "HUB_URL/PAIR_CODE ใช้ได้กับ giv-linux-* เท่านั้น — เชื่อมต่อในหน้าตั้งค่าแทน"
  fi
fi

say "เริ่มระบบ"
systemctl enable --quiet "$APP_ID-go2rtc.service" "$APP_ID.service"
systemctl restart "$APP_ID-go2rtc.service"
systemctl restart "$APP_ID.service"
touch "$INSTALL_DIR/.installed"

sleep 2
if systemctl is-active --quiet "$APP_ID.service" && systemctl is-active --quiet "$APP_ID-go2rtc.service"; then
  say "ติดตั้งเสร็จแล้ว ✓"
else
  warn "service ยังไม่ทำงาน ดู log ด้วย: journalctl -u $APP_ID -u $APP_ID-go2rtc -n 50 --no-pager"
fi

echo
echo "  เปิดเว็บ:        http://$SERVER_IP:$WEB_PORT"
echo "  พอร์ตที่ใช้:      $WEB_PORT/tcp (เว็บ), $WEBRTC_PORT/tcp+udp (ภาพสด WebRTC)"
echo "  ไฟล์ทั้งหมดอยู่ใน: $INSTALL_DIR"
echo "  ถอนการติดตั้ง:    sudo bash $INSTALL_DIR/uninstall.sh"
if ! mountpoint -q "$REC_DIR"; then
  echo
  warn "ยังไม่ได้ต่อฮาร์ดดิสก์สำหรับบันทึก — ระบบจะยังไม่บันทึกวิดีโอ (กันดิสก์ระบบเต็ม)"
  echo "    เพิ่มดิสก์ใหม่ให้เครื่องนี้ แล้วรัน: sudo bash $INSTALL_DIR/prepare-disk.sh"
fi
if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active"; then
  echo
  warn "ไฟร์วอลล์ ufw เปิดอยู่ — สคริปต์นี้ไม่แก้ไฟร์วอลล์ให้ ถ้าต้องการเปิดพอร์ต ให้รันเอง:"
  echo "    sudo ufw allow $WEB_PORT/tcp && sudo ufw allow $WEBRTC_PORT"
fi
