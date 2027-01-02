param(
    [switch]$Run,
    [switch]$Headless,
    [int]$Port = 8080,
    [switch]$SkipWeb,
    [switch]$WithWebSDK,
    [string]$Version = "0.0.7"
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"

function Stop-RunningTileMCU {
    $procs = Get-Process -Name "tilemcu","tilemcu-cli" -ErrorAction SilentlyContinue
    if ($procs) {
        $procs | Stop-Process -Force -ErrorAction SilentlyContinue
        Start-Sleep -Milliseconds 350
    }
}

function Update-DesktopResources {
    & (Join-Path $PSScriptRoot "scripts\build-resources.ps1") -Root $PSScriptRoot
}


if (-not $SkipWeb) {
    Write-Host "同步模板与核心目录元数据..."
    $oldSync = $env:TILEMCU_SYNC_TEMPLATE_CATALOG
    $oldCoreSync = $env:TILEMCU_SYNC_CORE_CATALOG
    $oldRuntimeSync = $env:TILEMCU_SYNC_CODEGEN_RUNTIME
    $env:TILEMCU_SYNC_TEMPLATE_CATALOG = "1"
    $env:TILEMCU_SYNC_CORE_CATALOG = "1"
    $env:TILEMCU_SYNC_CODEGEN_RUNTIME = "1"
    & go test -run '^(TestSyncProjectTemplateCatalogChunk|TestSyncCoreCatalogAsset|TestSyncCodegenRuntimeSources)$' ./internal/app
    $syncExit = $LASTEXITCODE
    if ($null -eq $oldSync) { Remove-Item Env:TILEMCU_SYNC_TEMPLATE_CATALOG -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_TEMPLATE_CATALOG = $oldSync }
    if ($null -eq $oldCoreSync) { Remove-Item Env:TILEMCU_SYNC_CORE_CATALOG -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_CORE_CATALOG = $oldCoreSync }
    if ($null -eq $oldRuntimeSync) { Remove-Item Env:TILEMCU_SYNC_CODEGEN_RUNTIME -ErrorAction SilentlyContinue } else { $env:TILEMCU_SYNC_CODEGEN_RUNTIME = $oldRuntimeSync }
    if ($syncExit -ne 0) { throw "同步模板/核心目录元数据失败" }
    Write-Host "生成按需加载资源分块（芯片目录 / 核心模板 / SPL F1 / 目标平台模板 / 字库 / AI 提示词 / 驱动）..."
    $chunksDir = Join-Path $PSScriptRoot "web\chunks"
    New-Item -ItemType Directory -Force -Path $chunksDir | Out-Null
    & go run ./cmd/chunkgen -root $PSScriptRoot -out $chunksDir
    if ($LASTEXITCODE -ne 0) { throw "按需加载资源分块生成失败" }
    Write-Host "生成按需加载拼音字典分块（拼音 / 多音字 / 首字母搜索）..."
    $pinyinSrc = Join-Path $PSScriptRoot "internal\app\assets\pinyin_dict.txt"
    if (Test-Path -LiteralPath $pinyinSrc) {
        $pinyinGzPath = Join-Path $chunksDir "pinyin_dict.txt.gz"
        $pinyinIn = [System.IO.File]::OpenRead($pinyinSrc)
        $pinyinOut = [System.IO.File]::Create($pinyinGzPath)
        try {
            $pinyinGzip = [System.IO.Compression.GZipStream]::new($pinyinOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $pinyinIn.CopyTo($pinyinGzip) } finally { $pinyinGzip.Dispose() }
        } finally {
            $pinyinOut.Dispose()
            $pinyinIn.Dispose()
        }
    }
    Write-Host "生成按需加载图标分块（Remix Icon SVG 子集，浏览器版外置）..."
    $iconDir = Join-Path $PSScriptRoot "internal\app\assets\icons\remix"
    if (Test-Path -LiteralPath $iconDir) {
        $iconMap = [ordered]@{}
        Get-ChildItem -LiteralPath $iconDir -Filter *.svg -File | Sort-Object Name | ForEach-Object {
            $iconMap[$_.BaseName] = [System.IO.File]::ReadAllText($_.FullName, [System.Text.Encoding]::UTF8)
        }
        $iconJsonPath = Join-Path $chunksDir "icons.json"
        $iconJson = ConvertTo-Json -InputObject $iconMap -Compress -Depth 4
        [System.IO.File]::WriteAllText($iconJsonPath, $iconJson, [System.Text.UTF8Encoding]::new($false))
        $iconGzPath = Join-Path $chunksDir "icons.json.gz"
        $iconIn = [System.IO.File]::OpenRead($iconJsonPath)
        $iconOut = [System.IO.File]::Create($iconGzPath)
        try {
            $iconGzip = [System.IO.Compression.GZipStream]::new($iconOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $iconIn.CopyTo($iconGzip) } finally { $iconGzip.Dispose() }
        } finally {
            $iconOut.Dispose()
            $iconIn.Dispose()
        }
        Remove-Item -LiteralPath $iconJsonPath -Force
    }    Write-Host "生成按需加载海报资源分块（邀请海报主图 / 手机图 / 字体）..."
    $posterChunkDir = Join-Path $chunksDir "poster"
    New-Item -ItemType Directory -Force -Path $posterChunkDir | Out-Null
    Get-ChildItem -LiteralPath $posterChunkDir -File -ErrorAction SilentlyContinue | Remove-Item -Force
    $posterSources = @(Get-ChildItem -LiteralPath (Join-Path $PSScriptRoot "internal\app\assets\poster") -File) + @(Get-Item -LiteralPath (Join-Path $PSScriptRoot "internal\app\assets\icon.png"))
    foreach ($posterSrcFile in $posterSources) {
        $posterGzPath = Join-Path $posterChunkDir ($posterSrcFile.Name + ".gz")
        $posterIn = [System.IO.File]::OpenRead($posterSrcFile.FullName)
        $posterOut = [System.IO.File]::Create($posterGzPath)
        try {
            $posterGzip = [System.IO.Compression.GZipStream]::new($posterOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $posterIn.CopyTo($posterGzip) } finally { $posterGzip.Dispose() }
        } finally {
            $posterOut.Dispose()
            $posterIn.Dispose()
        }
    }
    Write-Host "构建 TileMCU 浏览器版（GOOS=js GOARCH=wasm）..."
    $webDir = Join-Path $PSScriptRoot "web"
    New-Item -ItemType Directory -Force -Path $webDir | Out-Null
    $oldGOOS = $env:GOOS; $oldGOARCH = $env:GOARCH
    $env:GOOS = "js"; $env:GOARCH = "wasm"
    try {
        go build -tags mygo_noinspector -trimpath -ldflags "-s -w -X github.com/egoist/mygo.production=1" -o (Join-Path $webDir "tilemcu.wasm") .
        if ($LASTEXITCODE -ne 0) { throw "WebAssembly 构建失败" }
        & (Join-Path $PSScriptRoot "scripts\build-workers.ps1") -Root $PSScriptRoot -ChunksDir $chunksDir
        if ($LASTEXITCODE -ne 0) { throw "WASM Worker 构建失败" }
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
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\ide_writer_worker.js") (Join-Path $webDir "ide_writer_worker.js")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\codegen_worker.js") (Join-Path $webDir "codegen_worker.js")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\import_worker.js") (Join-Path $webDir "import_worker.js")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\ai_worker.js") (Join-Path $webDir "ai_worker.js")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\poster_worker.js") (Join-Path $webDir "poster_worker.js")
    $wasmPath = Join-Path $webDir "tilemcu.wasm"
    $gzPath = Join-Path $webDir "tilemcu.wasm.gz"
    $wasmIn = [System.IO.File]::OpenRead($wasmPath)
    $gzOut = [System.IO.File]::Create($gzPath)
    try {
        $gzip = [System.IO.Compression.GZipStream]::new($gzOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
        try { $wasmIn.CopyTo($gzip) } finally { $gzip.Dispose() }
    } finally {
        $gzOut.Dispose()
        $wasmIn.Dispose()
    }
    $ideWasmPath = Join-Path $chunksDir "ide_writer.wasm"
    $ideGzPath = Join-Path $chunksDir "ide_writer.wasm.gz"
    if (Test-Path $ideWasmPath) {
        $ideIn = [System.IO.File]::OpenRead($ideWasmPath)
        $ideOut = [System.IO.File]::Create($ideGzPath)
        try {
            $ideGzip = [System.IO.Compression.GZipStream]::new($ideOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $ideIn.CopyTo($ideGzip) } finally { $ideGzip.Dispose() }
        } finally {
            $ideOut.Dispose()
            $ideIn.Dispose()
        }
        Remove-Item -Force $ideWasmPath
    }
    $codegenWasmPath = Join-Path $chunksDir "codegen_worker.wasm"
    $codegenGzPath = Join-Path $chunksDir "codegen_worker.wasm.gz"
    if (Test-Path $codegenWasmPath) {
        $codegenIn = [System.IO.File]::OpenRead($codegenWasmPath)
        $codegenOut = [System.IO.File]::Create($codegenGzPath)
        try {
            $codegenGzip = [System.IO.Compression.GZipStream]::new($codegenOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $codegenIn.CopyTo($codegenGzip) } finally { $codegenGzip.Dispose() }
        } finally {
            $codegenOut.Dispose()
            $codegenIn.Dispose()
        }
        Remove-Item -Force $codegenWasmPath
    }
    $importWasmPath = Join-Path $chunksDir "import_worker.wasm"
    $importGzPath = Join-Path $chunksDir "import_worker.wasm.gz"
    if (Test-Path $importWasmPath) {
        $importIn = [System.IO.File]::OpenRead($importWasmPath)
        $importOut = [System.IO.File]::Create($importGzPath)
        try {
            $importGzip = [System.IO.Compression.GZipStream]::new($importOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $importIn.CopyTo($importGzip) } finally { $importGzip.Dispose() }
        } finally {
            $importOut.Dispose()
            $importIn.Dispose()
        }
        Remove-Item -Force $importWasmPath
    }

    $aiWasmPath = Join-Path $chunksDir "ai_worker.wasm"
    $aiGzPath = Join-Path $chunksDir "ai_worker.wasm.gz"
    if (Test-Path $aiWasmPath) {
        $aiIn = [System.IO.File]::OpenRead($aiWasmPath)
        $aiOut = [System.IO.File]::Create($aiGzPath)
        try {
            $gzip = [System.IO.Compression.GZipStream]::new($aiOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $aiIn.CopyTo($gzip) } finally { $gzip.Dispose() }
        } finally {
            $aiOut.Dispose()
            $aiIn.Dispose()
        }
        Remove-Item -Force $aiWasmPath
    }
    $posterWasmPath = Join-Path $chunksDir "poster_worker.wasm"
    $posterGzWasmPath = Join-Path $chunksDir "poster_worker.wasm.gz"
    if (Test-Path $posterWasmPath) {
        $posterIn = [System.IO.File]::OpenRead($posterWasmPath)
        $posterOut = [System.IO.File]::Create($posterGzWasmPath)
        try {
            $posterGzip = [System.IO.Compression.GZipStream]::new($posterOut, [System.IO.Compression.CompressionLevel]::SmallestSize)
            try { $posterIn.CopyTo($posterGzip) } finally { $posterGzip.Dispose() }
        } finally {
            $posterOut.Dispose()
            $posterIn.Dispose()
        }
        Remove-Item -Force $posterWasmPath
    }
    $indexPath = Join-Path $webDir "index.html"
    $wasmBytes = (Get-Item $wasmPath).Length
    $gzBytes = (Get-Item $gzPath).Length
    function Get-ShortSha256([string]$text) {
        $sha = [System.Security.Cryptography.SHA256]::Create()
        try {
            return [System.BitConverter]::ToString($sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($text))).Replace("-", "").Substring(0, 16)
        } finally { $sha.Dispose() }
    }
    # Split cache identities: the WASM shell (main module + lazy worker code and
    # WASM + wasm_exec) has its own build id, while external data chunks
    # (catalogs, templates, fonts, drivers) have an independent DATA_VERSION.
    # A data-only update therefore never invalidates the cached WASM shell.
    $shellSeed = (Get-FileHash $gzPath -Algorithm SHA256).Hash
    $execPath = Join-Path $webDir "wasm_exec.js"
    if (Test-Path $execPath) { $shellSeed += (Get-FileHash $execPath -Algorithm SHA256).Hash }
    foreach ($workerAsset in @("assets\ide_writer_worker.js", "assets\codegen_worker.js", "assets\import_worker.js", "assets\ai_worker.js", "assets\poster_worker.js")) {
        $workerAssetPath = Join-Path $PSScriptRoot $workerAsset
        if (Test-Path $workerAssetPath) { $shellSeed += (Get-FileHash $workerAssetPath -Algorithm SHA256).Hash }
    }
    foreach ($workerWasm in @("ide_writer.wasm.gz", "codegen_worker.wasm.gz", "import_worker.wasm.gz", "ai_worker.wasm.gz", "poster_worker.wasm.gz")) {
        $workerWasmPath = Join-Path $chunksDir $workerWasm
        if (Test-Path $workerWasmPath) { $shellSeed += (Get-FileHash $workerWasmPath -Algorithm SHA256).Hash }
    }
    $dataSeed = ""
    foreach ($dataChunk in (Get-ChildItem -LiteralPath $chunksDir -Recurse -File | Where-Object { $_.Name -notlike "*.wasm.gz" } | Sort-Object FullName)) {
        $dataSeed += (Get-FileHash $dataChunk.FullName -Algorithm SHA256).Hash
    }
    $buildId = Get-ShortSha256 $shellSeed
    $dataVersion = Get-ShortSha256 $dataSeed
    $indexHtml = [System.IO.File]::ReadAllText($indexPath)
    $indexHtml = $indexHtml.Replace("__TILEMCU_WASM_BYTES__", [string]$wasmBytes)
    $indexHtml = $indexHtml.Replace("__TILEMCU_GZ_BYTES__", [string]$gzBytes)
    $indexHtml = $indexHtml.Replace("__TILEMCU_BUILD_ID__", $buildId)
    $indexHtml = $indexHtml.Replace("__TILEMCU_DATA_VERSION__", $dataVersion)
    [System.IO.File]::WriteAllText($indexPath, $indexHtml, [System.Text.UTF8Encoding]::new($false))
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon.svg") (Join-Path $webDir "icon.svg")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon.png") (Join-Path $webDir "icon.png")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon-192.png") (Join-Path $webDir "icon-192.png")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\icon-512-maskable.png") (Join-Path $webDir "icon-512-maskable.png")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\apple-touch-icon.png") (Join-Path $webDir "apple-touch-icon.png")
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\manifest.webmanifest") (Join-Path $webDir "manifest.webmanifest")
    foreach ($extra in @("robots.txt", "sitemap.xml")) {
        $extraSrc = Join-Path $PSScriptRoot "assets\$extra"
        if (Test-Path $extraSrc) { Copy-Item -Force $extraSrc (Join-Path $webDir $extra) }
    }
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\sw.js") (Join-Path $webDir "sw.js")
    $showcaseSrc = Join-Path $PSScriptRoot "assets\showcase"
    if (Test-Path $showcaseSrc) {
        $showcaseDst = Join-Path $webDir "showcase"
        New-Item -ItemType Directory -Force -Path $showcaseDst | Out-Null
        Copy-Item -Force (Join-Path $showcaseSrc "*") $showcaseDst
    }
    # External UI language bundles: served as static JSON files and fetched on
    # demand by the web build (never embedded in tilemcu.wasm).
    $i18nSrc = Join-Path $PSScriptRoot "i18n"
    if (Test-Path $i18nSrc) {
        $i18nDst = Join-Path $webDir "i18n"
        New-Item -ItemType Directory -Force -Path $i18nDst | Out-Null
        Get-ChildItem -LiteralPath $i18nSrc -Filter *.json -File | ForEach-Object {
            Copy-Item -Force $_.FullName (Join-Path $i18nDst $_.Name)
        }
    }
    if ($WithWebSDK) {
        Write-Host "生成 SDK 静态支持包（web/sdk）..."
        & go run ./cmd/sdkweb -src sdks -out (Join-Path $webDir "sdk") -skip-existing
        if ($LASTEXITCODE -ne 0) { throw "SDK 静态支持包生成失败" }
    }
    Write-Host "整理 EdgeOne Pages 部署目录（移除超限原始 wasm、拆分超大 SDK 包）..."
    & (Join-Path $PSScriptRoot "deploy-edgeone.ps1") -WebDir $webDir
    if ($LASTEXITCODE -ne 0) { throw "web 目录部署整理失败" }
    Write-Host "浏览器版已生成：$webDir"
}

