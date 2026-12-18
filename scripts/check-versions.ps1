# scripts/check-versions.ps1
# Validates that the application version is synchronized across all configuration files.

$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$repoRoot = Split-Path -Parent $scriptDir

# 1. internal/updater/updater.go
$updaterPath = Join-Path $repoRoot "internal/updater/updater.go"
$updaterContent = Get-Content $updaterPath -Raw
if ($updaterContent -match 'CurrentVersion\s*=\s*"([^"]+)"') {
    $verUpdater = $matches[1].TrimStart("v").Trim()
} else {
    Write-Error "Could not find CurrentVersion in $updaterPath"
    exit 1
}

# 2. frontend/package.json (or package.json)
$pkgPath = Join-Path $repoRoot "frontend/package.json"
if (-not (Test-Path $pkgPath)) {
    $pkgPath = Join-Path $repoRoot "package.json"
}
$pkgJson = Get-Content $pkgPath -Raw | ConvertFrom-Json
$verPkg = $pkgJson.version.TrimStart("v").Trim()

# 3. wails.json
$wailsPath = Join-Path $repoRoot "wails.json"
$wailsJson = Get-Content $wailsPath -Raw | ConvertFrom-Json
$verWails = ""
if ($wailsJson.version) {
    $verWails = $wailsJson.version
} elseif ($wailsJson.info -and $wailsJson.info.productVersion) {
    $verWails = $wailsJson.info.productVersion
}
$verWails = $verWails.TrimStart("v").Trim()

# 4. android/app/build.gradle.kts
$androidGradlePath = Join-Path $repoRoot "android/app/build.gradle.kts"
$androidGradleContent = Get-Content $androidGradlePath -Raw
if ($androidGradleContent -match 'versionName\s*=\s*(?:.*\?:\s*)?"([^"]+)"') {
    $verAndroid = $matches[1].TrimStart("v").Trim()
} else {
    Write-Error "Could not find versionName in $androidGradlePath"
    exit 1
}

# 5. ios/project.yml
$iosProjectPath = Join-Path $repoRoot "ios/project.yml"
$iosProjectContent = Get-Content $iosProjectPath -Raw
if ($iosProjectContent -match 'MARKETING_VERSION:\s*"?([^"\r\n]+)"?') {
    $verIos = $matches[1].TrimStart("v").Trim()
} else {
    Write-Error "Could not find MARKETING_VERSION in $iosProjectPath"
    exit 1
}

Write-Host "Checking application versions:"
Write-Host "  internal/updater/updater.go  : $verUpdater"
Write-Host "  frontend/package.json        : $verPkg"
Write-Host "  wails.json                   : $verWails"
Write-Host "  android/app/build.gradle.kts : $verAndroid"
Write-Host "  ios/project.yml              : $verIos"

if ($verUpdater -ne $verPkg -or $verUpdater -ne $verWails -or $verUpdater -ne $verAndroid -or $verUpdater -ne $verIos) {
    Write-Error "Version mismatch! All versions must be synchronized across internal/updater/updater.go, package.json, wails.json, android/app/build.gradle.kts, and ios/project.yml."
    exit 1
}

Write-Host "[OK] Versions are properly synchronized: $verUpdater"
