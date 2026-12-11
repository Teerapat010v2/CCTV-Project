#!/usr/bin/env bash
# Guru IT Vision - remove everything this app installed. Nothing else on the server is touched.
#   sudo bash uninstall.sh              # asks whether to keep a backup of the data folder
set -euo pipefail

APP_ID="guru-it-vision"
APP_USER="guru-vision"
INSTALL_DIR="${INSTALL_DIR:-/opt/guru-it-vision}"

[[ $EUID -eq 0 ]] || { echo "ต้องรันด้วย sudo"; exit 1; }

read -rp "ถอนการติดตั้ง Guru IT Vision จาก $INSTALL_DIR ? พิมพ์ yes เพื่อยืนยัน: " ok
[[ "$ok" == "yes" ]] || { echo "ยกเลิก"; exit 0; }

for s in "$APP_ID-update.path" "$APP_ID-update.service" "$APP_ID-https.service" "$APP_ID.service" "$APP_ID-go2rtc.service"; do
  systemctl disable --now "$s" 2>/dev/null || true
  rm -f "/etc/systemd/system/$s"
done
systemctl daemon-reload

if [[ -d "$INSTALL_DIR/data" ]]; then
  read -rp "เก็บสำรองข้อมูล (ผู้ใช้/อุปกรณ์) ไว้ที่ /root ไหม? [Y/n]: " keep
  if [[ "${keep:-Y}" =~ ^[Yy]$ ]]; then
    dest="/root/guru-it-vision-data-$(date +%Y%m%d-%H%M%S).tar.gz"
    tar -czf "$dest" -C "$INSTALL_DIR" data
    chmod 600 "$dest"
    echo "สำรองไว้ที่ $dest"
  fi
fi

REC_DIR="$INSTALL_DIR/recordings"
if mountpoint -q "$REC_DIR"; then
  # Recordings live on their own disk: never wipe them silently.
  echo "ภาพบันทึกอยู่บนดิสก์แยกที่ $REC_DIR — จะไม่ลบภาพบันทึก"
  umount "$REC_DIR" || { echo "ถอดดิสก์บันทึกไม่ได้ (มีโปรแกรมใช้งานอยู่) — หยุดก่อน ไม่ลบอะไรเพิ่ม"; exit 1; }
  sed -i "\#[[:space:]]$REC_DIR[[:space:]]#d" /etc/fstab
  echo "ถอดดิสก์และลบรายการใน /etc/fstab แล้ว (ข้อมูลในดิสก์ยังอยู่ครบ นำไปต่อเครื่องอื่นได้)"
elif [[ -n "$(ls -A "$REC_DIR" 2>/dev/null)" ]]; then
  read -rp "ลบภาพบันทึกใน $REC_DIR ด้วยไหม? [y/N]: " delrec
  if [[ ! "${delrec:-N}" =~ ^[Yy]$ ]]; then
    dest="/root/guru-it-vision-recordings-$(date +%Y%m%d-%H%M%S)"
    mv "$REC_DIR" "$dest"
    echo "ย้ายภาพบันทึกไปไว้ที่ $dest"
  fi
fi

rm -rf "$INSTALL_DIR"
id "$APP_USER" >/dev/null 2>&1 && userdel "$APP_USER"
echo "ถอนการติดตั้งเรียบร้อย"
