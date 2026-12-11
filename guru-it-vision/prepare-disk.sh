#!/usr/bin/env bash
# Guru IT Vision - set up a NEW, EMPTY disk for recordings (like installing an HDD in an NVR).
# It formats the disk (ext4) and mounts it permanently at /opt/guru-it-vision/recordings.
#
#   sudo bash prepare-disk.sh            # picks the only empty disk, or asks which one
#   sudo bash prepare-disk.sh /dev/sdb   # a specific disk
#
# Safety: only disks with no partitions, no filesystem and not mounted are accepted, and you must
# type the disk name to confirm. /etc/fstab is backed up before one line is added.
set -euo pipefail

APP_ID="guru-it-vision"
APP_USER="guru-vision"
INSTALL_DIR="${INSTALL_DIR:-/opt/guru-it-vision}"
REC_DIR="$INSTALL_DIR/recordings"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
die()  { printf '\033[1;31mERROR:\033[0m %s\n' "$*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "ต้องรันด้วย sudo"
[[ -d "$INSTALL_DIR" ]] || die "ยังไม่ได้ติดตั้ง Guru IT Vision"
for c in lsblk blkid mkfs.ext4 mountpoint; do command -v "$c" >/dev/null || die "ไม่พบคำสั่ง $c"; done

if mountpoint -q "$REC_DIR"; then
  say "มีดิสก์บันทึกต่ออยู่แล้วที่ $REC_DIR"
  df -h "$REC_DIR"
  exit 0
fi

echo "ดิสก์ในเครื่องนี้:"
lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINT,MODEL
echo

# Empty whole disks: type "disk", at least 8 GB, no partitions, no filesystem signature, not mounted.
empty_disks() {
  lsblk -dnpbo NAME,TYPE,SIZE | while read -r name type size; do
    [[ "$type" == disk && "$size" -ge $((8 * 1024 ** 3)) ]] || continue
    [[ "$(lsblk -nro NAME "$name" | wc -l)" -eq 1 ]] || continue          # has partitions
    [[ -z "$(blkid -p -o value -s TYPE "$name" 2>/dev/null)" ]] || continue # has a filesystem/LVM/RAID
    [[ -z "$(lsblk -nro MOUNTPOINT "$name" | tr -d '[:space:]')" ]] || continue
    echo "$name"
  done
}
mapfile -t CANDS < <(empty_disks)

DEV="${1:-}"
if [[ -z "$DEV" ]]; then
  [[ ${#CANDS[@]} -gt 0 ]] || die "ไม่พบดิสก์เปล่า — เพิ่มดิสก์ใหม่ให้เครื่องนี้ก่อน (เช่น VHDX ใน Hyper-V) แล้วรันอีกครั้ง"
  if [[ ${#CANDS[@]} -eq 1 ]]; then
    DEV="${CANDS[0]}"
  else
    echo "พบดิสก์เปล่าหลายลูก: ${CANDS[*]}"
    read -rp "เลือกดิสก์ (เช่น ${CANDS[0]}): " DEV
  fi
fi
printf '%s\n' "${CANDS[@]}" | grep -qx "$DEV" || die "$DEV ไม่ใช่ดิสก์เปล่า (มีพาร์ทิชัน/ข้อมูล หรือถูกใช้งานอยู่) — สคริปต์นี้จะไม่แตะดิสก์ที่มีข้อมูล"

if [[ -n "$(ls -A "$REC_DIR" 2>/dev/null)" ]]; then
  die "โฟลเดอร์ $REC_DIR มีไฟล์อยู่แล้ว ย้ายออกก่อนแล้วรันใหม่"
fi

SIZE_H="$(lsblk -dno SIZE "$DEV" | tr -d ' ')"
echo
echo "  จะฟอร์แมตดิสก์ $DEV ขนาด $SIZE_H เป็น ext4 สำหรับเก็บวิดีโอ"
echo "  และต่อไว้ที่ $REC_DIR ถาวร (เพิ่ม 1 บรรทัดใน /etc/fstab)"
echo "  ⚠ ข้อมูลทั้งหมดในดิสก์นี้ (ถ้ามี) จะหายถาวร"
read -rp "  พิมพ์ชื่อดิสก์ ($DEV) เพื่อยืนยัน: " ok
[[ "$ok" == "$DEV" ]] || die "ยกเลิก"

say "ฟอร์แมต $DEV"
mkfs.ext4 -q -F -L giv-rec -m 0 "$DEV"
UUID="$(blkid -s UUID -o value "$DEV")"
[[ -n "$UUID" ]] || die "อ่าน UUID ของดิสก์ไม่ได้"

say "ตั้งให้ต่อดิสก์อัตโนมัติทุกครั้งที่เปิดเครื่อง"
cp /etc/fstab "/etc/fstab.bak-giv-$(date +%Y%m%d-%H%M%S)"
grep -q "$REC_DIR" /etc/fstab && die "/etc/fstab มีรายการของ $REC_DIR อยู่แล้ว ตรวจสอบเองก่อน"
echo "UUID=$UUID $REC_DIR ext4 defaults,noatime,nofail 0 2  # Guru IT Vision recordings" >> /etc/fstab
systemctl daemon-reload
mount "$REC_DIR"
chown "$APP_USER":"$APP_USER" "$REC_DIR"
chmod 750 "$REC_DIR"

say "เริ่มระบบใหม่เพื่อเริ่มบันทึก"
systemctl restart "$APP_ID.service" 2>/dev/null || true
df -h "$REC_DIR"
say "เสร็จแล้ว ✓ ระบบจะเริ่มบันทึกภายใน 1 นาที ดูสถานะที่หน้าเว็บ: ฉัน → ฮาร์ดดิสก์และการบันทึก"
