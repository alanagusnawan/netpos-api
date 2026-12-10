param(
    [switch]$Server,
    [string]$TargetDir = "C:\KasirPOS"
)

$ErrorActionPreference = "Stop"
$RootDir = Split-Path -Parent $PSScriptRoot
$Mode = if ($Server) { "server" } else { "desktop" }

Write-Host "==> Installing KasirPOS ($Mode mode) to $TargetDir..."

# 1. Install dependencies via winget
if (Get-Command winget -ErrorAction SilentlyContinue) {
    winget install --id PostgreSQL.PostgreSQL.15 --silent --accept-package-agreements --accept-source-agreements 2>$null
    winget install --id UB-Mannheim.TesseractOCR --silent --accept-package-agreements --accept-source-agreements 2>$null
}

# 2. Copy bundle to target directory
New-Item -ItemType Directory -Force -Path "$TargetDir\bin", "$TargetDir\models", "$TargetDir\logs", "$TargetDir\migrations" | Out-Null
Copy-Item -Force "$RootDir\bin\kasir-api.exe" "$TargetDir\bin\kasir-api.exe"
if (Test-Path "$RootDir\bin\kasir-tray.exe") {
    Copy-Item -Force "$RootDir\bin\kasir-tray.exe" "$TargetDir\bin\kasir-tray.exe"
}
if (Test-Path "$RootDir\models\mobilenetv3.onnx") {
    Copy-Item -Force "$RootDir\models\mobilenetv3.onnx" "$TargetDir\models\mobilenetv3.onnx"
}
if (!(Test-Path "$TargetDir\.env") -and (Test-Path "$RootDir\.env")) {
    Copy-Item -Force "$RootDir\.env" "$TargetDir\.env"
}
Copy-Item -Force "$RootDir\migrations\*" "$TargetDir\migrations\" -Recurse -ErrorAction SilentlyContinue

# 3. Auto-start configuration
if ($Server) {
    $Action = New-ScheduledTaskAction -Execute "$TargetDir\bin\kasir-api.exe" -WorkingDirectory $TargetDir
    $Trigger = New-ScheduledTaskTrigger -AtStartup
    Register-ScheduledTask -TaskName "KasirPOS-Server" -Action $Action -Trigger $Trigger -RunLevel Highest -Force | Out-Null
    Start-Process -FilePath "$TargetDir\bin\kasir-api.exe" -WorkingDirectory $TargetDir -WindowStyle Hidden
} else {
    $StartupDir = [Environment]::GetFolderPath("Startup")
    $WshShell = New-Object -ComObject WScript.Shell
    $Shortcut = $WshShell.CreateShortcut("$StartupDir\KasirPOS.lnk")
    $Shortcut.TargetPath = "$TargetDir\bin\kasir-tray.exe"
    $Shortcut.WorkingDirectory = $TargetDir
    $Shortcut.Save()
    Start-Process -FilePath "$TargetDir\bin\kasir-tray.exe" -WorkingDirectory $TargetDir
}

Write-Host "==> KasirPOS installed successfully at $TargetDir ($Mode mode)!"
