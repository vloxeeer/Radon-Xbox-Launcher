# xbox/setup-xbox.ps1
# Prepares the Xbox One frontend + game server from the vendor zips:
#   vendor/XboxClient2016.zip -> Client\XboxClient\   (the UWP frontend)
#   vendor/RCCService.zip     -> Server\              (Radon's game server, lifted)
#
# Radon expects Server\RCCService.exe at the repo root, while RCCService.zip wraps
# everything in an RCCService\ folder -- so the server is extracted to a staging
# folder and its contents moved up one level into Server\.
#
# If a zip is missing it is downloaded from the project's Google Drive folder
# (public links; see XBOX-README.md). The extracted Client\ and Server\ trees are
# git-ignored Roblox binaries: the zips in vendor\ are the local source of truth.
#
# Usage:
#   .\xbox\setup-xbox.ps1
#   .\xbox\setup-xbox.ps1 -Force            # re-extract even if present
#   .\xbox\setup-xbox.ps1 -SkipServer       # only prepare the Xbox client
#   .\xbox\setup-xbox.ps1 -SkipXboxClient   # only prepare the RCC server
param(
  [switch]$Force,
  [switch]$SkipXboxClient,
  [switch]$SkipServer
)

$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
$vendor = Join-Path $root "vendor"
$clientDir = Join-Path $root "Client"
$serverDir = Join-Path $root "Server"

# Google Drive file ids (ReleaseTesting folder) -- see XBOX-README.md.
$drive = @{
  "XboxClient2016.zip" = "18SXEEWfnwz-qrPzHVNuiFDksfAlq6a1P"
  "RCCService.zip"     = "1KV34uejYQhIIHnAOUKbgvaiUwY17zSN6"
}

function Get-VendorZip([string]$Name) {
  $p = Join-Path $vendor $Name
  if (Test-Path $p) { return $p }
  New-Item -ItemType Directory -Force -Path $vendor | Out-Null
  $url = "https://drive.usercontent.google.com/download?id=$($drive[$Name])&export=download&confirm=t"
  Write-Host "Downloading $Name from Google Drive ..."
  Invoke-WebRequest -Uri $url -OutFile $p -UseBasicParsing
  if (-not (Test-Path $p)) { throw "download failed: $Name (manual link: $url)" }
  return $p
}

if (-not $SkipXboxClient) {
  $manifest = Join-Path $clientDir "XboxClient\AppxManifest.xml"
  if ((Test-Path $manifest) -and -not $Force) {
    Write-Host "Xbox client already extracted ($manifest) -- use -Force to redo."
  } else {
    $zip = Get-VendorZip "XboxClient2016.zip"
    New-Item -ItemType Directory -Force -Path $clientDir | Out-Null
    Write-Host "Extracting XboxClient2016.zip -> $clientDir ..."
    Expand-Archive -LiteralPath $zip -DestinationPath $clientDir -Force
    Write-Host "  Xbox client ready: $manifest"
  }
}

if (-not $SkipServer) {
  $rccExe = Join-Path $serverDir "RCCService.exe"
  if ((Test-Path $rccExe) -and -not $Force) {
    Write-Host "RCC server already extracted ($rccExe) -- use -Force to redo."
  } else {
    $zip = Get-VendorZip "RCCService.zip"
    $staging = Join-Path $vendor "_rcc-staging"
    if (Test-Path $staging) { Remove-Item $staging -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $staging, $serverDir | Out-Null
    Write-Host "Extracting RCCService.zip -> $serverDir ..."
    Expand-Archive -LiteralPath $zip -DestinationPath $staging -Force
    $inner = Join-Path $staging "RCCService"
    if (-not (Test-Path $inner)) { $inner = $staging }
    Copy-Item -Path (Join-Path $inner "*") -Destination $serverDir -Recurse -Force
    Remove-Item $staging -Recurse -Force
    Write-Host "  RCC server ready: $rccExe"
  }
}

Write-Host ""
Write-Host "Next steps (see XBOX-README.md):"
Write-Host "  1. .\xbox\install-xbox-client.ps1   (register the UWP package, loopback exempt)"
Write-Host "  2. Start Radon's web server and game server (start-web.ps1 / startServer.bat)"
Write-Host "  3. .\xbox\launch-xbox.ps1"
