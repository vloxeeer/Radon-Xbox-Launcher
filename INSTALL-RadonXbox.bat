@echo off
title Radon Xbox - Installer
REM Double-click this file. It sets EVERYTHING up by itself:
REM   Node.js check, extract Xbox client + RCC, hosts redirect to Radon,
REM   register the UWP client, loopback exemption, BaseUrl, desktop shortcut.
REM Afterwards just open the "Radon Xbox" shortcut on the Desktop and play.
cd /d "%~dp0"
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0xbox\install-all.ps1" %*
if errorlevel 1 pause
