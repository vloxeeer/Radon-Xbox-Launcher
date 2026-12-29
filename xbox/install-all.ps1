# xbox/install-all.ps1
# One-click installer: sets up EVERYTHING so the user only ever opens the
# "Radon Xbox" shortcut (or RadonXbox.exe) and plays.
#
#   1. Checks Node.js (installs LTS via winget when missing).
#   2. Extracts the Xbox One client + RCC service (setup-xbox.ps1).
#   3. Adds hosts entries: *.roblox.com -> this PC (setup-hosts.ps1).
#   4. Registers the UWP Xbox client, exempts loopback, pins BaseUrl to
#      Radon over HTTP (install-xbox-client.ps1).
#   5. Creates Desktop + Start-menu shortcuts to RadonXbox.exe --play
#      (falling back to play-radon-xbox.ps1 when the exe is absent).
#   6. Launches the game right away (unless -NoLaunch).
#
# Run by double-clicking INSTALL-RadonXbox.bat in the repo root, or from the
# RadonXbox.exe dashboard ("Install / repair setup"). The script re-launches
# itself elevated (admin) because hosts/loopback need it.
#
#   .\INSTALL-RadonXbox.bat
#   powershell -File xbox\install-all.ps1 -TargetIP 192.168.1.10   # other PC runs Radon
#   powershell -File xbox\install-all.ps1 -NoLaunch                # install only
[CmdletBinding()]
param(
  [string]$TargetIP = "127.0.0.1",
  [switch]$NoShortcut,
  [switch]$NoLaunch
)

$ErrorActionPreference = "Stop"

