# xbox/launch-xbox.ps1
# Launches the registered Xbox One Roblox client (UWP AppUserModelID roblox!RobloxClient0).
#
# Usage:
#   .\xbox\launch-xbox.ps1
#   .\xbox\launch-xbox.ps1 -JoinUrl "http://127.0.0.1/games/123"   # also open a game page
param(
  [string]$JoinUrl = ""
)

$appId = "roblox!RobloxClient0"

# Locate the package family name (for a sanity check / future use).
$pkg = Get-AppxPackage -Name "roblox" -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $pkg) {
  Write-Error "Xbox client not installed. Run .\xbox\install-xbox-client.ps1 first."
  exit 1
}
Write-Host "Launching $appId (package $($pkg.PackageFamilyName)) ..."
# shell:appsFolder is the supported way to launch a UWP app by AppUserModelID.
Start-Process "explorer.exe" -ArgumentList "shell:appsFolder\$appId"

if ($JoinUrl) {
  Write-Host "Opening join page: $JoinUrl"
  Start-Process $JoinUrl
}
