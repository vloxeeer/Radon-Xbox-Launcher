# xbox/play-radon-xbox.ps1
# One-click play (fallback launcher when RadonXbox.exe is absent; the exe's
# --play mode does the same). It makes sure Radon's always-on server (web +
# game servers, startServer.bat) is running, waits until the web server
# answers, then opens the Xbox One client -- which is pointed at Radon only
# (hosts + BaseUrl from the installer), so the player lands exclusively on
# Radon-hosted games.
#
#   .\xbox\play-radon-xbox.ps1          # start servers if needed, open client
#   .\xbox\play-radon-xbox.ps1 -Stop    # stop Radon's servers (web + games)
#
# If the client is not installed yet it says so and points at the installer
# (INSTALL-RadonXbox.bat) instead of failing silently.
[CmdletBinding()]
param(
  [switch]$Stop
)

$ErrorActionPreference = "Continue"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
try { $Host.UI.RawUI.WindowTitle = "Radon Xbox" } catch { }

function Test-PidFile([string]$File) {
  if (-not (Test-Path -LiteralPath $File)) { return $false }
  try {
    $procId = [int]((Get-Content -LiteralPath $File -Raw).Trim())
    $p = Get-Process -Id $procId -ErrorAction Stop
    return $p.ProcessName -eq "node"
  } catch { return $false }
}

function Stop-ByPidFile([string]$File, [string]$Label) {
  if (-not (Test-Path -LiteralPath $File)) { return }
  try {
    $procId = [int]((Get-Content -LiteralPath $File -Raw).Trim())
    if (Get-Process -Id $procId -ErrorAction SilentlyContinue) {
      & taskkill.exe /PID $procId /T /F | Out-Null
      Write-Host "Stopped: $Label"
    }
  } catch { }
  Remove-Item -LiteralPath $File -Force -ErrorAction SilentlyContinue
}

if ($Stop) {
  Write-Host "Stopping Radon servers..."
  # Dedicated first: its tree takes the web server and running games with it.
  Stop-ByPidFile (Join-Path $root "Webserver\node\dedicated.pid") "Radon game server"
  Stop-ByPidFile (Join-Path $root "Webserver\node\server.pid") "Radon web server"
  Write-Host "Radon servers stopped."
  Start-Sleep -Seconds 2
  return
}

Write-Host "Radon Xbox: launching..." -ForegroundColor Green

# --- Xbox client installed? -----------------------------------------------------
$pkg = Get-AppxPackage -Name "roblox" -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $pkg) {
  Write-Host ""
  Write-Host "The Xbox client is not installed yet." -ForegroundColor Yellow
  Write-Host "Run the installer: double-click INSTALL-RadonXbox.bat in the project folder."
  Write-Host "It does everything in about a minute."
  Read-Host "`nPress Enter to close"
  return
}

# --- Hosts redirect present? (warning only; the installer sets it) -------------
$hostsFile = "$env:SystemRoot\System32\drivers\etc\hosts"
$hostsText = ""
try { $hostsText = Get-Content -LiteralPath $hostsFile -Raw } catch { }
if ($hostsText -notmatch "api\.roblox\.com") {
  Write-Host ""
  Write-Host "Warning: no roblox.com -> Radon redirect in hosts." -ForegroundColor Yellow
  Write-Host "If the client cannot connect, run the installer again: INSTALL-RadonXbox.bat"
}

# --- Radon always-on server (web + games) ---------------------------------------
$dedicatedPidFile = Join-Path $root "Webserver\node\dedicated.pid"
if (Test-PidFile $dedicatedPidFile) {
  Write-Host "Radon server is already running."
} else {
  Write-Host "Starting Radon servers in the background (web + games)..."
  Start-Process -FilePath (Join-Path $root "startServer.bat") -WorkingDirectory $root -WindowStyle Minimized
}

# --- Wait until the web server answers ------------------------------------------
Write-Host "Waiting for Radon to respond..."
$deadline = (Get-Date).AddSeconds(30)
$webUp = $false
while ((Get-Date) -lt $deadline) {
  try {
    $null = Invoke-WebRequest -Uri "http://127.0.0.1/" -UseBasicParsing -TimeoutSec 3
    $webUp = $true
    break
  } catch {
    # Any HTTP response (even 404) means something of ours is listening.
    if ($_.Exception -and $_.Exception.Response) { $webUp = $true; break }
    Start-Sleep -Seconds 1
  }
}

if (-not $webUp) {
  Write-Host ""
  Write-Host "The Radon web server did not answer within 30 seconds." -ForegroundColor Yellow
  Write-Host "Check:"
  Write-Host "  - Node.js installed? (LTS from https://nodejs.org/en/download)"
  Write-Host "  - port 80 free? (run killWeb.bat)"
  Write-Host "  - server log: Webserver\node\logs\dedicated.log"
  Read-Host "`nPress Enter to close"
  return
}

# --- Open the Xbox client ---------------------------------------------------------
Write-Host "Radon is up. Opening the Xbox client - you are on Radon servers!"
& (Join-Path $PSScriptRoot "launch-xbox.ps1")
Write-Host ""
Write-Host "Done! Radon servers keep running in a minimized window, and the game opens in the Xbox client."
Write-Host "This window closes by itself..."
Start-Sleep -Seconds 2