# --- Self-elevate (hosts file + loopback exemption need administrator) -------
$isAdmin = ([Security.Principal.WindowsPrincipal] `
  [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
  [Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) {
  $relaunch = @("-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "`"$PSCommandPath`"")
  if ($TargetIP -ne "127.0.0.1") { $relaunch += @("-TargetIP", "`"$TargetIP`"") }
  if ($NoShortcut) { $relaunch += "-NoShortcut" }
  if ($NoLaunch) { $relaunch += "-NoLaunch" }
  Start-Process powershell.exe -Verb RunAs -ArgumentList $relaunch
  exit
}

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Step([string]$Text) {
  Write-Host ""
  Write-Host "=== $Text ===" -ForegroundColor Cyan
}

function Find-Node {
  $command = Get-Command node -ErrorAction SilentlyContinue
  if ($command) { return $command.Source }
  foreach ($candidate in @("$env:ProgramFiles\nodejs\node.exe", "${env:ProgramFiles(x86)}\nodejs\node.exe")) {
    if ($candidate -and (Test-Path $candidate)) { return $candidate }
  }
  return $null
}

function Node-MajorOk([string]$NodeExe) {
  try {
    $v = (& $NodeExe --version 2>$null | Select-Object -First 1)
    if ($v -match "v(\d+)") { return [int]$Matches[1] -ge 18 }
  } catch { }
  return $false
}

function Ensure-Node {
  $node = Find-Node
  if ($node -and (Node-MajorOk $node)) {
    Write-Host "Node.js found: $node"
    return
  }
  Write-Host "Node.js not found (or too old). Trying to install the LTS build via winget..."
  $winget = Get-Command winget -ErrorAction SilentlyContinue
  if ($winget) {
    try {
      & winget install --id OpenJS.NodeJS.LTS -e --accept-source-agreements --accept-package-agreements --silent
    } catch { }
    $machine = [Environment]::GetEnvironmentVariable("Path", "Machine")
    $user = [Environment]::GetEnvironmentVariable("Path", "User")
    $env:Path = "$machine;$user"
    $node = Find-Node
    if ($node -and (Node-MajorOk $node)) {
      Write-Host "Node.js installed: $node"
      return
    }
  }
  Write-Host "Could not install Node.js automatically."
  Write-Host "Opening the download page - install the LTS build and run the installer again:"
  Write-Host "  https://nodejs.org/en/download"
  Start-Process "https://nodejs.org/en/download"
  throw "Node.js is required by Radon (18+). Install it from https://nodejs.org/en/download and re-run the installer."
}

function Test-XboxInstalled {
  return [bool](Get-AppxPackage -Name "roblox" -ErrorAction SilentlyContinue | Select-Object -First 1)
}

function New-PlayShortcut {
  param(
    [string]$Folder,
    [string]$Name,
    [switch]$Stop
  )
  $shell = New-Object -ComObject WScript.Shell
  $link = $shell.CreateShortcut((Join-Path $Folder $Name))
  $appExe = Join-Path $root "RadonXbox.exe"
  if (Test-Path -LiteralPath $appExe) {
    # Preferred: the English app itself (--play / --stop, no console scripts).
    $link.TargetPath = $appExe
    $link.Arguments = $(if ($Stop) { "--stop" } else { "--play" })
    $link.Description = "Radon Xbox - play on Radon servers"
  } else {
    $play = Join-Path $PSScriptRoot "play-radon-xbox.ps1"
    $argLine = "-NoProfile -ExecutionPolicy Bypass -File `"$play`""
    if ($Stop) { $argLine += " -Stop" }
    $link.TargetPath = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
    $link.Arguments = $argLine
    $link.Description = "Radon Xbox - play on Radon servers"
  }
  $link.WorkingDirectory = $root
  $exe = Join-Path $root "Client\XboxClient\XboxClient.exe"
  if (Test-Path -LiteralPath $exe) { $link.IconLocation = "$exe,0" }
  $link.Save()
}

Write-Host "Radon Xbox - one-click installer" -ForegroundColor Green
Write-Host "Project folder: $root"

# --- 1. Node.js --------------------------------------------------------------
Step "1/5 Node.js (needed by the Radon server)"
Ensure-Node

# --- 2. Extract client + RCC --------------------------------------------------
Step "2/5 Extracting the Xbox client and game server (RCC)"
& (Join-Path $PSScriptRoot "setup-xbox.ps1")

# --- 3. Hosts redirect ---------------------------------------------------------
Step "3/5 Redirecting roblox.com to Radon (hosts -> $TargetIP)"
& (Join-Path $PSScriptRoot "setup-hosts.ps1") -TargetIP $TargetIP

# --- 4. Register UWP client ----------------------------------------------------
Step "4/5 Registering the Xbox client, loopback exemption, BaseUrl to Radon"
$devMode = $null
try {
  $devMode = (Get-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock" -ErrorAction Stop).AllowDevelopmentWithoutDevLicense
} catch { }
if ($devMode -ne 1) {
  Write-Warning "Windows Developer Mode looks off. Turn it on: Settings -> Update & Security -> For developers -> Developer Mode. Continuing anyway, but package registration may fail."
}
try {
  & (Join-Path $PSScriptRoot "install-xbox-client.ps1") -BaseUrl "http://${TargetIP}:80/"
} catch {
  Write-Warning "Client registration did not complete cleanly: $($_.Exception.Message)"
}
if (-not (Test-XboxInstalled)) {
  Write-Warning "The Xbox client is not registered yet. Enable Developer Mode (above) and run INSTALL-RadonXbox.bat once more - the installer will finish the job."
}

# --- 5. Shortcuts ----------------------------------------------------------------
if (-not $NoShortcut) {
  Step "5/5 Shortcuts on the Desktop and in the Start menu"
  $desktop = [Environment]::GetFolderPath("Desktop")
  $startMenu = Join-Path ([Environment]::GetFolderPath("StartMenu")) "Programs"
  New-PlayShortcut -Folder $desktop -Name "Radon Xbox.lnk"
  New-PlayShortcut -Folder $startMenu -Name "Radon Xbox.lnk"
  New-PlayShortcut -Folder $startMenu -Name "Stop Radon Xbox.lnk" -Stop
  Write-Host "Created: 'Radon Xbox' (Desktop and Start menu). Just open it - everything else is automatic."
} else {
  Write-Host "Shortcuts skipped (-NoShortcut)."
}

# --- Done ----------------------------------------------------------------------
Write-Host ""
Write-Host "DONE!" -ForegroundColor Green
Write-Host "From now on, just open the 'Radon Xbox' shortcut - the servers start by themselves and the game opens."

if (-not $NoLaunch) {
  if (Test-XboxInstalled) {
    Step "Launching the game"
    $appExe = Join-Path $root "RadonXbox.exe"
    if (Test-Path -LiteralPath $appExe) {
      & $appExe --play
    } else {
      & (Join-Path $PSScriptRoot "play-radon-xbox.ps1")
    }
  } else {
    Write-Host "Not launching yet: enable Developer Mode first, then run the installer once more."
  }
}

Read-Host "`nPress Enter to close the installer"
