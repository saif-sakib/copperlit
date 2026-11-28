param(
  [switch]$Release,
  [switch]$FromSource,
  [switch]$DesktopShortcut
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$Repo = "Saif-Sakib/upsolve_tracker"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\Copperlit"
$ExePath = Join-Path $InstallDir "copperlit.exe"
$LegacyExePath = Join-Path $env:LOCALAPPDATA "Programs\UpsolveTracker\upsolve-tracker.exe"

$ScriptDir = $PSScriptRoot
if (-not $ScriptDir -and $MyInvocation.MyCommand.Path) {
  $ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
}
$HasLocalSource = $ScriptDir -and (Test-Path (Join-Path $ScriptDir "desktop\main.go"))

if ($FromSource -and $Release) {
  throw "Specify either -FromSource or -Release, not both."
}

if ($FromSource) {
  $Mode = "source"
} elseif ($Release) {
  $Mode = "release"
} elseif ($HasLocalSource) {
  $Mode = "source"
} else {
  $Mode = "release"
}

$ArchRaw = $env:PROCESSOR_ARCHITEW6432
if (-not $ArchRaw) {
  $ArchRaw = $env:PROCESSOR_ARCHITECTURE
}
try {
  $RuntimeArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
  if ($RuntimeArch) {
    $ArchRaw = $RuntimeArch
  }
} catch {
}

if ($ArchRaw -match "ARM64") {
  $GoArch = "arm64"
  $Asset = "copperlit-windows-arm64.exe"
} else {
  $GoArch = "amd64"
  $Asset = "copperlit-windows-amd64.exe"
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

if ($Mode -eq "source") {
  if (-not $HasLocalSource) {
    throw "Cannot build from source: desktop/main.go not found next to install.ps1."
  }
  foreach ($cmd in @("go", "node", "npm")) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
      throw "'$cmd' is required to build from source."
    }
  }

  Write-Host "==> Building frontend..."
  Push-Location (Join-Path $ScriptDir "desktop\frontend")
  try {
    if (-not (Test-Path "node_modules")) {
      npm install
      if ($LASTEXITCODE -ne 0) { throw "npm install failed" }
    }
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
  } finally {
    Pop-Location
  }

  Write-Host "==> Generating Windows icon & manifest resources (${GoArch})..."
  Push-Location (Join-Path $ScriptDir "desktop")
  try {
    go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch $GoArch
    if ($LASTEXITCODE -ne 0) { throw "go-winres failed" }

    Write-Host "==> Compiling native copperlit.exe (${GoArch})..."
    Get-Process -Name "copperlit" -ErrorAction SilentlyContinue | Stop-Process -Force
    Start-Sleep -Milliseconds 300
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $GoArch
    go build -tags "desktop,production" -ldflags="-s -w -H=windowsgui" -o $ExePath .
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
  } finally {
    Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $ScriptDir "desktop\rsrc_windows_*.syso")
    Pop-Location
  }
} else {
  [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
  $Headers = @{ "User-Agent" = "copperlit-installer" }
  $ApiUrl = "https://api.github.com/repos/$Repo/releases/latest"

  Write-Host "==> Fetching latest release metadata from GitHub ($Repo)..."
  $ReleaseData = Invoke-RestMethod -Uri $ApiUrl -Headers $Headers
  $MatchedAsset = $ReleaseData.assets | Where-Object { $_.name -eq $Asset } | Select-Object -First 1
  if (-not $MatchedAsset) {
    throw "Could not find release asset '$Asset' in $Repo."
  }

  $TmpExe = "$ExePath.tmp"
  Write-Host "==> Downloading $Asset..."
  Invoke-WebRequest -Uri $MatchedAsset.browser_download_url -OutFile $TmpExe -Headers $Headers
  Get-Process -Name "copperlit" -ErrorAction SilentlyContinue | Stop-Process -Force
  Start-Sleep -Milliseconds 300
  Move-Item -Force $TmpExe $ExePath
}

$Shell = New-Object -ComObject WScript.Shell

function Set-CopperlitShortcut([string]$Path) {
  $Shortcut = $Shell.CreateShortcut($Path)
  $Shortcut.TargetPath = $ExePath
  $Shortcut.WorkingDirectory = $InstallDir
  $Shortcut.IconLocation = "$ExePath,0"
  $Shortcut.Description = "Copperlit daily planner and focus timer"
  $Shortcut.Save()
}

function Test-LegacyShortcut([string]$Path) {
  return (Test-Path -LiteralPath $Path) -and ($Shell.CreateShortcut($Path).TargetPath -eq $LegacyExePath)
}

$StartMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
New-Item -ItemType Directory -Force -Path $StartMenuDir | Out-Null
Set-CopperlitShortcut (Join-Path $StartMenuDir "Copperlit.lnk")
$LegacyStart = Join-Path $StartMenuDir "Upsolve Tracker.lnk"
if (Test-LegacyShortcut $LegacyStart) {
  Remove-Item -LiteralPath $LegacyStart
}

$DesktopDir = [Environment]::GetFolderPath("Desktop")
if ($DesktopDir) {
  $LegacyDesktop = Join-Path $DesktopDir "Upsolve Tracker.lnk"
  $UpgradeDesktopShortcut = Test-LegacyShortcut $LegacyDesktop
  if ($DesktopShortcut -or $UpgradeDesktopShortcut) {
    Set-CopperlitShortcut (Join-Path $DesktopDir "Copperlit.lnk")
  }
  if ($UpgradeDesktopShortcut) {
    Remove-Item -LiteralPath $LegacyDesktop
  }
}

$WebView2Keys = @(
  "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
  "HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}",
  "HKCU:\Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
)
$HasWebView2 = $false
foreach ($Key in $WebView2Keys) {
  if (Test-Path $Key) {
    $Prop = (Get-ItemProperty -Path $Key -ErrorAction SilentlyContinue).pv
    if ($Prop -and $Prop -ne "0.0.0.0") {
      $HasWebView2 = $true
      break
    }
  }
}

Write-Host "==> Installed successfully!"
Write-Host "    Binary:     $ExePath"
Write-Host "    Start Menu: $(Join-Path $StartMenuDir 'Copperlit.lnk')"
if (Get-Process -Name "upsolve-tracker" -ErrorAction SilentlyContinue) {
  Write-Host "Quit the running planner from its tray before opening Copperlit."
}
if (-not $HasWebView2) {
  Write-Warning "Microsoft Edge WebView2 Runtime was not detected in the registry."
  Write-Warning "Download the Evergreen Runtime if needed: https://developer.microsoft.com/en-us/microsoft-edge/webview2/"
}
