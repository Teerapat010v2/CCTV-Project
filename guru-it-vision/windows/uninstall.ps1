#Requires -Version 5.1
# GuruView - ถอนการติดตั้งบน Windows (ภาพบันทึกจะไม่ถูกลบถ้าไม่ได้ยืนยัน)
param([switch]$Yes, [switch]$KeepData)
$ErrorActionPreference = 'Stop'
$id = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $id.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
  Start-Process powershell.exe -Verb RunAs -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`" $(if ($Yes) {'-Yes'}) $(if ($KeepData) {'-KeepData'})"
  exit
}
$conf = Join-Path $env:ProgramData 'GuruITVision\config\install.json'
if (-not (Test-Path $conf)) { Write-Host 'ไม่พบการติดตั้ง GuruView'; exit 0 }
$c = Get-Content $conf -Raw | ConvertFrom-Json
if (-not $Yes) {
  $a = Read-Host "ถอนการติดตั้ง GuruView จาก $($c.installDir) ? พิมพ์ yes เพื่อยืนยัน"
  if ($a -ne 'yes') { Write-Host 'ยกเลิก'; exit 0 }
}
Get-Process -Name guruview -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq (Join-Path $c.installDir 'guruview.exe') } | Stop-Process -Force
foreach ($s in @('guru-it-vision-updater', 'guru-it-vision-https', 'guru-it-vision', 'guru-it-vision-go2rtc')) {
  $exe = Join-Path $c.installDir "bin\$s.exe"
  if (Get-Service -Name $s -ErrorAction SilentlyContinue) {
    Stop-Service -Name $s -Force -ErrorAction SilentlyContinue
    if (Test-Path $exe) { & $exe uninstall | Out-Null } else { & sc.exe delete $s | Out-Null }
  }
}
Get-NetFirewallRule -DisplayName 'Guru IT Vision*', 'GuruView*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
foreach ($dir in @([Environment]::GetFolderPath('CommonPrograms'), [Environment]::GetFolderPath('CommonDesktopDirectory'))) {
  Remove-Item (Join-Path $dir 'GuruView.url'), (Join-Path $dir 'GuruView.lnk'), (Join-Path $dir 'Guru IT Vision.url'), (Join-Path $dir 'Guru IT Vision.lnk') -Force -ErrorAction SilentlyContinue
}
Remove-Item 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\GuruITVision' -Recurse -Force -ErrorAction SilentlyContinue

$data = Join-Path $env:ProgramData 'GuruITVision'
$recInData = $c.recordingsDir.StartsWith($data, [StringComparison]::OrdinalIgnoreCase)
$delRec = $false
if (-not $KeepData -and (Test-Path $c.recordingsDir) -and (Get-ChildItem $c.recordingsDir -ErrorAction SilentlyContinue)) {
  $r = Read-Host "ลบภาพบันทึกใน $($c.recordingsDir) ด้วยไหม? [y/N]"
  $delRec = $r -match '^[Yy]'
  if (-not $delRec) { Write-Host "เก็บภาพบันทึกไว้ที่ $($c.recordingsDir)" }
}
if (-not $KeepData) {
  $backup = Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) ("guru-it-vision-data-" + (Get-Date -Format yyyyMMdd-HHmmss))
  $k = Read-Host "เก็บสำรองข้อมูล (ผู้ใช้/อุปกรณ์/ตั้งค่า) ไว้ที่ $backup ไหม? [Y/n]"
  if ($k -notmatch '^[Nn]') {
    New-Item -ItemType Directory -Path $backup | Out-Null
    Get-ChildItem $data -Force | Where-Object { $_.Name -notin 'recordings', 'logs' } | Copy-Item -Destination $backup -Recurse -Force
    Write-Host "สำรองไว้ที่ $backup (มีรหัสผ่านกล้อง เก็บให้ปลอดภัย)"
  }
  Get-ChildItem $data -Force | Where-Object { $recInData -eq $false -or $delRec -or $_.Name -ne 'recordings' } | Remove-Item -Recurse -Force -ErrorAction SilentlyContinue
  if (-not (Get-ChildItem $data -Force -ErrorAction SilentlyContinue)) { Remove-Item $data -Force -ErrorAction SilentlyContinue }
  if ($delRec -and -not $recInData) { Remove-Item $c.recordingsDir -Recurse -Force -ErrorAction SilentlyContinue }
}
# the running script lives in the install folder: remove it after this process ends
$cmd = "ping 127.0.0.1 -n 4 >nul & rmdir /s /q `"$($c.installDir)`""
Start-Process cmd.exe -ArgumentList "/c $cmd" -WindowStyle Hidden
Write-Host 'ถอนการติดตั้งเรียบร้อย'
