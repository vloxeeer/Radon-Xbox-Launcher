# xbox/install-xbox-client.ps1
# Registers the Xbox One UWP Roblox client as a loose AppX package (no .appx build
# needed), exempts it from UWP network loopback isolation so it can reach a
# localhost revival, and (by default) pins its BaseUrl to the Radon web server over
# plain HTTP -- which sidesteps the HTTPS-certificate problem that a pure DNS
# redirect hits on api.roblox.com / auth.roblox.com.
#
# Prerequisites:
#   * Windows 10/11 with "Developer Mode" enabled
#     (Settings > Update & Security > For developers > Developer Mode).
#   * Run this from an Administrator PowerShell (loopback exempt needs admin;
#     Add-AppxPackage needs the Dev Mode package provisioning).
#   * The client must first be extracted:  .\setup-xbox.ps1
#
# Usage:
#   .\xbox\install-xbox-client.ps1
#   .\xbox\install-xbox-client.ps1 -BaseUrl "http://127.0.0.1:80/"
#   .\xbox\install-xbox-client.ps1 -NoBaseUrl          # keep client's own BaseUrl
#   .\xbox\install-xbox-client.ps1 -ClientDir "C:\path\to\XboxClient"
param(
  [string]$ClientDir = "",
  [string]$BaseUrl = "http://127.0.0.1:80/",
  [switch]$NoBaseUrl
)

$ErrorActionPreference = "Stop"

if (-not $ClientDir) {
  $ClientDir = Resolve-Path (Join-Path $PSScriptRoot "..\Client\XboxClient") -ErrorAction SilentlyContinue
  if (-not $ClientDir) { $ClientDir = Join-Path $PSScriptRoot "..\Client\XboxClient" }
}
$manifest = Join-Path $ClientDir "AppxManifest.xml"
if (-not (Test-Path $manifest)) {
  Write-Error "AppxManifest.xml not found in '$ClientDir'. Run .\setup-xbox.ps1 first to extract vendor/XboxClient2016.zip."
  exit 1
}

Write-Host "Registering loose AppX package from $manifest ..."
# -DisableDevelopmentMode lets a non-Microsoft-signed package register in Dev Mode.
Add-AppxPackage -Register $manifest -DisableDevelopmentMode

# Find the package family name (the README's is roblox_6nk717fhb5z8t, but detect it).
$pkg = Get-AppxPackage -Name "roblox" -ErrorAction SilentlyContinue | Select-Object -First 1
$family = if ($pkg) { $pkg.PackageFamilyName } else { "roblox_6nk717fhb5z8t" }
Write-Host "Package family: $family"

Write-Host "Exempting UWP loopback isolation (CheckNetIsolation LoopbackExempt -a -n=$family) ..."
# Without this, a sandboxed UWP app cannot open connections to 127.0.0.1.
CheckNetIsolation LoopbackExempt -a -n=$family | Out-Null
Write-Host "  done (the client can now reach the local Radon server)."

if (-not $NoBaseUrl) {
  $cfg = Join-Path $ClientDir "ClientSettings\ClientAppSettings.json"
  if (Test-Path $cfg) {
    $json = Get-Content $cfg -Raw | ConvertFrom-Json
    $json | Add-Member -NotePropertyName "BaseUrl" -NotePropertyValue $BaseUrl -Force
    $json | ConvertTo-Json -Compress | Set-Content -Path $cfg -Encoding UTF8
    Write-Host "Set client BaseUrl -> $BaseUrl (ClientSettings/ClientAppSettings.json)"
    Write-Host "  This makes the client talk to Radon over HTTP, avoiding the HTTPS cert issue."
  } else {
    Write-Warning "ClientSettings/ClientAppSettings.json not found; could not set BaseUrl."
  }
}

Write-Host ""
Write-Host "Installed. To launch: .\xbox\launch-xbox.ps1"
Write-Host "Then start Radon's web server (start-web.ps1) and game server (startServer.bat)."
