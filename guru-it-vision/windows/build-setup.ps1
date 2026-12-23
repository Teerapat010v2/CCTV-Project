#Requires -Version 5.1
<#
 สร้างไฟล์ติดตั้งเดียว dist\GuruView-Setup.exe (ใช้ IExpress ที่มากับ Windows ไม่ต้องลงโปรแกรมเพิ่ม)
 ตัว .exe ที่ได้ดับเบิลคลิกแล้วขึ้นหน้าต่างติดตั้งได้เลย (ต้องต่ออินเทอร์เน็ตตอนติดตั้งเพื่อดาวน์โหลด Node, go2rtc, FFmpeg)
   powershell -ExecutionPolicy Bypass -File windows\build-setup.ps1
 ถ้าอยากให้ติดตั้งได้โดยไม่ต้องมีเน็ต: วางไฟล์ที่ดาวน์โหลดไว้ในโฟลเดอร์ windows\deps ก่อนสร้าง (ชื่อไฟล์เหมือนต้นทาง)
#>
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$dist = Join-Path $root 'dist'
$stage = Join-Path $dist 'stage'
$pkg = Join-Path $env:TEMP 'giv-iexpress' # IExpress fails on paths with spaces, so build in the temp folder
Remove-Item $dist, $pkg -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $stage, $pkg | Out-Null

foreach ($f in 'Setup.bat', 'Setup.ps1', 'install.ps1', 'uninstall.ps1', 'enable-https.ps1', 'make-shortcut.ps1', 'guruview.ico') { Copy-Item (Join-Path $PSScriptRoot $f) $stage }
foreach ($f in 'LICENSE', 'THIRD_PARTY_NOTICES.md') { Copy-Item (Join-Path $root $f) $stage }
$goExe = Join-Path $root 'giv-windows-amd64.exe' # from: bash tools/build-go.sh
if (Test-Path $goExe) {
  Copy-Item $goExe $stage
  $appExe = Join-Path $root 'guruview-windows-amd64.exe' # the desktop window; without it the shortcut opens Edge in app mode
  if (Test-Path $appExe) { Copy-Item $appExe $stage }
  New-Item -ItemType Directory -Force -Path (Join-Path $stage 'ai') | Out-Null
  Copy-Item (Join-Path $root 'ai\helper.js') (Join-Path $stage 'ai') # the AI runs in a Node helper
} else {
  foreach ($d in 'server', 'public') { Copy-Item (Join-Path $root $d) (Join-Path $stage $d) -Recurse }
  Copy-Item (Join-Path $root 'package.json') $stage
}
if (Test-Path (Join-Path $root 'update-public.pem')) { Copy-Item (Join-Path $root 'update-public.pem') $stage }
if (Test-Path (Join-Path $PSScriptRoot 'deps')) { Copy-Item (Join-Path $PSScriptRoot 'deps') (Join-Path $stage 'deps') -Recurse }
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath (Join-Path $pkg 'payload.zip') -CompressionLevel Optimal

@'
@echo off
set DEST=%TEMP%\GuruITVisionSetup
if exist "%DEST%" rmdir /s /q "%DEST%"
powershell -NoProfile -ExecutionPolicy Bypass -Command "Expand-Archive -LiteralPath '%~dp0payload.zip' -DestinationPath '%DEST%' -Force"
call "%DEST%\Setup.bat"
'@ | Set-Content (Join-Path $pkg 'bootstrap.cmd') -Encoding ASCII

$exe = Join-Path $pkg 'GuruView-Setup.exe'
$sed = Join-Path $pkg 'setup.sed'
@"
[Version]
Class=IEXPRESS
SEDVersion=3
[Options]
PackagePurpose=InstallApp
ShowInstallProgramWindow=0
HideExtractAnimation=1
UseLongFileName=1
InsideCompressed=0
CAB_FixedSize=0
CAB_ResvCodeSigning=0
RebootMode=N
InstallPrompt=
DisplayLicense=
FinishMessage=
TargetName=$exe
FriendlyName=GuruView Setup
AppLaunched=cmd /c bootstrap.cmd
PostInstallCmd=<None>
AdminQuietInstCmd=
UserQuietInstCmd=
SourceFiles=SourceFiles
[SourceFiles]
SourceFiles0=$pkg\
[SourceFiles0]
%FILE0%=
%FILE1%=
[Strings]
FILE0="bootstrap.cmd"
FILE1="payload.zip"
"@ | Set-Content $sed -Encoding ASCII
& iexpress.exe /N /Q $sed | Out-Null
for ($i = 0; $i -lt 60 -and -not (Test-Path $exe); $i++) { Start-Sleep -Seconds 1 }
if (-not (Test-Path $exe)) { throw 'สร้างไฟล์ติดตั้งไม่สำเร็จ' }
Move-Item $exe (Join-Path $dist 'GuruView-Setup.exe') -Force
Remove-Item $stage, $pkg -Recurse -Force
$exe = Join-Path $dist 'GuruView-Setup.exe'
Write-Host ('สร้างแล้ว: {0} ({1:N1} MB)' -f $exe, ((Get-Item $exe).Length / 1MB))
