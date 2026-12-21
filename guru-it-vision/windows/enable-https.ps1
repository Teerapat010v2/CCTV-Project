#Requires -Version 5.1
<#
 GuruView - เปิด HTTPS ด้วย Caddy (ฟรี โอเพนซอร์ส) บน Windows
   -Lan                 ใช้ในวง LAN:  https://<IP เครื่อง>:18443  (ต้องใช้เมื่ออยากให้ปุ่ม "พูด" ใช้ไมค์ได้)
   -Domain vision.example.com   ใช้จากอินเทอร์เน็ต (ใบรับรอง Let's Encrypt อัตโนมัติ ต้องชี้ DNS และ forward พอร์ต 80/443)
   -Remove              ปิด HTTPS ทั้งหมด
 ใช้ -Lan และ -Domain ร่วมกันได้ (รันทีละครั้ง)
#>
param([switch]$Lan, [string]$Domain = '', [switch]$Remove, [string]$LanIp = '', [int]$LanPort = 18443)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
function Say($m) { Write-Host "==> $m" -ForegroundColor Cyan }
function Die($m) { Write-Host "ERROR: $m" -ForegroundColor Red; exit 1 }
$id = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $id.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { Die 'ต้องรันด้วยสิทธิ์ผู้ดูแลระบบ (Run as administrator)' }
$conf = Join-Path $env:ProgramData 'GuruITVision\config\install.json'
if (-not (Test-Path $conf)) { Die 'ยังไม่ได้ติดตั้ง GuruView (รัน Setup ก่อน)' }
$c = Get-Content $conf -Raw | ConvertFrom-Json
$bin = Join-Path $c.installDir 'bin'
$sites = Join-Path $c.dataDir 'caddy-sites'
$caddyData = Join-Path $c.dataDir 'caddy'
$svc = 'guru-it-vision-https'

function Remove-Https([switch]$All) {
  if ($All) {
    if (Get-Service $svc -ErrorAction SilentlyContinue) { Stop-Service $svc -Force -ErrorAction SilentlyContinue; & (Join-Path $bin "$svc.exe") uninstall | Out-Null }
    Remove-Item $sites, (Join-Path $c.dataDir 'lan-ca.crt'), (Join-Path $bin 'caddy.exe'), (Join-Path $c.dataDir 'Caddyfile') -Recurse -Force -ErrorAction SilentlyContinue
    Get-NetFirewallRule -DisplayName 'Guru IT Vision HTTPS*', 'GuruView HTTPS*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
  }
}
if ($Remove) { Remove-Https -All; Say 'ปิด HTTPS ทั้งหมดแล้ว (ใช้ http ใน LAN เหมือนเดิม)'; exit 0 }
if (-not $Lan -and -not $Domain) { Die 'ระบุ -Lan หรือ -Domain ชื่อโดเมน   (หรือ -Remove เพื่อปิด)' }
if ($Domain -and $Domain -notmatch '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}$') { Die 'ชื่อโดเมนไม่ถูกต้อง' }

$caddy = Join-Path $bin 'caddy.exe'
if (-not (Test-Path $caddy)) {
  Say 'ดาวน์โหลด Caddy (ตัวทำ HTTPS)'
  $tag = ((Invoke-WebRequest 'https://api.github.com/repos/caddyserver/caddy/releases/latest' -UseBasicParsing).Content | ConvertFrom-Json).tag_name
  $ver = $tag.TrimStart('v')
  $base = "https://github.com/caddyserver/caddy/releases/download/$tag"
  $file = "caddy_${ver}_windows_amd64.zip"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('caddy-' + [guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory $tmp | Out-Null
  Invoke-WebRequest "$base/$file" -OutFile (Join-Path $tmp $file) -UseBasicParsing
  $sums = (Invoke-WebRequest "$base/caddy_${ver}_checksums.txt" -UseBasicParsing).Content -split "`n"
  $want = (($sums | Where-Object { $_ -match [regex]::Escape($file) + '\s*$' } | Select-Object -First 1).Trim() -split '\s+')[0]
  if ((Get-FileHash (Join-Path $tmp $file) -Algorithm SHA512).Hash -ne $want.ToUpper()) { Die 'checksum ของ Caddy ไม่ตรง' }
  Expand-Archive (Join-Path $tmp $file) -DestinationPath $tmp -Force
  Copy-Item (Join-Path $tmp 'caddy.exe') $caddy -Force
  Remove-Item $tmp -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $sites, $caddyData | Out-Null

if ($Lan) {
  if (-not $LanIp) {
    $LanIp = (Get-NetIPAddress -AddressFamily IPv4 | Where-Object { $_.IPAddress -notmatch '^(127|169\.254)\.' } | Sort-Object InterfaceMetric | Select-Object -First 1).IPAddress
  }
  if (-not $LanIp) { Die 'หา IP ของเครื่องไม่ได้ ระบุเอง: -LanIp 192.168.x.x' }
  Say "ตั้งค่า HTTPS ใน LAN: https://${LanIp}:$LanPort"
  "https://${LanIp}:$LanPort {`n`ttls internal`n`tencode gzip`n`theader -Server`n`treverse_proxy 127.0.0.1:$($c.webPort)`n}`n" | Set-Content (Join-Path $sites 'lan.caddy') -Encoding ASCII
}
if ($Domain) {
  Say "ตั้งค่า HTTPS สำหรับ $Domain"
  "$Domain {`n`tencode gzip`n`theader {`n`t`tStrict-Transport-Security `"max-age=31536000`"`n`t`t-Server`n`t}`n`treverse_proxy 127.0.0.1:$($c.webPort)`n}`n" | Set-Content (Join-Path $sites 'domain.caddy') -Encoding ASCII
}
$caddyfile = Join-Path $c.dataDir 'Caddyfile'
"{`n`tadmin off`n}`n`nimport `"$($sites -replace '\\','/')/*.caddy`"`n" | Set-Content $caddyfile -Encoding ASCII

# Windows service through the same wrapper as the app
$winsw = Join-Path $bin 'winsw.exe'
if (-not (Test-Path $winsw)) { Die 'ไม่พบ winsw.exe (ติดตั้งโปรแกรมให้เสร็จก่อน)' }
if (Get-Service $svc -ErrorAction SilentlyContinue) { Stop-Service $svc -Force -ErrorAction SilentlyContinue; & (Join-Path $bin "$svc.exe") uninstall | Out-Null; Start-Sleep 1 }
Copy-Item $winsw (Join-Path $bin "$svc.exe") -Force
$esc = { param($s) [Security.SecurityElement]::Escape($s) }
@"
<service>
  <id>$svc</id>
  <name>GuruView - HTTPS (Caddy)</name>
  <description>HTTPS สำหรับ GuruView</description>
  <executable>$(& $esc $caddy)</executable>
  <arguments>run --config "$(& $esc $caddyfile)" --adapter caddyfile</arguments>
  <env name="XDG_DATA_HOME" value="$(& $esc $caddyData)"/>
  <env name="XDG_CONFIG_HOME" value="$(& $esc $caddyData)"/>
  <depend>guru-it-vision</depend>
  <logpath>$(& $esc (Join-Path $c.dataDir 'logs'))</logpath>
  <log mode="roll-by-size"><sizeThreshold>5120</sizeThreshold><keepFiles>5</keepFiles></log>
  <onfailure action="restart" delay="10 sec"/>
  <serviceaccount><domain>NT AUTHORITY</domain><user>LocalService</user><allowservicelogon>true</allowservicelogon></serviceaccount>
</service>
"@ | Set-Content (Join-Path $bin "$svc.xml") -Encoding UTF8
& icacls $caddyData /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-19:(OI)(CI)M' | Out-Null
& icacls $sites /grant:r '*S-1-5-19:(OI)(CI)R' | Out-Null
& (Join-Path $bin "$svc.exe") install | Out-Null
Start-Service $svc

$ports = @(); if ($Lan) { $ports += $LanPort }; if ($Domain) { $ports += 80, 443 }
Get-NetFirewallRule -DisplayName 'Guru IT Vision HTTPS*', 'GuruView HTTPS*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
$profile = if ($Domain) { 'Any' } else { 'Domain,Private' }
New-NetFirewallRule -DisplayName 'GuruView HTTPS' -Direction Inbound -Protocol TCP -LocalPort $ports -Action Allow -Profile $profile | Out-Null

Start-Sleep -Seconds 4
if ($Lan) {
  $ca = Join-Path $caddyData 'Caddy\pki\authorities\local\root.crt'
  for ($i = 0; $i -lt 10 -and -not (Test-Path $ca); $i++) { Start-Sleep 1 }
  if (Test-Path $ca) { Copy-Item $ca (Join-Path $c.dataDir 'lan-ca.crt') -Force; & icacls (Join-Path $c.dataDir 'lan-ca.crt') /grant:r '*S-1-5-19:R' | Out-Null }
  Write-Host "  เปิดเว็บแบบ https: https://${LanIp}:$LanPort"
  Write-Host "  ครั้งแรกเบราว์เซอร์จะเตือน 'ไม่ปลอดภัย' (ใบรับรองออกโดยเครื่องนี้เอง) กด ขั้นสูง > ดำเนินการต่อ"
  Write-Host "  หรือโหลดใบรับรองที่ http://${LanIp}:$($c.webPort)/ca.crt ไปติดตั้งเพื่อไม่ให้เตือนอีก"
}
if ($Domain) { Write-Host "  ลิงก์จากข้างนอก: https://$Domain  (ใบรับรองออกให้อัตโนมัติใน 1-2 นาที ถ้า DNS และ port-forward 80/443 ถูกต้อง)" }
Write-Host "  ปิด HTTPS: enable-https.ps1 -Remove"
