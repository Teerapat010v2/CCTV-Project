<#
  Creates a "Guru IT Vision" app shortcut (opens in its own window, no browser tabs or address bar)
  on the desktop and in the Start menu. Run it on any PC that should open the system:

    powershell -ExecutionPolicy Bypass -File make-shortcut.ps1 -Url http://192.168.78.21:18080

  -AllUsers (needs administrator) puts the shortcut in the shared desktop / Start menu.
  -Dir FOLDER puts it only there (for testing). Uses Microsoft Edge or Google Chrome; without either
  it creates an ordinary internet shortcut that opens the default browser.
#>
param(
  [Parameter(Mandatory)][string]$Url,
  [string]$Name = 'Guru IT Vision',
  [switch]$AllUsers,
  [string]$Dir
)
$ErrorActionPreference = 'Stop'
if ($Url -notmatch '^https?://[^\s"]+$') { throw "Url must start with http:// or https:// and contain no spaces: $Url" }

# ---- icon: the logo from public/icon.svg, drawn once into an .ico (Windows shortcuts cannot use SVG)
$iconDir = if ($Dir) { $Dir } else { Join-Path $env:ProgramData 'GuruITVision' }
New-Item -ItemType Directory -Force -Path $iconDir | Out-Null
$ico = Join-Path $iconDir 'guru.ico'
Add-Type -AssemblyName System.Drawing
$bmp = New-Object System.Drawing.Bitmap 256, 256
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.SmoothingMode = 'AntiAlias'
$blue = [System.Drawing.ColorTranslator]::FromHtml('#0668D3')
$box = New-Object System.Drawing.Drawing2D.GraphicsPath
$d = 112 # corner diameter (rx 14 of 64, times 4)
$box.AddArc(0, 0, $d, $d, 180, 90); $box.AddArc(256 - $d, 0, $d, $d, 270, 90)
$box.AddArc(256 - $d, 256 - $d, $d, $d, 0, 90); $box.AddArc(0, 256 - $d, $d, $d, 90, 90); $box.CloseFigure()
$g.FillPath((New-Object System.Drawing.SolidBrush $blue), $box)
$P = { param($x, $y) New-Object System.Drawing.PointF ([single]($x * 4)), ([single]($y * 4)) }
$eye = New-Object System.Drawing.Drawing2D.GraphicsPath
$eye.AddBezier((& $P 10 32), (& $P 16 22), (& $P 23.5 17), (& $P 32 17))
$eye.AddBezier((& $P 32 17), (& $P 40.5 17), (& $P 48 22), (& $P 54 32))
$eye.AddBezier((& $P 54 32), (& $P 48 42), (& $P 40.5 47), (& $P 32 47))
$eye.AddBezier((& $P 32 47), (& $P 23.5 47), (& $P 16 42), (& $P 10 32))
$eye.CloseFigure()
$pen = New-Object System.Drawing.Pen ([System.Drawing.Color]::White), 16
$pen.LineJoin = 'Round'
$g.DrawPath($pen, $eye)
$g.FillEllipse([System.Drawing.Brushes]::White, 98, 98, 60, 60)
$g.FillEllipse((New-Object System.Drawing.SolidBrush $blue), 129, 109, 18, 18)
$g.Dispose()
$ms = New-Object IO.MemoryStream
$bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Png); $bmp.Dispose()
$png = $ms.ToArray()
$fs = [IO.File]::Create($ico)
$bw = New-Object IO.BinaryWriter $fs
$bw.Write([uint16]0); $bw.Write([uint16]1); $bw.Write([uint16]1)                  # icon file, one image
$bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0); $bw.Write([byte]0)    # 256 x 256, no palette
$bw.Write([uint16]1); $bw.Write([uint16]32); $bw.Write([uint32]$png.Length); $bw.Write([uint32]22)
$bw.Write($png); $bw.Close()

# ---- the browser that opens it as an app window
$browser = @(
  "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe", "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe",
  "$env:ProgramFiles\Google\Chrome\Application\chrome.exe", "${env:ProgramFiles(x86)}\Google\Chrome\Application\chrome.exe",
  "$env:LOCALAPPDATA\Google\Chrome\Application\chrome.exe"
) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1

# ---- where
$folders = if ($Dir) { @($Dir) }
  elseif ($AllUsers) { @([Environment]::GetFolderPath('CommonDesktopDirectory'), [Environment]::GetFolderPath('CommonPrograms')) }
  else { @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs')) }
$sh = New-Object -ComObject WScript.Shell
foreach ($f in $folders) {
  New-Item -ItemType Directory -Force -Path $f | Out-Null
  Remove-Item (Join-Path $f "$Name.url") -Force -ErrorAction SilentlyContinue # the plain link older installers made
  if ($browser) {
    $lnk = $sh.CreateShortcut((Join-Path $f "$Name.lnk"))
    $lnk.TargetPath = $browser
    $lnk.Arguments = "--app=$Url"
    $lnk.IconLocation = "$ico,0"
    $lnk.Description = $Name
    $lnk.Save()
  } else {
    Set-Content -Path (Join-Path $f "$Name.url") -Value "[InternetShortcut]`r`nURL=$Url`r`nIconFile=$ico`r`nIconIndex=0`r`n" -Encoding ASCII
  }
}
Write-Host "Shortcut '$Name' created in: $($folders -join ', ')  ($(if ($browser) { "app window via $(Split-Path $browser -Leaf)" } else { 'default browser' }))"
