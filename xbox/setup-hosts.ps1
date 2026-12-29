# xbox/setup-hosts.ps1
# Adds/removes Windows hosts-file entries that point Roblox' hostnames at the
# Radon server. This is the "pc-uwp" alternative to running dns-redirect.py:
# edit the hosts file so the Xbox UWP client (which honours the system resolver)
# reaches Radon on 127.0.0.1 instead of Roblox.
#
# Run from an Administrator PowerShell:
#   .\xbox\setup-hosts.ps1                 # add 127.0.0.1 entries
#   .\xbox\setup-hosts.ps1 -TargetIP 10.0.0.5
#   .\xbox\setup-hosts.ps1 -Remove         # delete the entries we added
param(
  [string]$TargetIP = "127.0.0.1",
  [switch]$Remove
)

$hosts = @(
  "roblox.com", "www.roblox.com", "api.roblox.com", "auth.roblox.com", "users.roblox.com",
  "assetgame.roblox.com", "games.roblox.com", "gamepersistence.roblox.com",
  "accountsettings.roblox.com", "economy.roblox.com", "chat.roblox.com",
  "presence.roblox.com", "notifications.roblox.com", "develop.roblox.com",
  "setup.rbxcdn.com", "rbxcdn.com"
)

$file = "$env:SystemRoot\System32\drivers\etc\hosts"
$tag = "# xbox-radon"
if (-not (Test-Path $file)) { Write-Error "hosts file not found: $file"; exit 1 }

$lines = Get-Content $file
$existing = @{}
foreach ($h in $hosts) { $existing[$h] = $true }

if ($Remove) {
  $out = @()
  foreach ($l in $lines) {
    if ($l.Trim() -match "^$tag") { continue }           # drop our marker lines
    $keep = $true
    foreach ($h in $hosts) {
      if ($l -match "^\s*\d{1,3}(\.\d{1,3}){3}\s+$h\s*$") { $keep = $false; break }
    }
    if ($keep) { $out += $l }
  }
  Set-Content -Path $file -Value $out -Encoding ASCII
  Write-Host "Removed Xbox/Radon hosts entries."
  exit 0
}

# Add (idempotent): remove any stale entries first, then append.
$out = @()
foreach ($l in $lines) {
  $skip = $false
  if ($l.Trim() -match "^$tag") { $skip = $true }
  else { foreach ($h in $hosts) { if ($l -match "^\s*\d{1,3}(\.\d{1,3}){3}\s+$h\s*$") { $skip = $true; break } } }
  if (-not $skip) { $out += $l }
}
$out += $tag
foreach ($h in $hosts) { $out += "$TargetIP  $h  $tag" }
Set-Content -Path $file -Value $out -Encoding ASCII
Write-Host "Added Xbox/Radon hosts entries -> $TargetIP"
Write-Host "Remember to also register the appx and exempt loopback (see install-xbox-client.ps1)."
