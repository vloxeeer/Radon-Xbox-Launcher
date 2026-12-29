# xbox/remove-radon-xbox.ps1
# Undoes what INSTALL-RadonXbox.bat set up:
#   * stops Radon's servers (web + games),
#   * removes the hosts entries (roblox.com -> Radon),
#   * removes the UWP loopback exemption and unregisters the Xbox client,
#   * deletes the "Radon Xbox" shortcuts.
# The extracted Client\ and Server\ folders and vendor\ zips stay on disk --
# delete them by hand if you want every trace gone. Re-running the installer
# afterwards restores everything.
#
#   .\xbox\remove-radon-xbox.ps1        (or "Remove setup" in RadonXbox.exe)
[CmdletBinding()]
param()

$ErrorActionPreference = "Continue"

# --- Self-elevate (hosts + loopback need administrator) -----------------------
$isAdmin = ([Security.Principal.WindowsPrincipal] `
  [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
  [Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $isAdmin) {
  Start-Process powershell.exe -Verb RunAs -ArgumentList @(
    "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "`"$PSCommandPath`"")
  exit
}

$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

Write-Host "Removing the Radon Xbox setup..." -ForegroundColor Cyan

# --- Stop servers --------------------------------------------------------------
& (Join-Path $PSScriptRoot "play-radon-xbox.ps1") -Stop

# --- Shortcuts ------------------------------------------------------------------
foreach ($folderName in @("Desktop", "StartMenu\Programs")) {
  $folder = [Environment]::GetFolderPath(($folderName -split "\\")[0])
  if ($folderName -like "StartMenu*") { $folder = Join-Path $folder "Programs" }
  foreach ($name in @("Radon Xbox.lnk", "Stop Radon Xbox.lnk", "Остановить Radon Xbox.lnk")) {
    $path = Join-Path $folder $name
    if (Test-Path -LiteralPath $path) {
      Remove-Item -LiteralPath $path -Force
      Write-Host "Removed shortcut: $path"
    }
  }
}

# --- Hosts entries ---------------------------------------------------------------
try { & (Join-Path $PSScriptRoot "setup-hosts.ps1") -Remove } catch { }

# --- Unregister Xbox client + loopback exemption ---------------------------------
$pkg = Get-AppxPackage -Name "roblox" -ErrorAction SilentlyContinue | Select-Object -First 1
if ($pkg) {
  $family = $pkg.PackageFamilyName
  Write-Host "Removing loopback exemption for $family ..."
  CheckNetIsolation LoopbackExempt -d -n=$family | Out-Null
  Write-Host "Unregistering package $($pkg.PackageFullName) ..."
  Remove-AppxPackage -Package $pkg.PackageFullName -ErrorAction SilentlyContinue
} else {
  Write-Host "The Xbox client was not registered (skipping)."
}

Write-Host ""
Write-Host "Done. The Radon Xbox setup is removed; project files (Client\, Server\, vendor\) are still on disk."
Read-Host "`nPress Enter to close"
