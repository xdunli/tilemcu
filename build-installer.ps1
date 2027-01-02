param(
    [string]$Version = "0.0.6",
    [switch]$SkipBuild,
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64",
    [string]$OutputName = "",
    [string]$OutputDir = (Join-Path $PSScriptRoot "dist")
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
if (-not [System.IO.Path]::IsPathRooted($OutputDir)) {
    $OutputDir = Join-Path $PSScriptRoot $OutputDir
}
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"

if ($Version -notmatch '^(\d+)\.(\d+)\.(\d+)$') {
    throw "版本号格式应为 主版本.次版本.修订号，例如 0.0.1"
}
$viVersion = "$Version.0"

& (Join-Path $PSScriptRoot "scripts\build-resources.ps1") -Root $PSScriptRoot

if (-not $SkipBuild) {
    if ($Arch -eq "amd64") {
        & (Join-Path $PSScriptRoot "build.ps1") -SkipWeb -Version $Version
        if ($LASTEXITCODE -ne 0) { throw "桌面版构建失败" }
    } else {
        $oldGoos = $env:GOOS
        $oldGoarch = $env:GOARCH
        $oldCgo = $env:CGO_ENABLED
        try {
            $env:GOOS = "windows"
            $env:GOARCH = $Arch
            $env:CGO_ENABLED = "0"
            & go build -trimpath -ldflags "-s -w -H=windowsgui -X tilemcu/internal/app.appVersion=$Version" -o (Join-Path $PSScriptRoot "tilemcu.exe") .
            if ($LASTEXITCODE -ne 0) { throw "桌面版构建失败（windows/$Arch）" }
        } finally {
            if ($null -eq $oldGoos) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $oldGoos }
            if ($null -eq $oldGoarch) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $oldGoarch }
            if ($null -eq $oldCgo) { Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue } else { $env:CGO_ENABLED = $oldCgo }
        }
    }
}

$guiExe = Join-Path $PSScriptRoot "tilemcu.exe"
if (-not (Test-Path $guiExe)) { throw "缺少构建产物：$guiExe，请先运行 build.ps1" }
$resourcesDir = Join-Path $PSScriptRoot "resources"
if (-not (Test-Path (Join-Path $resourcesDir "manifest.json"))) { throw "缺少外部资源目录 $resourcesDir，请先运行 build.ps1 生成 resources/" }

function Find-MakeNSIS {
    if ($env:TILEMCU_MAKENSIS -and (Test-Path $env:TILEMCU_MAKENSIS)) { return $env:TILEMCU_MAKENSIS }
    if ($env:MAKENSIS -and (Test-Path $env:MAKENSIS)) { return $env:MAKENSIS }
    $cmd = Get-Command makensis -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $localTool = Join-Path $env:LOCALAPPDATA "TileMCU\tools\nsis-3.10\makensis.exe"
    if (Test-Path $localTool) { return $localTool }
    $common = @(
        "C:\Program Files (x86)\NSIS\makensis.exe",
        "C:\Program Files\NSIS\makensis.exe"
    )
    foreach ($p in $common) {
        if (Test-Path $p) { return $p }
    }
    return $null
}

$makensis = Find-MakeNSIS
if (-not $makensis) {
    Write-Host "未找到 NSIS，正在下载便携版 NSIS 3.10..."
    $toolsDir = Join-Path $env:LOCALAPPDATA "TileMCU\tools"
    $zip = Join-Path $toolsDir "nsis-3.10.zip"
    $extractRoot = Join-Path $toolsDir "nsis-extract"
    New-Item -ItemType Directory -Force -Path $toolsDir | Out-Null
    if (-not (Test-Path $zip)) {
        & curl.exe -L --fail --retry 2 -o $zip "https://sourceforge.net/projects/nsis/files/NSIS%203/3.10/nsis-3.10.zip/download"
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path $zip)) { throw "下载 NSIS 失败，请手动安装 NSIS 后重试" }
    }
    if (Test-Path $extractRoot) { Remove-Item -Recurse -Force $extractRoot }
    Expand-Archive -LiteralPath $zip -DestinationPath $extractRoot -Force
    $makensis = (Get-ChildItem $extractRoot -Recurse -Filter makensis.exe | Select-Object -First 1).FullName
    if (-not $makensis) { throw "解压 NSIS 后找不到 makensis.exe" }
    $nsisBin = Split-Path $makensis -Parent
    if ($nsisBin -ne (Join-Path $extractRoot "nsis-3.10")) {
        Move-Item $nsisBin (Join-Path $toolsDir "nsis-3.10") -Force
        $makensis = Join-Path $toolsDir "nsis-3.10\makensis.exe"
    } else {
        $target = Join-Path $toolsDir "nsis-3.10"
        if (Test-Path $target) { Remove-Item -Recurse -Force $target }
        Move-Item $nsisBin $target
        $makensis = Join-Path $target "makensis.exe"
    }
    Remove-Item -Recurse -Force $extractRoot -ErrorAction SilentlyContinue
    Write-Host "NSIS 已准备：$makensis"
}

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
if (-not $OutputName) {
    $OutputName = if ($Arch -eq "amd64") { "TileMCU-Setup-$Version.exe" } else { "TileMCU-Setup-$Version-$Arch.exe" }
}
$installerPath = Join-Path $OutputDir $OutputName
$resourceBytes = (Get-ChildItem -LiteralPath $resourcesDir -Recurse -File | Measure-Object Length -Sum).Sum
$sizeKB = [int]([Math]::Ceiling(((Get-Item $guiExe).Length + $resourceBytes) / 1024))
$archLabel = if ($Arch -eq "amd64") { "x64" } else { "arm64" }

$nsi = Join-Path $PSScriptRoot "installer\tilemcu.nsi"
& $makensis /V2 "/DAPP_VERSION=$Version" "/DVI_VERSION=$viVersion" "/DEST_SIZE_KB=$sizeKB" "/DOUTFILE=$installerPath" "/DAPP_ARCH=$archLabel" $nsi
if ($LASTEXITCODE -ne 0) { throw "NSIS 安装包编译失败（退出码 $LASTEXITCODE）" }
if (-not (Test-Path $installerPath)) { throw "未生成安装包：$installerPath" }
Write-Host "安装包已生成：$installerPath（$([Math]::Round((Get-Item $installerPath).Length / 1MB, 2)) MB）"