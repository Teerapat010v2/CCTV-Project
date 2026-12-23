#Requires -Version 5.1
# GuruView - หน้าต่างติดตั้งสำหรับ Windows (เรียก install.ps1 ให้ทำงานจริง)
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$here = $PSScriptRoot
$existing = Join-Path $env:ProgramData 'GuruITVision\config\install.json'
$upgrade = $false
if (Test-Path $existing) { # a finished install has the .installed mark; a half-done one does not
  try { $upgrade = Test-Path (Join-Path (Get-Content -Raw $existing | ConvertFrom-Json).installDir '.installed') } catch { $upgrade = $false }
}

$font = New-Object System.Drawing.Font('Segoe UI', 10)
$form = New-Object System.Windows.Forms.Form
$form.Text = 'GuruView — ติดตั้ง'
$logo = Join-Path $PSScriptRoot 'guruview.ico'
if (Test-Path $logo) { $form.Icon = New-Object System.Drawing.Icon $logo }
$form.ClientSize = New-Object System.Drawing.Size(600, 640)
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.Font = $font
$form.BackColor = [System.Drawing.Color]::White

function Add-Label($text, $x, $y, $w = 540, $bold = $false, $color = $null) {
  $l = New-Object System.Windows.Forms.Label
  $l.Text = $text; $l.Location = New-Object System.Drawing.Point($x, $y); $l.Size = New-Object System.Drawing.Size($w, 24)
  if ($bold) { $l.Font = New-Object System.Drawing.Font('Segoe UI Semibold', 11) }
  if ($color) { $l.ForeColor = $color }
  $form.Controls.Add($l); return $l
}
function Add-Text($x, $y, $w, $text = '', $pass = $false) {
  $t = New-Object System.Windows.Forms.TextBox
  $t.Location = New-Object System.Drawing.Point($x, $y); $t.Size = New-Object System.Drawing.Size($w, 26); $t.Text = $text
  if ($pass) { $t.UseSystemPasswordChar = $true }
  $form.Controls.Add($t); return $t
}

$band = New-Object System.Windows.Forms.Panel
$band.Location = New-Object System.Drawing.Point(0, 0); $band.Size = New-Object System.Drawing.Size(600, 74)
$band.BackColor = [System.Drawing.Color]::FromArgb(6, 104, 211)
$form.Controls.Add($band)
$title = New-Object System.Windows.Forms.Label
$title.Text = 'GuruView'; $title.ForeColor = [System.Drawing.Color]::White
$title.Font = New-Object System.Drawing.Font('Segoe UI Semibold', 18); $title.Location = New-Object System.Drawing.Point(20, 8); $title.AutoSize = $true
$band.Controls.Add($title)
$sub = New-Object System.Windows.Forms.Label
$sub.Text = 'ระบบดูกล้องวงจรปิดทุกยี่ห้อ ใช้ได้ทั้งใน LAN และออนไลน์'; $sub.ForeColor = [System.Drawing.Color]::FromArgb(220, 235, 255)
$sub.Location = New-Object System.Drawing.Point(22, 44); $sub.AutoSize = $true
$band.Controls.Add($sub)

