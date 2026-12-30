param(
    [switch]$Run
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"

# -H=windowsgui keeps the app a pure GUI process (no console window, proper
# taskbar/window icon), -s -w trims debug tables from the release binary.
go build -ldflags "-H=windowsgui -s -w" -o tilemcu.exe .
if ($LASTEXITCODE -ne 0) {
    Write-Host "构建失败：若 tilemcu.exe 正在运行，请先关闭后再构建。"
    exit $LASTEXITCODE
}

if ($Run) {
    Start-Process -FilePath (Join-Path $PSScriptRoot "tilemcu.exe") -WorkingDirectory $PSScriptRoot
}