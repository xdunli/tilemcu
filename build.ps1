param(
    [switch]$Run,
    [switch]$Headless,
    [int]$Port = 17890,
    [switch]$SkipWeb,
    [string]$Version = "0.0.2"
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"

function Stop-RunningTileMCU {
    $procs = Get-Process -Name "tilemcu" -ErrorAction SilentlyContinue
    if ($procs) {
        $procs | Stop-Process -Force -ErrorAction SilentlyContinue
        Start-Sleep -Milliseconds 350
    }
}

if (-not $SkipWeb) {
    Write-Host "构建 TileMCU 浏览器版（GOOS=js GOARCH=wasm）..."
    $webDir = Join-Path $PSScriptRoot "web"
    New-Item -ItemType Directory -Force -Path $webDir | Out-Null
    $oldGOOS = $env:GOOS; $oldGOARCH = $env:GOARCH
    $env:GOOS = "js"; $env:GOARCH = "wasm"
    try {
        go build -trimpath -ldflags "-s -w -X github.com/egoist/mygo.production=1" -o (Join-Path $webDir "tilemcu.wasm") .
        if ($LASTEXITCODE -ne 0) { throw "WebAssembly 构建失败" }
    } finally {
        if ($null -eq $oldGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $oldGOOS }
        if ($null -eq $oldGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $oldGOARCH }
    }
    $goroot = (& go env GOROOT).Trim()
    $loader = Join-Path $goroot "lib\wasm\wasm_exec.js"
    if (-not (Test-Path $loader)) { $loader = Join-Path $goroot "misc\wasm\wasm_exec.js" }
    if (-not (Test-Path $loader)) { throw "找不到 Go 的 wasm_exec.js（GOROOT=$goroot）" }
    Copy-Item -Force $loader (Join-Path $webDir "wasm_exec.js")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\web_index.html") (Join-Path $webDir "index.html")
    $indexPath = Join-Path $webDir "index.html"
    $wasmBytes = (Get-Item (Join-Path $webDir "tilemcu.wasm")).Length
    $indexHtml = [System.IO.File]::ReadAllText($indexPath)
    $indexHtml = $indexHtml.Replace("__TILEMCU_WASM_BYTES__", [string]$wasmBytes)
    [System.IO.File]::WriteAllText($indexPath, $indexHtml, [System.Text.UTF8Encoding]::new($false))
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon.svg") (Join-Path $webDir "icon.svg")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon.png") (Join-Path $webDir "icon.png")
    Write-Host "浏览器版已生成：$webDir"
}

Stop-RunningTileMCU

# -H=windowsgui keeps the app a pure GUI process (no console window, proper
# taskbar/window icon), -s -w trims debug tables from the release binary.
$desktopLdflags = "-H=windowsgui -s -w"
if ($Version) {
    if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw "版本号格式应为 主版本.次版本.修订号，例如 0.0.1" }
    $desktopLdflags += " -X main.appVersion=$Version"
}
go build -ldflags $desktopLdflags -o tilemcu.exe .
if ($LASTEXITCODE -ne 0) {
    Write-Host "构建失败：若 tilemcu.exe 正在运行，请先关闭后再构建。"
    exit $LASTEXITCODE
}

if ($Headless) {
    Start-Process -FilePath (Join-Path $PSScriptRoot "tilemcu.exe") -ArgumentList "--headless", "--port", "$Port", "--web-dir", (Join-Path $PSScriptRoot "web") -WorkingDirectory $PSScriptRoot
    Write-Host "TileMCU 无头服务已启动：http://127.0.0.1:$Port/"
} elseif ($Run) {
    Start-Process -FilePath (Join-Path $PSScriptRoot "tilemcu.exe") -WorkingDirectory $PSScriptRoot
}