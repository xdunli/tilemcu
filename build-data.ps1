param(
    [switch]$SkipSync
)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"

$webDir = Join-Path $PSScriptRoot "web"
$chunksDir = Join-Path $webDir "chunks"
$indexPath = Join-Path $webDir "index.html"
if (-not (Test-Path (Join-Path $webDir "tilemcu.wasm.gz"))) {
    throw "缺少 web/tilemcu.wasm.gz，请先完整执行一次 build.ps1 生成 WASM 壳。"
}
if (-not (Test-Path $indexPath)) {
    throw "缺少 web/index.html，请先完整执行一次 build.ps1。"
}

if (-not $SkipSync) {
    Write-Host "同步模板、核心目录与代码生成运行时数据（只更新外部数据，不编译 WASM）..."
    $oldSync = $env:TILEMCU_SYNC_TEMPLATE_CATALOG
    $oldCoreSync = $env:TILEMCU_SYNC_CORE_CATALOG
    $oldRuntimeSync = $env:TILEMCU_SYNC_CODEGEN_RUNTIME
    $env:TILEMCU_SYNC_TEMPLATE_CATALOG = "1"
    $env:TILEMCU_SYNC_CORE_CATALOG = "1"
    $env:TILEMCU_SYNC_CODEGEN_RUNTIME = "1"
    go test -run '^(TestSyncProjectTemplateCatalogChunk|TestSyncCoreCatalogAsset|TestSyncCodegenRuntimeSources)$' .
    $syncExit = $LASTEXITCODE
    if ($null -eq $oldSync) { Remove-Item Env:TILEMCU_SYNC_TEMPLATE_CATALOG -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_TEMPLATE_CATALOG = $oldSync }
    if ($null -eq $oldCoreSync) { Remove-Item Env:TILEMCU_SYNC_CORE_CATALOG -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_CORE_CATALOG = $oldCoreSync }
    if ($null -eq $oldRuntimeSync) { Remove-Item Env:TILEMCU_SYNC_CODEGEN_RUNTIME -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_CODEGEN_RUNTIME = $oldRuntimeSync }
    if ($syncExit -ne 0) { throw "同步模板/核心目录元数据失败" }
} else {
    Write-Host "跳过数据同步，仅重新打包外部数据分块并刷新 DATA_VERSION..."
}

New-Item -ItemType Directory -Force -Path $chunksDir | Out-Null
go run ./cmd/chunkgen -root $PSScriptRoot -out $chunksDir
if ($LASTEXITCODE -ne 0) { throw "外部数据分块生成失败" }

function Get-ShortSha256([string]$text) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        return [System.BitConverter]::ToString($sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($text))).Replace("-", "").Substring(0, 16)
    } finally { $sha.Dispose() }
}

$dataSeed = ""
foreach ($chunkName in @("chip_catalog.json.gz", "templates.json.gz", "spl_f1.json.gz", "hzk16.bin.gz", "ai_prompts.json.gz", "codegen_templates.json.gz", "codegen_extras.json.gz", "project_templates.json.gz", "drivers.json.gz", "core_catalog.json.gz", "gap_parts.json.gz")) {
    $chunkPath = Join-Path $chunksDir $chunkName
    if (-not (Test-Path $chunkPath)) { throw "缺少数据分块 $chunkName" }
    $dataSeed += (Get-FileHash $chunkPath -Algorithm SHA256).Hash
}
$dataVersion = Get-ShortSha256 $dataSeed

$indexHtml = [System.IO.File]::ReadAllText($indexPath)
$pattern = 'const DATA_VERSION = "[^"]*";'
if ($indexHtml -notmatch $pattern) {
    throw "web/index.html 中未找到 DATA_VERSION（旧版页面壳），请先完整执行一次 build.ps1。"
}
$indexHtml = [regex]::Replace($indexHtml, $pattern, "const DATA_VERSION = `"$dataVersion`";", [System.Text.RegularExpressions.RegexOptions]::None)
[System.IO.File]::WriteAllText($indexPath, $indexHtml, [System.Text.UTF8Encoding]::new($false))
Write-Host "外部数据已更新：DATA_VERSION=$dataVersion（WASM_BUILD_ID 保持不变，无需重新下载 tilemcu.wasm / Worker WASM）"