#!/usr/bin/env bash
# xbox/setup-xbox.sh -- prepares the Xbox One frontend + game server from the vendor zips:
#   vendor/XboxClient2016.zip -> Client/XboxClient/   (the UWP frontend)
#   vendor/RCCService.zip     -> Server/              (Radon's game server, lifted)
#
# Radon expects Server/RCCService.exe at the repo root, while RCCService.zip wraps
# everything in an RCCService/ folder -- so the server is extracted to a staging
# folder and its contents moved up one level into Server/.
#
# If a zip is missing it is downloaded from the project's Google Drive folder
# (public links; see XBOX-README.md). The extracted Client/ and Server/ trees are
# git-ignored Roblox binaries: the zips in vendor/ are the local source of truth.
#
# Usage:
#   ./xbox/setup-xbox.sh [--force] [--skip-xbox] [--skip-server]
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(dirname "$HERE")"
VENDOR="$ROOT/vendor"
FORCE=0; SKIP_XBOX=0; SKIP_SERVER=0
for arg in "$@"; do
  case "$arg" in
    --force) FORCE=1 ;;
    --skip-xbox) SKIP_XBOX=1 ;;
    --skip-server) SKIP_SERVER=1 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

# Google Drive file ids (ReleaseTesting folder) -- see XBOX-README.md.
XBOX_ID="18SXEEWfnwz-qrPzHVNuiFDksfAlq6a1P"
RCC_ID="1KV34uejYQhIIHnAOUKbgvaiUwY17zSN6"

get_zip() { # name id -> prints path
  local name="$1" id="$2" p="$VENDOR/$1"
  if [ -f "$p" ]; then echo "$p"; return; fi
  mkdir -p "$VENDOR"
  local url="https://drive.usercontent.google.com/download?id=$id&export=download&confirm=t"
  echo "Downloading $name from Google Drive ..."
  curl -L --fail -o "$p" "$url"
  echo "$p"
}

if [ "$SKIP_XBOX" -eq 0 ]; then
  MANIFEST="$ROOT/Client/XboxClient/AppxManifest.xml"
  if [ -f "$MANIFEST" ] && [ "$FORCE" -eq 0 ]; then
    echo "Xbox client already extracted ($MANIFEST) -- use --force to redo."
  else
    ZIP="$(get_zip XboxClient2016.zip "$XBOX_ID")"
    echo "Extracting XboxClient2016.zip -> $ROOT/Client ..."
    mkdir -p "$ROOT/Client"
    unzip -o -q "$ZIP" -d "$ROOT/Client"
    echo "  Xbox client ready: $MANIFEST"
  fi
fi

if [ "$SKIP_SERVER" -eq 0 ]; then
  RCC_EXE="$ROOT/Server/RCCService.exe"
  if [ -f "$RCC_EXE" ] && [ "$FORCE" -eq 0 ]; then
    echo "Server already extracted ($RCC_EXE) -- use --force to redo."
  else
    ZIP="$(get_zip RCCService.zip "$RCC_ID")"
    STAGING="$(mktemp -d)"
    echo "Extracting RCCService.zip -> $ROOT/Server ..."
    unzip -o -q "$ZIP" -d "$STAGING"
    mkdir -p "$ROOT/Server"
    if [ -d "$STAGING/RCCService" ]; then
      cp -r "$STAGING/RCCService/." "$ROOT/Server/"
    else
      cp -r "$STAGING/." "$ROOT/Server/"
    fi
    rm -rf "$STAGING"
    echo "  RCC server ready: $RCC_EXE"
  fi
fi

echo
echo "Next steps (see XBOX-README.md):"
echo "  Windows: xbox\\setup-hosts.ps1 (admin), xbox\\install-xbox-client.ps1, then launch."
echo "  Any OS : python3 xbox/dns-redirect.py  (then point the client machine's DNS at it)"