Stop-RunningTileMCU

# Single executable: on Windows link as a GUI-subsystem binary so launching the
# desktop app never allocates or flashes a console window. CLI/headless paths
# attach to the parent terminal in console_windows.go, so tilemcu.exe still
# works directly as a CLI without a separate tilemcu-cli.exe companion.
$desktopLdflags = "-s -w"
if ($env:OS -eq "Windows_NT" -or $IsWindows) {
    $desktopLdflags += " -H=windowsgui"
}
if ($Version) {
    if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw "版本号格式应为 主版本.次版本.修订号，例如 0.0.1" }
    $desktopLdflags += " -X tilemcu/internal/app.appVersion=$Version"
}
Write-Host "生成桌面版外部资源目录（resources/）..."
Update-DesktopResources
go build -tags mygo_noinspector -trimpath -ldflags $desktopLdflags -o tilemcu.exe .
if ($LASTEXITCODE -ne 0) {
    Write-Host "构建失败：若 tilemcu.exe 正在运行，请先关闭后再构建。"
    exit $LASTEXITCODE
}
# Remove the obsolete duplicate CLI binary from earlier builds.
$legacyCLI = Join-Path $PSScriptRoot "tilemcu-cli.exe"
if (Test-Path -LiteralPath $legacyCLI) { Remove-Item -LiteralPath $legacyCLI -Force }

if ($Headless) {
    Start-Process -FilePath (Join-Path $PSScriptRoot "tilemcu.exe") -ArgumentList "--headless", "--port", "$Port", "--web-dir", (Join-Path $PSScriptRoot "web") -WorkingDirectory $PSScriptRoot
    Write-Host "TileMCU 无头服务已启动：默认 http://127.0.0.1:$Port/（端口被占用时自动顺延，实际地址见 web-url.txt）"
} elseif ($Run) {
    Start-Process -FilePath (Join-Path $PSScriptRoot "tilemcu.exe") -WorkingDirectory $PSScriptRoot
}