param(
  [switch]$Release,
  [switch]$FromSource,
  [switch]$DesktopShortcut
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$Repo = "Saif-Sakib/copperlit"
if ($env:OS -ne "Windows_NT") {
  throw "This installer is for Windows. See https://github.com/$Repo#desktop-app-recommended for other platforms."
}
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

if ($ArchRaw -eq "ARM64") {
  $GoArch = "arm64"
  $Asset = "copperlit-windows-arm64.exe"
} elseif ($ArchRaw -match "^(AMD64|X64)$") {
  $GoArch = "amd64"
  $Asset = "copperlit-windows-amd64.exe"
} else {
  throw "Copperlit requires 64-bit Windows on an x64 or ARM64 processor."
}

if (Get-Process -Name "copperlit" -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $ExePath }) {
  throw "Quit Copperlit from the tray or the app menu before updating it."
}
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$StageDir = Join-Path $InstallDir ([Guid]::NewGuid().ToString())
$StagedExe = Join-Path $StageDir "copperlit.exe"
New-Item -ItemType Directory -Path $StageDir | Out-Null

try {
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
      npm ci
      if ($LASTEXITCODE -ne 0) { throw "npm ci failed" }
      npm run build
      if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
    } finally {
      Pop-Location
    }

    Write-Host "==> Generating Windows icon & manifest resources (${GoArch})..."
    $PreviousCGO = $env:CGO_ENABLED
    $PreviousOS = $env:GOOS
    $PreviousArch = $env:GOARCH
    Push-Location (Join-Path $ScriptDir "desktop")
    try {
      go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch $GoArch
      if ($LASTEXITCODE -ne 0) { throw "go-winres failed" }

      Write-Host "==> Compiling native copperlit.exe (${GoArch})..."
      $env:CGO_ENABLED = "0"
      $env:GOOS = "windows"
      $env:GOARCH = $GoArch
      go build -tags "desktop,production" -ldflags "-s -w -H=windowsgui" -o $StagedExe .
      if ($LASTEXITCODE -ne 0) { throw "go build failed" }
    } finally {
      $env:CGO_ENABLED = $PreviousCGO
      $env:GOOS = $PreviousOS
      $env:GOARCH = $PreviousArch
      Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $ScriptDir "desktop\rsrc_windows_*.syso")
      Pop-Location
    }
  } else {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $Headers = @{ "User-Agent" = "copperlit-installer" }
    $ApiUrl = "https://api.github.com/repos/$Repo/releases/latest"
    Write-Host "==> Fetching latest release metadata from GitHub ($Repo)..."
    try {
      $ReleaseData = Invoke-RestMethod -Uri $ApiUrl -Headers $Headers
    } catch {
      throw "Could not fetch the latest Copperlit release. See https://github.com/$Repo/releases. $($_.Exception.Message)"
    }
    $MatchedAsset = $ReleaseData.assets | Where-Object { $_.name -eq $Asset } | Select-Object -First 1
    $ChecksumAsset = $ReleaseData.assets | Where-Object { $_.name -eq "SHA256SUMS.txt" } | Select-Object -First 1
    if (-not $MatchedAsset -or -not $ChecksumAsset) {
      throw "The latest release is missing '$Asset' or its checksums."
    }

    $Checksums = Join-Path $StageDir "SHA256SUMS.txt"
    Invoke-WebRequest -Uri $ChecksumAsset.browser_download_url -OutFile $Checksums -Headers $Headers -UseBasicParsing
    $Pattern = '^([a-fA-F0-9]{64}) [ *]' + [Regex]::Escape($Asset) + '$'
    $ExpectedHashes = @(Get-Content -LiteralPath $Checksums | ForEach-Object {
      if ($_ -match $Pattern) { $Matches[1] }
    })
    if ($ExpectedHashes.Count -ne 1) {
      throw "The release lacks a valid checksum for '$Asset'."
    }
    Write-Host "==> Downloading $Asset..."
    Invoke-WebRequest -Uri $MatchedAsset.browser_download_url -OutFile $StagedExe -Headers $Headers -UseBasicParsing
    if ((Get-FileHash -LiteralPath $StagedExe -Algorithm SHA256).Hash -ne $ExpectedHashes[0]) {
      throw "The release download failed checksum verification. Download the current release again."
    }
  }

  if (Test-Path -LiteralPath $ExePath) {
    [System.IO.File]::Replace($StagedExe, $ExePath, (Join-Path $StageDir "previous.exe"))
  } else {
    [System.IO.File]::Move($StagedExe, $ExePath)
  }
} finally {
  Remove-Item -LiteralPath $StageDir -Recurse -Force -ErrorAction SilentlyContinue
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
