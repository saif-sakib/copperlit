param(
  [switch]$Release,
  [switch]$FromSource,
  [switch]$DesktopShortcut
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$Repo = "Saif-Sakib/upsolve_tracker"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\UpsolveTracker"
$ExePath = Join-Path $InstallDir "upsolve-tracker.exe"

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
  $Asset = "upsolve-tracker-windows-arm64.exe"
} else {
  $GoArch = "amd64"
  $Asset = "upsolve-tracker-windows-amd64.exe"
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

    Write-Host "==> Compiling native upsolve-tracker.exe (${GoArch})..."
    Get-Process -Name "upsolve-tracker" -ErrorAction SilentlyContinue | Stop-Process -Force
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
  $Headers = @{ "User-Agent" = "upsolve-tracker-installer" }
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
  Get-Process -Name "upsolve-tracker" -ErrorAction SilentlyContinue | Stop-Process -Force
  Start-Sleep -Milliseconds 300
  Move-Item -Force $TmpExe $ExePath
}

$Shell = New-Object -ComObject WScript.Shell

$StartMenuDir = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs"
New-Item -ItemType Directory -Force -Path $StartMenuDir | Out-Null
$StartShortcut = $Shell.CreateShortcut((Join-Path $StartMenuDir "Upsolve Tracker.lnk"))
$StartShortcut.TargetPath = $ExePath
$StartShortcut.WorkingDirectory = $InstallDir
$StartShortcut.IconLocation = "$ExePath,0"
$StartShortcut.Description = "Codeforces & Vjudge Upsolve Tracker"
$StartShortcut.Save()

if ($DesktopShortcut) {
  $DesktopDir = [Environment]::GetFolderPath("Desktop")
  $DeskShortcut = $Shell.CreateShortcut((Join-Path $DesktopDir "Upsolve Tracker.lnk"))
  $DeskShortcut.TargetPath = $ExePath
  $DeskShortcut.WorkingDirectory = $InstallDir
  $DeskShortcut.IconLocation = "$ExePath,0"
  $DeskShortcut.Description = "Codeforces & Vjudge Upsolve Tracker"
  $DeskShortcut.Save()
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
Write-Host "    Start Menu: $(Join-Path $StartMenuDir 'Upsolve Tracker.lnk')"
if (-not $HasWebView2) {
  Write-Warning "Microsoft Edge WebView2 Runtime was not detected in the registry."
  Write-Warning "Download the Evergreen Runtime if needed: https://developer.microsoft.com/en-us/microsoft-edge/webview2/"
}
