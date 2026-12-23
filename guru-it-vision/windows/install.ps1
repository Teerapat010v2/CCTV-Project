#Requires -Version 5.1
<#
 GuruView - ตัวติดตั้งสำหรับ Windows 10 / 11 และ Windows Server 2016 ขึ้นไป (64 บิต)
 ติดตั้งเป็น Windows Service 2 ตัว (แอป + ตัวรับภาพจากกล้อง) ไม่ใช้ Docker รันอัตโนมัติเมื่อเปิดเครื่อง
 รันซ้ำเพื่ออัปเกรด: ข้อมูลเดิม (ผู้ใช้ อุปกรณ์ ภาพบันทึก) ไม่หาย

   ดับเบิลคลิก Setup.bat   (หรือ powershell -ExecutionPolicy Bypass -File install.ps1)

 ใช้แบบไม่ถามคำถาม: -Ffmpeg yes -Ai yes -Firewall yes -AdminUser admin (รหัสผ่านส่งทาง GIV_SETUP_ADMIN_PASS)
 ติดตั้งแบบออฟไลน์: วางไฟล์ที่ดาวน์โหลดไว้ในโฟลเดอร์ deps ข้างไฟล์นี้ (ชื่อไฟล์เหมือนต้นทาง)
#>
[CmdletBinding()]
param(
  [string]$InstallDir = (Join-Path $env:ProgramFiles 'Guru IT Vision'),
  [string]$DataDir = (Join-Path $env:ProgramData 'GuruITVision'),
  [string]$RecordingsDir = '',
  [int]$WebPort = 18080,
  [int]$WebRtcPort = 18555,
  [int]$Go2rtcApiPort = 11984,
  [int]$RtspPort = 18554,
  [ValidateSet('ask', 'yes', 'no')][string]$Ffmpeg = 'ask',
  [ValidateSet('ask', 'yes', 'no')][string]$Ai = 'ask',
  [ValidateSet('ask', 'yes', 'no')][string]$Firewall = 'ask',
  [string]$AdminUser = '',
  [string]$HubUrl = '',    # join a central server during install (Go build): -HubUrl https://cctv.example.com -PairCode ABCD-1234
  [string]$PairCode = '',
  [switch]$HubView,        # let the customer's accounts watch video through the central server
  [string]$Domain = '',    # this server's own domain: turns on HTTPS for viewing from outside (DNS + ports 80/443 forwarded)
  [string]$LicenseKey = '', # install key from the seller (or env GIV_LICENSE_KEY); new installs only
  [switch]$NoRegistry,
  [switch]$UpdateRuntime
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$NodeMajor = 24
$OrtVersion = '1.22.0'
$ModelSha = '427cc366d34e27ff7a03e2899b5e3671425c262ea2291f88bb942bc1cc70b0f7'
$WinSwUrl = 'https://github.com/winsw/winsw/releases/download/v2.12.0/WinSW.NET461.exe'
$AppId = 'guru-it-vision'
$here = $PSScriptRoot
$deps = Join-Path $here 'deps'

function Say($m)  { Write-Host "==> $m" -ForegroundColor Cyan }
function Warn($m) { Write-Host "!!  $m" -ForegroundColor Yellow }
function Die($m)  { Write-Host "ERROR: $m" -ForegroundColor Red; exit 1 }

function Ask-YesNo([string]$text, [string]$preset, [bool]$default = $true) {
  if ($preset -eq 'yes') { return $true }
  if ($preset -eq 'no') { return $false }
  $suffix = if ($default) { '[Y/n]' } else { '[y/N]' }
  $a = Read-Host "$text $suffix"
  if ([string]::IsNullOrWhiteSpace($a)) { return $default }
  return $a -match '^[Yy]'
}

# ------------------------------------------------------------ checks
$id = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $id.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { Die 'ต้องรันด้วยสิทธิ์ผู้ดูแลระบบ (Run as administrator) — ดับเบิลคลิก Setup.bat จะขอสิทธิ์ให้เอง' }
if (-not [Environment]::Is64BitOperatingSystem) { Die 'รองรับเฉพาะ Windows 64 บิต' }
if ([Environment]::OSVersion.Version.Build -lt 14393) { Die 'ต้องเป็น Windows 10 / Windows Server 2016 ขึ้นไป' }
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

# Go build (giv-windows-amd64.exe from tools/build-go.sh) next to this script: install the single binary. Otherwise the Node app.
$goExe = $null
foreach ($c in @((Join-Path $here 'giv-windows-amd64.exe'), (Join-Path $here '..\giv-windows-amd64.exe'))) { if (Test-Path $c) { $goExe = (Resolve-Path $c).Path; break } }
# a new install needs the seller's key; an upgrade of an installed copy does not. Checked before anything is changed.
if ($goExe -and -not (Test-Path (Join-Path $InstallDir '.installed'))) { # written last: a retry after a failure is still new
  if (-not $LicenseKey) { $LicenseKey = $env:GIV_LICENSE_KEY }
  if (-not $LicenseKey) { $LicenseKey = Read-Host 'รหัสติดตั้ง' }
  # 'Continue' here: under 'Stop' PowerShell 5.1 turns the message a wrong key prints into a crash
  & { $ErrorActionPreference = 'Continue'; & $goExe check-key ($LicenseKey -replace '\s', '') 2>&1 | Out-Null }
  if ($LASTEXITCODE -ne 0) { Die 'รหัสติดตั้งไม่ถูกต้องหรือหมดอายุ — ติดต่อผู้ขายเพื่อขอรหัส' }
}
$goMode = [bool]$goExe
$appExe = $null # guruview.exe, the desktop window, when the package carries it
$src = if ($goMode) { Split-Path $goExe } elseif (Test-Path (Join-Path $here 'server\app.js')) { $here } elseif (Test-Path (Join-Path $here '..\server\app.js')) { (Resolve-Path (Join-Path $here '..')).Path } else { Die "ไม่พบไฟล์แอปข้างตัวติดตั้ง ($here)" }

$upgrade = Test-Path (Join-Path $InstallDir '.installed')
$confFile = Join-Path $DataDir 'config\install.json'
if ($upgrade -and (Test-Path $confFile)) {
  Say "พบการติดตั้งเดิมใน $InstallDir -> อัปเกรด (เก็บข้อมูลเดิมไว้)"
  $old = Get-Content $confFile -Raw | ConvertFrom-Json
  $WebPort = $old.webPort; $WebRtcPort = $old.webRtcPort; $Go2rtcApiPort = $old.go2rtcApiPort; $RtspPort = $old.rtspPort
  if (-not $RecordingsDir) { $RecordingsDir = $old.recordingsDir }
}
if (-not $RecordingsDir) { $RecordingsDir = Join-Path $DataDir 'recordings' }

function Port-Busy([int]$p) {
  [bool](Get-NetTCPConnection -LocalPort $p -State Listen -ErrorAction SilentlyContinue) -or [bool](Get-NetUDPEndpoint -LocalPort $p -ErrorAction SilentlyContinue)
}
if (-not $upgrade) {
  Say 'ตรวจสอบพอร์ต'
  foreach ($p in @($WebPort, $WebRtcPort, $Go2rtcApiPort, $RtspPort)) {
    if (Port-Busy $p) { Die "พอร์ต $p ถูกใช้งานอยู่แล้ว เลือกพอร์ตอื่น เช่น: -WebPort 18090" }
  }
}

# ------------------------------------------------------------ helpers
$tmp = Join-Path ([IO.Path]::GetTempPath()) ('giv-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null

function Get-Dep([string]$url, [string]$dest, [string]$sha = '') {
  $local = Join-Path $deps (Split-Path $url -Leaf)
  if (Test-Path $local) { Copy-Item $local $dest -Force }
  else { Invoke-WebRequest -Uri $url -OutFile $dest -UseBasicParsing }
  if ($sha) {
    $h = (Get-FileHash $dest -Algorithm SHA256).Hash
    if ($h -ne $sha.Trim().ToUpper()) { throw "checksum ไม่ตรง: $(Split-Path $url -Leaf)" }
  }
}

function Stop-AppServices {
  # the open desktop window holds guruview.exe, so it cannot be replaced until closed
  $window = Get-Process -Name guruview -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq (Join-Path $InstallDir 'guruview.exe') }
  if ($window) { $window | Stop-Process -Force; $window | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue }
  foreach ($s in @("$AppId", "$AppId-go2rtc", "$AppId-https")) {
    $svc = Get-Service -Name $s -ErrorAction SilentlyContinue
    if ($svc -and $svc.Status -ne 'Stopped') { Stop-Service -Name $s -Force -ErrorAction SilentlyContinue }
  }
}

# ------------------------------------------------------------ folders
$bin = Join-Path $InstallDir 'bin'
$runtime = Join-Path $InstallDir 'runtime'
$app = Join-Path $InstallDir 'app'
$aiDir = Join-Path $InstallDir 'ai'
$logs = Join-Path $DataDir 'logs'
$nodeDir = Join-Path $runtime 'node'
$node = Join-Path $nodeDir 'node.exe'
foreach ($d in @($InstallDir, $bin, $runtime, $DataDir, (Join-Path $DataDir 'config'), $logs, $RecordingsDir)) {
  New-Item -ItemType Directory -Force -Path $d | Out-Null
}
if ($upgrade) { Stop-AppServices }

try {
  # ---------------------------------------------------------- Node.js
  # Go mode needs Node only for the AI helper, so it is fetched later and only when AI is installed
  function Ensure-Node {
  if (-not (Test-Path $node) -or $UpdateRuntime) {
    Say "ดาวน์โหลด Node.js v$NodeMajor (เก็บในโฟลเดอร์แอป ไม่แตะ Node ของระบบ)"
    $base = "https://nodejs.org/dist/latest-v$NodeMajor.x"
    $sums = (Invoke-WebRequest -Uri "$base/SHASUMS256.txt" -UseBasicParsing).Content -split "`n"
    $line = $sums | Where-Object { $_ -match 'node-v[\d.]+-win-x64\.zip\s*$' } | Select-Object -First 1
    if (-not $line) { throw 'หาไฟล์ Node.js ไม่เจอ' }
    $sha, $file = $line.Trim() -split '\s+'
    $zip = Join-Path $tmp $file
    Get-Dep "$base/$file" $zip $sha
    if (Test-Path $nodeDir) { Remove-Item $nodeDir -Recurse -Force }
    Expand-Archive -Path $zip -DestinationPath $tmp -Force
    Move-Item (Join-Path $tmp ([IO.Path]::GetFileNameWithoutExtension($file))) $nodeDir
  }
  Say ("Node.js " + (& $node --version))
  }
  if (-not $goMode) { Ensure-Node }

  # ---------------------------------------------------------- go2rtc
  $go2rtc = Join-Path $bin 'go2rtc.exe'
  if (-not (Test-Path $go2rtc) -or $UpdateRuntime) {
    Say 'ดาวน์โหลด go2rtc (ระบบรับภาพจากกล้อง)'
    $zip = Join-Path $tmp 'go2rtc_win64.zip'
    Get-Dep 'https://github.com/AlexxIT/go2rtc/releases/latest/download/go2rtc_win64.zip' $zip
    Expand-Archive -Path $zip -DestinationPath (Join-Path $tmp 'go2rtc') -Force
    # the zip holds one program; its name has changed between releases (go2rtc.exe, go2rtc_windows_amd64.exe)
    $found = Get-ChildItem (Join-Path $tmp 'go2rtc') -Filter '*.exe' -Recurse | Select-Object -First 1
    if (-not $found) { throw 'ไม่พบโปรแกรม go2rtc ในไฟล์ที่ดาวน์โหลด' }
    Copy-Item $found.FullName $go2rtc -Force
  }

  # ---------------------------------------------------------- FFmpeg (recording)
  # (not $ffmpeg: PowerShell names are case-insensitive and that would be the -Ffmpeg parameter)
  $ffmpegExe = Join-Path $bin 'ffmpeg.exe'
  if (-not (Test-Path $ffmpegExe) -or $UpdateRuntime) {
    $sys = Get-Command ffmpeg.exe -ErrorAction SilentlyContinue
    if ($sys) {
      $ffmpegExe = $sys.Source
      Say "ใช้ FFmpeg ที่มีในเครื่อง: $ffmpegExe"
    } elseif (Ask-YesNo 'ยังไม่มี FFmpeg (จำเป็นสำหรับบันทึกวิดีโอและ AI) ดาวน์โหลดตอนนี้ไหม? (ประมาณ 100 MB, ลิขสิทธิ์ GPL)' $Ffmpeg) {
      Say 'ดาวน์โหลด FFmpeg'
      $u = 'https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip'
      $zip = Join-Path $tmp 'ffmpeg.zip'
      $sha = (Invoke-WebRequest -Uri "$u.sha256" -UseBasicParsing).Content.Trim()
      Get-Dep $u $zip $sha
      Expand-Archive -Path $zip -DestinationPath (Join-Path $tmp 'ffmpeg') -Force
      Copy-Item (Get-ChildItem (Join-Path $tmp 'ffmpeg') -Filter ffmpeg.exe -Recurse | Select-Object -First 1).FullName (Join-Path $bin 'ffmpeg.exe') -Force
      $ffmpegExe = Join-Path $bin 'ffmpeg.exe'
    } else {
      Warn 'ข้ามการติดตั้ง FFmpeg — ดูสดได้ แต่จะยังไม่บันทึกวิดีโอ (รัน Setup อีกครั้งเพื่อติดตั้งทีหลัง)'
      $ffmpegExe = 'ffmpeg'
    }
  }

  # ---------------------------------------------------------- AI detection (optional)
  $model = Join-Path $aiDir 'yolox_tiny.onnx'
  $haveAi = (Test-Path $model) -and (Test-Path (Join-Path $aiDir 'node_modules\onnxruntime-node'))
  if ((-not $haveAi -or $UpdateRuntime) -and (Ask-YesNo 'ติดตั้ง AI ตรวจจับคน/รถ/สัตว์ ไหม? (ดาวน์โหลดประมาณ 150 MB ใช้ดิสก์ ~350 MB)' $Ai)) {
    Say 'ดาวน์โหลดตัวรัน AI (ONNX Runtime) และโมเดล YOLOX'
    try {
      New-Item -ItemType Directory -Force -Path $aiDir | Out-Null
      if ($goMode) { Ensure-Node }
      $env:ONNXRUNTIME_NODE_INSTALL_CUDA = 'skip'
      $env:PATH = "$nodeDir;$env:PATH"
      Push-Location $aiDir
      & (Join-Path $nodeDir 'npm.cmd') install --no-audit --no-fund --loglevel=error "onnxruntime-node@$OrtVersion" | Out-Null
      $npmOk = $LASTEXITCODE -eq 0
      Pop-Location
      if (-not $npmOk) { throw 'npm install ไม่สำเร็จ' }
      Get-Dep 'https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/yolox_tiny.onnx' $model $ModelSha
      Say 'ติดตั้ง AI แล้ว'
    } catch {
      Warn "ติดตั้ง AI ไม่สำเร็จ ($($_.Exception.Message)) — ระบบอื่นใช้งานได้ตามปกติ รัน Setup อีกครั้งเพื่อลองใหม่"
    }
  }

  # The other two model levels (fast / accurate, 4 MB and 36 MB) so the admin can switch in the web UI.
  if (Test-Path (Join-Path $aiDir 'node_modules/onnxruntime-node')) {
    $extra = @{ 'yolox_nano.onnx' = 'c789161ed43c8269fcd4e67c67eeeb4e80c622da2eb296a20bc6007bd18a0b7d'; 'yolox_s.onnx' = 'c5c2d13e59ae883e6af3b45daea64af4833a4951c92d116ec270d9ddbe998063' }
    foreach ($m in $extra.Keys) {
      $target = Join-Path $aiDir $m
      if (Test-Path $target) { continue }
      Say "ดาวน์โหลดโมเดล AI เพิ่ม: $m"
      try { Get-Dep "https://github.com/Megvii-BaseDetection/YOLOX/releases/download/0.1.1rc0/$m" $target $extra[$m] }
      catch { Remove-Item $target -Force -ErrorAction SilentlyContinue; Warn "โหลด $m ไม่สำเร็จ — ระดับ AI นี้จะยังเลือกไม่ได้ (รัน Setup อีกครั้งเพื่อลองใหม่)" }
    }
  }

  if ($goMode -and (Test-Path (Join-Path $aiDir 'node_modules\onnxruntime-node')) -and -not (Test-Path $node)) { Ensure-Node }

  # ---------------------------------------------------------- app files
  Say 'ติดตั้งไฟล์แอป'
  if ($goMode) {
    Copy-Item $goExe (Join-Path $bin 'giv.exe') -Force # admin-only copy: used by the installer for the CLI
    if (Test-Path $app) { Remove-Item $app -Recurse -Force } # leftover of an older Node install or update
    New-Item -ItemType Directory -Force -Path $app | Out-Null
    # the service runs this copy; LocalService may replace it (signed self-update), so only this folder is writable for it
    Copy-Item $goExe (Join-Path $app 'giv.exe') -Force
    & icacls $app /grant '*S-1-5-19:(OI)(CI)M' | Out-Null
    foreach ($c in @((Join-Path $here 'guruview-windows-amd64.exe'), (Join-Path $here '..\guruview-windows-amd64.exe'))) {
      if (Test-Path $c) { $appExe = Join-Path $InstallDir 'guruview.exe'; Copy-Item $c $appExe -Force; break }
    }
    New-Item -ItemType Directory -Force -Path $aiDir | Out-Null
    $helper = Join-Path $src 'ai\helper.js' # AI runs in a Node helper next to the model
    if (Test-Path $helper) { Copy-Item $helper (Join-Path $aiDir 'helper.js') -Force }
  } else {
    foreach ($d in @('server', 'public')) {
      & robocopy (Join-Path $src $d) (Join-Path $app $d) /MIR /NFL /NDL /NJH /NJS /NP | Out-Null
      if ($LASTEXITCODE -ge 8) { throw "คัดลอกไฟล์ $d ไม่สำเร็จ" }
    }
    Copy-Item (Join-Path $src 'package.json') (Join-Path $app 'package.json') -Force
  }
  # public key that software updates must be signed with (kept outside the app folder)
  $cfg = Join-Path $InstallDir 'config'
  New-Item -ItemType Directory -Force -Path $cfg | Out-Null
  if (Test-Path (Join-Path $src 'update-public.pem')) { Copy-Item (Join-Path $src 'update-public.pem') (Join-Path $cfg 'update-public.pem') -Force }
  foreach ($n in 'LICENSE', 'THIRD_PARTY_NOTICES.md') { if (Test-Path (Join-Path $src $n)) { Copy-Item (Join-Path $src $n) (Join-Path $InstallDir $n) -Force } } # licence texts travel with the program
  $scripts = Join-Path $InstallDir 'windows'
  New-Item -ItemType Directory -Force -Path $scripts | Out-Null
  Get-ChildItem $here -File | Where-Object { $_.Extension -in '.ps1', '.bat' } | Copy-Item -Destination $scripts -Force

  # ---------------------------------------------------------- config
  $serverIp = (Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
      Where-Object { $_.IPAddress -notmatch '^(127|169\.254)\.' -and $_.PrefixOrigin -ne 'WellKnown' } |
      Sort-Object -Property InterfaceMetric | Select-Object -First 1).IPAddress
  if (-not $serverIp) { $serverIp = 'localhost' }

  @{ webPort = $WebPort; webRtcPort = $WebRtcPort; go2rtcApiPort = $Go2rtcApiPort; rtspPort = $RtspPort; recordingsDir = $RecordingsDir; installDir = $InstallDir; dataDir = $DataDir } |
    ConvertTo-Json | Set-Content -Path $confFile -Encoding UTF8

  $g2c = Join-Path $DataDir 'go2rtc.yaml'
  if (-not (Test-Path $g2c)) {
    @"
api:
  listen: "127.0.0.1:$Go2rtcApiPort"
rtsp:
  listen: "127.0.0.1:$RtspPort"
webrtc:
  listen: ":$WebRtcPort"
  candidates:
    - ${serverIp}:$WebRtcPort
log:
  level: info
"@ | Set-Content -Path $g2c -Encoding ASCII
  }

  # ---------------------------------------------------------- permissions (services run as Local Service)
  foreach ($d in @($DataDir, $RecordingsDir)) {
    & icacls $d /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-19:(OI)(CI)M' | Out-Null
  }

  # ---------------------------------------------------------- Windows services (WinSW, MIT licence)
  Say 'สร้าง Windows Service'
  $winsw = Join-Path $bin 'winsw.exe'
  if (-not (Test-Path $winsw) -or $UpdateRuntime) { Get-Dep $WinSwUrl $winsw }

  function Esc([string]$s) { [Security.SecurityElement]::Escape($s) }
  function Install-Svc([string]$name, [string]$display, [string]$desc, [string]$exe, [string]$arguments, [string]$wd, [hashtable]$vars, [string]$depend, [string]$account = 'LocalService') {
    $exeCopy = Join-Path $bin "$name.exe"
    if (Get-Service -Name $name -ErrorAction SilentlyContinue) { & $exeCopy uninstall | Out-Null; Start-Sleep -Seconds 1 }
    Copy-Item $winsw $exeCopy -Force
    $envXml = ($vars.GetEnumerator() | ForEach-Object { "  <env name=`"$(Esc $_.Key)`" value=`"$(Esc $_.Value)`"/>" }) -join "`r`n"
    $dep = if ($depend) { "  <depend>$depend</depend>" } else { '' }
    @"
<service>
  <id>$name</id>
  <name>$(Esc $display)</name>
  <description>$(Esc $desc)</description>
  <executable>$(Esc $exe)</executable>
  <arguments>$(Esc $arguments)</arguments>
  <workingdirectory>$(Esc $wd)</workingdirectory>
$envXml
$dep
  <logpath>$(Esc $logs)</logpath>
  <log mode="roll-by-size"><sizeThreshold>5120</sizeThreshold><keepFiles>5</keepFiles></log>
  <onfailure action="restart" delay="5 sec"/>
  <onfailure action="restart" delay="10 sec"/>
  <onfailure action="restart" delay="30 sec"/>
  <resetfailure>1 hour</resetfailure>
  <stoptimeout>15 sec</stoptimeout>
  $(if ($account -eq 'LocalSystem') { '' } else { '<serviceaccount><domain>NT AUTHORITY</domain><user>LocalService</user><allowservicelogon>true</allowservicelogon></serviceaccount>' })
</service>
"@ | Set-Content -Path (Join-Path $bin "$name.xml") -Encoding UTF8
    & $exeCopy install | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "สร้าง service $name ไม่สำเร็จ" }
  }

  Install-Svc "$AppId-go2rtc" 'GuruView - Stream engine' 'รับภาพจากกล้องและส่งต่อให้เว็บ (go2rtc)' $go2rtc "-config `"$g2c`"" $DataDir @{} ''
  if ($goMode) {
    $vars = @{
      GIV_PORT = "$WebPort"; GIV_DATA_DIR = $DataDir; GIV_GO2RTC_URL = "http://127.0.0.1:$Go2rtcApiPort"
      GIV_RTSP_URL = "rtsp://127.0.0.1:$RtspPort"; GIV_REC_DIR = $RecordingsDir; GIV_AI_DIR = $aiDir; GIV_FFMPEG = $ffmpegExe
      GIV_SELF_UPDATE = '1' # update key is embedded in the binary
    }
    if (Test-Path $node) { $vars.GIV_NODE = $node }
    Install-Svc $AppId 'GuruView' 'เว็บแอปดูกล้องวงจรปิด' (Join-Path $app 'giv.exe') '' $InstallDir $vars "$AppId-go2rtc"
    # the app updates itself (signed package, see GIV_SELF_UPDATE): the separate updater service of the Node build is not needed
    $old = "$AppId-updater"
    if (Get-Service -Name $old -ErrorAction SilentlyContinue) {
      Stop-Service -Name $old -Force -ErrorAction SilentlyContinue
      $oldExe = Join-Path $bin "$old.exe"
      if (Test-Path $oldExe) { & $oldExe uninstall | Out-Null } else { & sc.exe delete $old | Out-Null }
    }
  } else {
  Install-Svc $AppId 'GuruView' 'เว็บแอปดูกล้องวงจรปิด' $node "`"$(Join-Path $app 'server\app.js')`"" $app @{
    GIV_PORT = "$WebPort"; GIV_DATA_DIR = $DataDir; GIV_GO2RTC_URL = "http://127.0.0.1:$Go2rtcApiPort"
    GIV_RTSP_URL = "rtsp://127.0.0.1:$RtspPort"; GIV_REC_DIR = $RecordingsDir; GIV_AI_DIR = $aiDir
    GIV_FFMPEG = $ffmpegExe; NODE_ENV = 'production'; GIV_SELF_UPDATE = '1'; GIV_UPDATE_KEY = (Join-Path $cfg 'update-public.pem')
  } "$AppId-go2rtc"
  # Software update: runs as SYSTEM (the web service cannot write its own code), applies only signed packages
  Install-Svc "$AppId-updater" 'GuruView - Updater' 'ติดตั้งอัปเดตเวอร์ชันที่ดาวน์โหลดและตรวจลายเซ็นแล้ว' $node "`"$(Join-Path $app 'server\apply-update.js')`" --watch" $InstallDir @{
    GIV_DATA_DIR = $DataDir; GIV_SERVICE = $AppId; GIV_UPDATE_KEY = (Join-Path $cfg 'update-public.pem')
  } '' 'LocalSystem'
  }

  # ---------------------------------------------------------- first admin
  $env:GIV_DATA_DIR = $DataDir
  $cli = Join-Path $app 'server\cli.js'
  $cliExe = if ($goMode) { Join-Path $bin 'giv.exe' } else { $node }
  $cliPre = if ($goMode) { @() } else { @($cli) }
  if ($goMode -and $LicenseKey) {
    & $cliExe set-key ($LicenseKey -replace '\s', '') | Out-Null # kept so the program knows its end date
    if ($LASTEXITCODE -ne 0) { throw 'บันทึกรหัสติดตั้งไม่สำเร็จ' }
  }
  $users = (& $cliExe @cliPre list-users)
  if (-not $users) {
    Say 'ตั้งบัญชีผู้ดูแลระบบ (Admin) สำหรับเข้าหน้าเว็บ'
    $u = $AdminUser
    if (-not $u) { $u = Read-Host '  ชื่อผู้ใช้ [admin]'; if (-not $u) { $u = 'admin' } }
    $p = $env:GIV_SETUP_ADMIN_PASS
    $env:GIV_SETUP_ADMIN_PASS = $null
    while (-not $p -or $p.Length -lt 8) {
      $s1 = Read-Host '  รหัสผ่าน (อย่างน้อย 8 ตัว)' -AsSecureString
      $s2 = Read-Host '  ยืนยันรหัสผ่าน' -AsSecureString
      $a = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($s1))
      $b = [Runtime.InteropServices.Marshal]::PtrToStringAuto([Runtime.InteropServices.Marshal]::SecureStringToBSTR($s2))
      if ($a -eq $b -and $a.Length -ge 8) { $p = $a } else { Warn 'รหัสไม่ตรงกันหรือสั้นกว่า 8 ตัว ลองใหม่' }
    }
    $OutputEncoding = New-Object System.Text.UTF8Encoding($false)
    $p | & $cliExe @cliPre set-user $u admin
    if ($LASTEXITCODE -ne 0) { throw 'สร้างบัญชีผู้ดูแลไม่สำเร็จ' }
    $p = $null
  }

  # ---------------------------------------------------------- central server (optional)
  if ($HubUrl -and $PairCode) {
    if ($goMode) {
      Say 'เชื่อมต่อเซิร์ฟเวอร์กลาง'
      $view = @(); if ($HubView) { $view = @('--allow-view') }
      & (Join-Path $bin 'giv.exe') connect $HubUrl $PairCode @view
      if ($LASTEXITCODE -ne 0) { Warn 'เชื่อมต่อเซิร์ฟเวอร์กลางไม่สำเร็จ (รหัสผิดหรือหมดอายุ?) — เชื่อมต่อทีหลังได้ในหน้าตั้งค่า' }
    } else { Warn '-HubUrl/-PairCode ใช้ได้กับ giv-windows-amd64.exe เท่านั้น — เชื่อมต่อในหน้าตั้งค่าแทน' }
  }

  # ---------------------------------------------------------- firewall (home/work networks only, not public)
  if (Ask-YesNo "เปิดไฟร์วอลล์ Windows ให้เครื่องอื่นในเครือข่ายเข้าได้ (พอร์ต $WebPort, $WebRtcPort) ไหม?" $Firewall) {
    Get-NetFirewallRule -DisplayName 'Guru IT Vision*', 'GuruView*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    New-NetFirewallRule -DisplayName 'GuruView (เว็บ)' -Direction Inbound -Protocol TCP -LocalPort $WebPort -Action Allow -Profile Domain, Private | Out-Null
    New-NetFirewallRule -DisplayName 'GuruView (ภาพสด TCP)' -Direction Inbound -Protocol TCP -LocalPort $WebRtcPort -Action Allow -Profile Domain, Private | Out-Null
    New-NetFirewallRule -DisplayName 'GuruView (ภาพสด UDP)' -Direction Inbound -Protocol UDP -LocalPort $WebRtcPort -Action Allow -Profile Domain, Private | Out-Null
    Say 'เปิดพอร์ตในไฟร์วอลล์แล้ว (เฉพาะเครือข่าย Private/Domain)'
  } else {
    Warn 'ไม่ได้เปิดไฟร์วอลล์ — เครื่องอื่นจะเข้าเว็บนี้ไม่ได้จนกว่าจะเปิดพอร์ตเอง'
  }

  # ---------------------------------------------------------- start
  Say 'เริ่มระบบ'
  Start-Service -Name "$AppId-go2rtc"
  Start-Service -Name $AppId
  if (-not $goMode) { Start-Service -Name "$AppId-updater" } # the Go build updates itself: no separate service
  Set-Content -Path (Join-Path $InstallDir '.installed') -Value (Get-Date -Format s)

  # ---------------------------------------------------------- shortcuts + Add/Remove Programs
  $url = "http://localhost:$WebPort"
  $mk = @{ Url = $url; AllUsers = $true; IconDir = $InstallDir }
  if ($appExe) { $mk.App = $appExe }
  try { & (Join-Path $here 'make-shortcut.ps1') @mk | Out-Null }
  catch { Write-Warning "สร้างทางลัดบนเดสก์ท็อปไม่สำเร็จ: $($_.Exception.Message) (เปิดเองได้ที่ $url)" }
  if (-not $NoRegistry) {
    $key = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\GuruITVision'
    New-Item -Path $key -Force | Out-Null
    $props = @{
      DisplayName = 'GuruView'; Publisher = 'Guru IT Solution'; InstallLocation = $InstallDir
      DisplayVersion = $(if ($goMode) { (& (Join-Path $bin 'giv.exe') version | Select-Object -First 1) } else { (Get-Content (Join-Path $app 'package.json') -Raw | ConvertFrom-Json).version })
      UninstallString = "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$(Join-Path $scripts 'uninstall.ps1')`""
    }
    $ico = Join-Path $InstallDir 'guru.ico' # made by make-shortcut.ps1
    if (Test-Path $ico) { $props.DisplayIcon = $ico }
    foreach ($k in $props.Keys) { New-ItemProperty -Path $key -Name $k -Value $props[$k] -Force | Out-Null }
    New-ItemProperty -Path $key -Name NoModify -Value 1 -PropertyType DWord -Force | Out-Null
  }

  # ---------------------------------------------------------- own domain (optional): viewing from outside without a central server
  if ($Domain) {
    $busy = @(Get-NetTCPConnection -State Listen -LocalPort 80, 443 -ErrorAction SilentlyContinue | Where-Object { (Get-Process -Id $_.OwningProcess -ErrorAction SilentlyContinue).ProcessName -ne 'caddy' })
    if ($busy) { Warn "พอร์ต 80/443 มีโปรแกรมอื่นใช้อยู่ (เช่น IIS) จึงยังไม่เปิดใช้โดเมน ปิดโปรแกรมนั้นแล้วรัน enable-https.ps1 -Domain $Domain" }
    else {
      try { & (Join-Path $scripts 'enable-https.ps1') -Domain $Domain }
      catch { Warn "เปิด HTTPS ไม่สำเร็จ: $($_.Exception.Message)" }
      if ((Get-Service 'guru-it-vision-https' -ErrorAction SilentlyContinue).Status -ne 'Running') { Warn "HTTPS ยังไม่ทำงาน ลองใหม่ด้วย enable-https.ps1 -Domain $Domain" }
      $global:LASTEXITCODE = 0 # the app itself is installed: a failed HTTPS step must not report the whole setup as failed
    }
  }

  Start-Sleep -Seconds 2
  $ok = (Get-Service $AppId).Status -eq 'Running' -and (Get-Service "$AppId-go2rtc").Status -eq 'Running'
  if ($ok) { Say 'ติดตั้งเสร็จแล้ว ✓' } else { Warn "service ยังไม่ทำงาน ดู log ที่ $logs" }
  Write-Host ''
  Write-Host "  เปิดเว็บในเครื่องนี้: $url"
  Write-Host "  เปิดจากเครื่องอื่นใน LAN: http://${serverIp}:$WebPort"
  Write-Host "  พอร์ตที่ใช้: $WebPort/tcp (เว็บ), $WebRtcPort/tcp+udp (ภาพสด WebRTC)"
  Write-Host "  ข้อมูล/ภาพบันทึก: $DataDir  |  โปรแกรม: $InstallDir"
  Write-Host "  ใช้จากข้างนอก (HTTPS): $(Join-Path $scripts 'enable-https.ps1') -Domain ชื่อโดเมน   หรือ -Lan สำหรับในวง LAN"
  if ($ffmpegExe -eq 'ffmpeg') { Write-Host '  หมายเหตุ: ยังไม่มี FFmpeg จึงยังไม่บันทึกวิดีโอ' }
} catch {
  Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
  exit 1
} finally {
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