$y = 90
if ($upgrade) {
  Add-Label 'พบการติดตั้งเดิมในเครื่องนี้ — จะอัปเกรดโดยเก็บผู้ใช้ กล้อง และภาพบันทึกไว้' 20 $y 560 $true ([System.Drawing.Color]::FromArgb(31, 157, 85)) | Out-Null
  $y += 34
}
$tKey = $null
if (-not $upgrade) {
  Add-Label 'รหัสติดตั้ง (ได้รับจากผู้ขาย วางทั้งหมด)' 20 $y 540 $true | Out-Null
  $tKey = Add-Text 20 ($y + 26) 560
  $y += 62
}
Add-Label 'โฟลเดอร์ติดตั้งโปรแกรม' 20 $y | Out-Null
$tInstall = Add-Text 20 ($y + 26) 450 (Join-Path $env:ProgramFiles 'Guru IT Vision')
$tInstall.Enabled = -not $upgrade
$y += 66
Add-Label 'โฟลเดอร์เก็บภาพบันทึก (แนะนำให้เป็นดิสก์แยก เช่น D:\Recordings)' 20 $y | Out-Null
$defRec = if (Test-Path 'D:\') { 'D:\GuruITVision\Recordings' } else { Join-Path $env:ProgramData 'GuruITVision\recordings' }
$tRec = Add-Text 20 ($y + 26) 450 $defRec
$tRec.Enabled = -not $upgrade
$btn = New-Object System.Windows.Forms.Button
$btn.Text = 'เลือก…'; $btn.Location = New-Object System.Drawing.Point(480, ($y + 25)); $btn.Size = New-Object System.Drawing.Size(100, 28)
$btn.Enabled = -not $upgrade
$btn.Add_Click({
  $d = New-Object System.Windows.Forms.FolderBrowserDialog
  if ($d.ShowDialog() -eq 'OK') { $tRec.Text = Join-Path $d.SelectedPath 'GuruITVision\Recordings' }
})
$form.Controls.Add($btn)
$y += 66

$tUser = $null; $tPass = $null; $tPass2 = $null; $tPort = $null
if (-not $upgrade) {
  Add-Label 'ผู้ดูแลระบบ (Admin) สำหรับเข้าหน้าเว็บ' 20 $y 400 $true | Out-Null
  Add-Label 'ชื่อผู้ใช้' 20 ($y + 30) 120 | Out-Null
  $tUser = Add-Text 150 ($y + 28) 200 'admin'
  Add-Label 'รหัสผ่าน (8 ตัวขึ้นไป)' 20 ($y + 62) 130 | Out-Null
  $tPass = Add-Text 150 ($y + 60) 200 '' $true
  Add-Label 'ยืนยันรหัสผ่าน' 20 ($y + 94) 130 | Out-Null
  $tPass2 = Add-Text 150 ($y + 92) 200 '' $true
  Add-Label 'พอร์ตเว็บ' 380 ($y + 30) 80 | Out-Null
  $tPort = Add-Text 470 ($y + 28) 80 '18080'
  $y += 132
}

Add-Label 'เชื่อมต่อเซิร์ฟเวอร์กลาง (ไม่บังคับ — เว้นว่างไว้ถ้าไม่ใช้)' 20 $y 560 $true | Out-Null
Add-Label 'ที่อยู่' 20 ($y + 30) 60 | Out-Null
$tHub = Add-Text 80 ($y + 28) 270 ''
Add-Label 'รหัส' 365 ($y + 30) 45 | Out-Null
$tCode = Add-Text 410 ($y + 28) 170 ''
$cView = New-Object System.Windows.Forms.CheckBox
$cView.Text = 'ให้ลูกค้าดูภาพจากข้างนอกผ่านเซิร์ฟเวอร์กลางได้ (ลูกค้าต้องยินยอม)'
$cView.Location = New-Object System.Drawing.Point(20, ($y + 58)); $cView.Size = New-Object System.Drawing.Size(560, 26)
$form.Controls.Add($cView)
Add-Label 'หรือดูจากข้างนอกด้วยโดเมนของเครื่องนี้เอง (ต้องชี้ DNS และ forward พอร์ต 80/443 ที่เราเตอร์)' 20 ($y + 90) 560 | Out-Null
Add-Label 'โดเมน' 20 ($y + 118) 60 | Out-Null
$tDomain = Add-Text 80 ($y + 116) 500 ''
$y += 154

function Add-Check($text, $checked = $true) {
  $c = New-Object System.Windows.Forms.CheckBox
  $c.Text = $text; $c.Checked = $checked; $c.Location = New-Object System.Drawing.Point(20, $script:y); $c.Size = New-Object System.Drawing.Size(560, 26)
  $form.Controls.Add($c); $script:y += 28; return $c
}
$cFfmpeg = Add-Check 'ติดตั้ง FFmpeg สำหรับบันทึกวิดีโอ (ดาวน์โหลด ~100 MB)'
$cAi = Add-Check 'ติดตั้ง AI ตรวจจับคน / รถ / สัตว์ (ดาวน์โหลด ~150 MB)'
$cFw = Add-Check 'เปิดไฟร์วอลล์ให้เครื่องอื่นในเครือข่ายเข้าได้ (เฉพาะ Private / Domain)'
$y += 6

# Progress, log and the button live in a footer that stays on screen; only the fields above scroll on small screens.
$body = New-Object System.Windows.Forms.Panel
$body.Dock = 'Fill'; $body.AutoScroll = $true
foreach ($c in @($form.Controls)) { $body.Controls.Add($c) }
$foot = New-Object System.Windows.Forms.Panel
$foot.Dock = 'Bottom'; $foot.Height = 128
$bar = New-Object System.Windows.Forms.ProgressBar
$bar.Location = New-Object System.Drawing.Point(20, 4); $bar.Size = New-Object System.Drawing.Size(560, 10); $bar.Style = 'Marquee'; $bar.Visible = $false
$log = New-Object System.Windows.Forms.TextBox
$log.Multiline = $true; $log.ReadOnly = $true; $log.ScrollBars = 'Vertical'; $log.Font = New-Object System.Drawing.Font('Consolas', 9)
$log.Location = New-Object System.Drawing.Point(20, 20); $log.Size = New-Object System.Drawing.Size(560, 54)
$go = New-Object System.Windows.Forms.Button
$go.Text = if ($upgrade) { 'อัปเกรด' } else { 'ติดตั้ง' }
$go.Location = New-Object System.Drawing.Point(400, 82); $go.Size = New-Object System.Drawing.Size(180, 38)
$go.BackColor = [System.Drawing.Color]::FromArgb(6, 104, 211); $go.ForeColor = [System.Drawing.Color]::White; $go.FlatStyle = 'Flat'
$foot.Controls.AddRange(@($bar, $log, $go))
$form.Controls.Add($body); $form.Controls.Add($foot) # this order: the footer docks first, the fields fill the rest
$full = $y + $foot.Height
$maxH = [System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea.Height - 50
$form.ClientSize = New-Object System.Drawing.Size($(if ($full -gt $maxH) { 620 } else { 600 }), [Math]::Min($full, $maxH))

$script:proc = $null
$logFile = Join-Path ([IO.Path]::GetTempPath()) 'giv-setup.log'
$timer = New-Object System.Windows.Forms.Timer
$timer.Interval = 600
$timer.Add_Tick({
  if (Test-Path $logFile) {
    try {
      $text = [IO.File]::ReadAllText($logFile, [Text.Encoding]::UTF8) -replace "(?<!`r)`n", "`r`n"
      if ($text.Length -ne $log.Text.Length) { $log.Text = $text; $log.SelectionStart = $log.Text.Length; $log.ScrollToCaret() }
    } catch { }
  }
  if ($script:proc -and $script:proc.HasExited) {
    $timer.Stop(); $bar.Visible = $false
    if ($script:proc.ExitCode -eq 0) {
      $go.Text = 'เปิดโปรแกรม'; $go.Enabled = $true
      $go.Tag = 'open'
      [System.Windows.Forms.MessageBox]::Show('ติดตั้งเสร็จแล้ว กด "เปิดโปรแกรม" เพื่อเข้าใช้งาน', 'GuruView') | Out-Null
    } else {
      $go.Text = 'ลองใหม่'; $go.Enabled = $true
      [System.Windows.Forms.MessageBox]::Show('ติดตั้งไม่สำเร็จ ดูข้อความด้านล่าง แล้วกด "ลองใหม่"', 'GuruView') | Out-Null
    }
  }
})

$go.Add_Click({
  if ($go.Tag -eq 'open') {
    $port = if ($tPort) { $tPort.Text } else { (Get-Content $existing -Raw | ConvertFrom-Json).webPort }
    # open the app window the installer made (Edge/Chrome --app), not a browser tab
    $lnk = Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'GuruView.lnk'
    if (Test-Path $lnk) { Start-Process $lnk } else { Start-Process "http://localhost:$port" }
    $form.Close(); return
  }
  if (-not $upgrade) {
    $key = $tKey.Text -replace '[^A-Za-z0-9._-]', ''
    if ($key) { & (Join-Path $here 'giv-windows-amd64.exe') check-key $key *> $null }
    if (-not $key -or $LASTEXITCODE -ne 0) { [System.Windows.Forms.MessageBox]::Show('รหัสติดตั้งไม่ถูกต้องหรือหมดอายุ'); return }
    $env:GIV_LICENSE_KEY = $key
    if ($tUser.Text -notmatch '^[A-Za-z0-9._-]{3,32}$') { [System.Windows.Forms.MessageBox]::Show('ชื่อผู้ใช้ใช้ได้เฉพาะ a-z 0-9 . _ - ยาว 3-32 ตัว'); return }
    if ($tPass.Text.Length -lt 8) { [System.Windows.Forms.MessageBox]::Show('รหัสผ่านต้องยาวอย่างน้อย 8 ตัว'); return }
    if ($tPass.Text -ne $tPass2.Text) { [System.Windows.Forms.MessageBox]::Show('รหัสผ่านสองช่องไม่ตรงกัน'); return }
    if ($tPort.Text -notmatch '^\d{2,5}$') { [System.Windows.Forms.MessageBox]::Show('พอร์ตไม่ถูกต้อง'); return }
  }
  if (($tHub.Text.Trim() -ne '') -ne ($tCode.Text.Trim() -ne '')) { [System.Windows.Forms.MessageBox]::Show('ถ้าจะเชื่อมต่อเซิร์ฟเวอร์กลาง ต้องกรอกทั้งที่อยู่และรหัส'); return }
  if ($cView.Checked -and $tHub.Text.Trim() -eq '') { [System.Windows.Forms.MessageBox]::Show('การดูภาพผ่านเซิร์ฟเวอร์กลาง ต้องกรอกที่อยู่และรหัสก่อน'); return }
  $domain = $tDomain.Text.Trim()
  if ($domain -and $domain -notmatch '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}$') { [System.Windows.Forms.MessageBox]::Show('โดเมนไม่ถูกต้อง ใส่เฉพาะชื่อ เช่น cctv.example.com'); return }
  $go.Enabled = $false; $bar.Visible = $true; $log.Text = ''
  $yn = { param($c) if ($c.Checked) { 'yes' } else { 'no' } }
  $argList = @('-InstallDir', "'$($tInstall.Text)'", '-RecordingsDir', "'$($tRec.Text)'",
    '-Ffmpeg', (& $yn $cFfmpeg), '-Ai', (& $yn $cAi), '-Firewall', (& $yn $cFw))
  if ($tHub.Text.Trim() -ne '') { $argList += @('-HubUrl', "'$($tHub.Text.Trim() -replace "'", '')'", '-PairCode', "'$($tCode.Text.Trim() -replace "'", '')'") }
  if ($cView.Checked) { $argList += '-HubView' }
  if ($domain) { $argList += @('-Domain', "'$domain'") }
  if (-not $upgrade) { $argList += @('-WebPort', $tPort.Text, '-AdminUser', "'$($tUser.Text)'"); $env:GIV_SETUP_ADMIN_PASS = $tPass.Text }
  $cmd = "[Console]::OutputEncoding=[Text.Encoding]::UTF8; & '$(Join-Path $here 'install.ps1')' $($argList -join ' ') -NoRegistry:`$false; exit `$LASTEXITCODE"
  $script:proc = Start-Process powershell.exe -ArgumentList @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', $cmd) `
    -WindowStyle Hidden -PassThru -RedirectStandardOutput $logFile -RedirectStandardError (Join-Path ([IO.Path]::GetTempPath()) 'giv-setup.err')
  $null = $script:proc.Handle # without this, ExitCode stays empty after exit and a good install is reported as failed
  $env:GIV_SETUP_ADMIN_PASS = $null
  $env:GIV_LICENSE_KEY = $null
  $timer.Start()
})
[void]$form.ShowDialog()
