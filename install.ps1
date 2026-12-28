# 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
# ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
<#
.SYNOPSIS
  ZeroRoute one-line installer for Windows: downloads the latest release
  .exe from GitHub, installs it, and prints next steps.

.DESCRIPTION
  Run in PowerShell (no admin needed):

    irm https://raw.githubusercontent.com/opixxme/zeroroute/main/install.ps1 | iex

  Optional overrides (set before piping, or pass when saved locally):

    $env:VERSION = "v1.9.2"   # default: latest
    $env:BINDIR  = "C:\Tools" # default for new installs: $env:LOCALAPPDATA\ZeroRoute
#>
[CmdletBinding()]
param(
  [string]$Version = $env:VERSION,
  [string]$InstallDir = $env:BINDIR
)

$ErrorActionPreference = 'Stop'

$Repo = 'opixxme/zeroroute'
if ([string]::IsNullOrWhiteSpace($Version)) { $Version = 'latest' }
# The install DIRECTORY keeps the pre-rename name on purpose: every install
# that predates the rebrand already has it on the user PATH, and moving the
# binary to a new directory would leave that PATH entry pointing at the old
# (now stale) exe. Only the installed FILE name changed to zrouterx.exe.
if ([string]::IsNullOrWhiteSpace($InstallDir)) {
  $InstallDir = Join-Path $env:LOCALAPPDATA '9routerx'
  if (-not (Test-Path $InstallDir)) { $InstallDir = Join-Path $env:LOCALAPPDATA 'ZeroRoute' }
}

function Write-Info($msg) { Write-Host "[ZeroRoute] $msg" -ForegroundColor Green }

# Windows release asset is amd64-only; refuse ARM with a clear message.
$arch = $env:PROCESSOR_ARCHITECTURE
if ($arch -ne 'AMD64') {
  throw "Unsupported architecture: $arch (Windows asset is amd64-only; see https://github.com/$Repo/releases/latest)"
}

$Asset = 'zrouterx-windows-amd64.exe'
# Keep pinned releases and existing service paths working.
if ($Version -eq 'latest') {
  $Url = "https://github.com/$Repo/releases/latest/download/$Asset"
} else {
  $Url = "https://github.com/$Repo/releases/download/$Version/$Asset"
}

# Refuse running current and historical gateways before writing files.
# Keep 9routerx and 9router-go as compatibility identities, not product branding.
if (Get-Process -Name 'zeroroute', 'zrouterx', '9routerx', ('9router' + '-go') -ErrorAction SilentlyContinue) {
  throw 'The gateway is currently running. Stop it first, then re-run the installer.'
}

if (-not (Test-Path $InstallDir)) {
  New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
}
$Dest = Join-Path $InstallDir 'zrouterx.exe'
$Launcher = Join-Path $InstallDir 'zeroroute.cmd'
$Command = '@"%~dp0zrouterx.exe" %*'
if ((Test-Path (Join-Path $InstallDir 'zeroroute.exe')) -or ((Test-Path $Launcher) -and ((Get-Content -LiteralPath $Launcher -Raw).Trim() -cne $Command))) {
  throw "Conflicting ZeroRoute launcher in $InstallDir"
}
$Tmp = [IO.Path]::GetTempFileName()

Write-Info "downloading $Url ..."
try {
  Invoke-WebRequest -Uri $Url -OutFile $Tmp -UseBasicParsing
  Move-Item -Path $Tmp -Destination $Dest -Force
  if (-not (Test-Path $Launcher)) { Set-Content -LiteralPath $Launcher -Value $Command -Encoding Ascii }
} finally { Remove-Item -LiteralPath $Tmp -ErrorAction SilentlyContinue }

# Add install dir to the *user* PATH so `zeroroute` works in new terminals.
$currentUserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$newPath = $null
if ([string]::IsNullOrWhiteSpace($currentUserPath)) {
  $newPath = $InstallDir
} elseif ((($currentUserPath -split ';')) -notcontains $InstallDir) {
  $newPath = $currentUserPath.TrimEnd(';') + ';' + $InstallDir
}
if ($newPath) {
  [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
  Write-Info "added $InstallDir to your user PATH (restart the terminal to use it)"
}

Write-Info 'Start it with: zeroroute'
