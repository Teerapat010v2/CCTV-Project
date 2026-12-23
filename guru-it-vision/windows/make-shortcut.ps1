<#
  Creates a "GuruView" app shortcut (opens in its own window, no browser tabs or address bar)
  on the desktop and in the Start menu. Run it on any PC that should open the system:

    powershell -ExecutionPolicy Bypass -File make-shortcut.ps1 -Url http://192.168.78.21:18080

  -AllUsers (needs administrator) puts the shortcut in the shared desktop / Start menu.
  -Dir FOLDER puts it only there (for testing). Uses Microsoft Edge or Google Chrome; without either
  it creates an ordinary internet shortcut that opens the default browser.
  -App FILE.exe makes the shortcut open GuruView's own window (guruview.exe) instead of a browser.
#>
param(
  [Parameter(Mandatory)][string]$Url,
  [string]$Name = 'GuruView',
  [switch]$AllUsers,
  [string]$Dir,
  [string]$App,
  [string]$IconDir # where guru.ico goes; must be readable by every user (ProgramData\GuruITVision is not: the icon shows blank)
)
$ErrorActionPreference = 'Stop'
if ($Url -notmatch '^https?://[^\s"]+$') { throw "Url must start with http:// or https:// and contain no spaces: $Url" }

# ---- icon: guruview.ico beside this script, else the one the server itself serves (Windows shortcuts cannot use PNG/SVG)
$iconDir = if ($Dir) { $Dir } elseif ($IconDir) { $IconDir } else { Join-Path $env:ProgramData 'GuruITVision' }
New-Item -ItemType Directory -Force -Path $iconDir | Out-Null
$ico = Join-Path $iconDir 'guru.ico'
$packed = Join-Path $PSScriptRoot 'guruview.ico'
if (Test-Path $packed) { Copy-Item $packed $ico -Force }
else {
  try { Invoke-WebRequest -Uri ($Url.TrimEnd('/') + '/icon.ico') -OutFile $ico -UseBasicParsing -TimeoutSec 10 }
  catch { Write-Warning "Could not get the icon: $($_.Exception.Message)" }
}
$hasIco = Test-Path $ico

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
  Remove-Item (Join-Path $f "$Name.url"), (Join-Path $f 'Guru IT Vision.url'), (Join-Path $f 'Guru IT Vision.lnk') -Force -ErrorAction SilentlyContinue # links older installers made
  if ($App -and (Test-Path $App)) {
    $lnk = $sh.CreateShortcut((Join-Path $f "$Name.lnk"))
    $lnk.TargetPath = $App
    $lnk.Arguments = $Url
    if ($hasIco) { $lnk.IconLocation = "$ico,0" }
    $lnk.Description = $Name
    $lnk.Save()
  } elseif ($browser) {
    $lnk = $sh.CreateShortcut((Join-Path $f "$Name.lnk"))
    $lnk.TargetPath = $browser
    $lnk.Arguments = "--app=$Url"
    if ($hasIco) { $lnk.IconLocation = "$ico,0" }
    $lnk.Description = $Name
    $lnk.Save()
  } else {
    Set-Content -Path (Join-Path $f "$Name.url") -Value ("[InternetShortcut]`r`nURL=$Url`r`n" + $(if ($hasIco) { "IconFile=$ico`r`nIconIndex=0`r`n" } else { '' })) -Encoding ASCII
  }
}
Write-Host "Shortcut '$Name' created in: $($folders -join ', ')  ($(if ($App -and (Test-Path $App)) { 'own window via ' + (Split-Path $App -Leaf) } elseif ($browser) { "app window via $(Split-Path $browser -Leaf)" } else { 'default browser' }))"
