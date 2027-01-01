param(
    [switch]$Run,
    [switch]$Headless,
    [int]$Port = 8080,
    [switch]$SkipWeb,
    [switch]$WithWebSDK,
    [string]$Version = "0.0.3"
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

if (-not $SkipWeb) {
    Write-Host "同步模板与核心目录元数据..."
    $oldSync = $env:TILEMCU_SYNC_TEMPLATE_CATALOG
    $oldCoreSync = $env:TILEMCU_SYNC_CORE_CATALOG
    $oldRuntimeSync = $env:TILEMCU_SYNC_CODEGEN_RUNTIME
    $env:TILEMCU_SYNC_TEMPLATE_CATALOG = "1"
    $env:TILEMCU_SYNC_CORE_CATALOG = "1"
    $env:TILEMCU_SYNC_CODEGEN_RUNTIME = "1"
    & go test -run '^(TestSyncProjectTemplateCatalogChunk|TestSyncCoreCatalogAsset|TestSyncCodegenRuntimeSources)$' .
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
    Write-Host "构建 TileMCU 浏览器版（GOOS=js GOARCH=wasm）..."
    $webDir = Join-Path $PSScriptRoot "web"
    New-Item -ItemType Directory -Force -Path $webDir | Out-Null
    $oldGOOS = $env:GOOS; $oldGOARCH = $env:GOARCH
    $env:GOOS = "js"; $env:GOARCH = "wasm"
    try {
        go build -tags mygo_noinspector -trimpath -ldflags "-s -w -X github.com/egoist/mygo.production=1" -o (Join-Path $webDir "tilemcu.wasm") .
        if ($LASTEXITCODE -ne 0) { throw "WebAssembly 构建失败" }
        Write-Host "构建按需加载的 IDE 工程导出模块（独立 WASM Worker）..."
        $ideWorkerFiles = @(
            "ide_writer_worker_main.go", "ide_writer_protocol.go", "ide_writer_worker_model.go",
            "mounriver_project.go", "mounriver_common.go", "keil_project.go", "iar_project.go",
            "cubeide_project.go", "extra_ide_targets.go", "extra_ide_projects.go",
            "export_targets.go", "chip_arch_util.go", "c51_platform.go",
            "esp8266_arduino_runtime.go"
        )
        & go build -trimpath -ldflags "-s -w" -o (Join-Path $chunksDir "ide_writer.wasm") @ideWorkerFiles
        if ($LASTEXITCODE -ne 0) { throw "IDE 导出 Worker 构建失败" }
        Write-Host "构建按需加载的代码生成与导出附加模块（独立 WASM Worker）..."
        $codegenWorkerFiles = @(
            "codegen_worker_main.go", "codegen_worker_protocol.go", "codegen_worker_support_js.go",
            "model.go", "project_model.go", "codegen_types.go", "codegen_context_types.go",
            "codegen_helpers.go", "export_extras_types.go", "export_path_helpers.go",
            "platform_helpers.go", "bsp_prune.go", "lazy_asset_kinds.go", "ide_writer_protocol.go",
            "ide_writer_capture_js.go", "embed_assets_js.go", "lazy_strings.go",
            "sdk_virtual_js.go", "sdk_index_js.go", "blocks.go", "blocks_schema.go", "blocks_esp_idf.go",
            "core_catalog.go", "core_catalog_browser.go", "chip.go", "chip_catalog.go",
            "history.go", "user_vars.go", "oled_image.go", "oled_pixelart.go", "oled_hzk.go",
            "model_blocks.go", "components.go", "components_js.go",
            "module_catalog.go", "modules.go", "module_drivers.go",
            "lora_multi_driver.go", "module_driver_sx128x.go", "module_driver_lr1121.go", "module_driver_lr2021.go", "module_driver_nrf24.go", "module_driver_pan3120.go",
            "module_drivers_uart.go", "module_drivers_lorawan.go", "module_drivers_zigbee.go", "module_drivers_sub1g_wired.go", "module_drivers_t2_connectivity.go", "module_drivers_t3_rf.go", "sensor_drivers_p1.go", "module_drivers_p1.go",
            "browser_reverse_stubs_js.go", "components_gap_catalog_js.go", "gap_parts_data_js.go", "layout.go", "module_instances.go", "oled.go",
			"blocks_esp8266.go", "esp8266_arduino_runtime.go",
            "export_targets.go", "sdk.go", "sdk_files.go", "sdk_fallback.go", "symbols.go",
            "fuzzy_control.go", "bldc_codegen.go", "bldc_runtime_native.go", "block_disable_core.go", "chip_arch_util.go", "c51_platform.go",
            "signal_codegen.go", "key_codegen.go", "wireless_mesh_runtime.go",
            "extra_ide_targets.go", "mounriver_common.go", "mounriver_readme.go",
            "esp_idf_font_data.go", "c_source_parse.go", "codegen.go", "codegen_real.go",
            "codegen_wireless_mesh.go", "platform.go", "codegen_dfp.go", "arch_support.go", "arch_ch32v.go",
            "arch_vendor.go", "esp_idf_export.go", "export_report.go", "export_dts.go",
            "export_websim.go", "export_rtthread.go", "pdf_report.go", "pdf_vector_js.go",
            "export_extras.go", "oled_system_font_js.go", "codegen_worker_keil_stub.go", "gap_parts_apply_worker_js.go"
        )
        & go build -tags codegen_worker -trimpath -ldflags "-s -w" -o (Join-Path $chunksDir "codegen_worker.wasm") @codegenWorkerFiles
        if ($LASTEXITCODE -ne 0) { throw "代码生成 Worker 构建失败" }
        Write-Host "构建按需加载的工程导入模块（独立 WASM Worker）..."
        $importWorkerFiles = @(
            (@($codegenWorkerFiles | Where-Object { $_ -ne "codegen_worker_main.go" -and $_ -ne "codegen_worker_keil_stub.go" -and $_ -ne "browser_reverse_stubs_js.go" }) + @(
                "import_worker_main.go", "import_worker_protocol.go", "import_types.go",
                "import.go", "import_pipeline.go", "import_ino.go", "reverse.go", "reverse_http_client.go", "reverse_arduino.go", "keil_config.go",
                "project_file.go", "project_meta_embed.go", "source_context.go"
            )) | Select-Object -Unique
        )
        & go build -tags "codegen_worker import_worker" -trimpath -ldflags "-s -w" -o (Join-Path $chunksDir "import_worker.wasm") @importWorkerFiles
        if ($LASTEXITCODE -ne 0) { throw "工程导入 Worker 构建失败" }
        Write-Host "构建按需加载的 AI 对话与布局模块（独立 WASM Worker）..."
        $aiWorkerFiles = @(
            "ai_worker_main.go", "ai_worker_support_js.go", "ai_worker_assets_js.go", "ai_worker_protocol.go",
            "ai_chat_shared.go", "ai.go", "ai_call_worker.go", "ai_reply_view.go",
            "ai_chat.go", "ai_chat_llm.go", "ai_chat_recover.go", "ai_chat_rebuild.go", "ai_chat_fallback.go",
            "ai_debug.go", "ai_gate.go", "ai_http_js.go", "ai_pin_edit.go",
            "pin_uses.go", "text_helpers.go", "templates.go", "templates_browser.go",            "lazy_asset_kinds.go", "lazy_strings.go", "browser_files_js.go", "import_types.go",
            "model.go", "project_model.go", "codegen_types.go", "codegen_context_types.go", "codegen_browser_stubs_js.go",
            "model_blocks.go", "blocks.go", "blocks_esp_idf.go", "blocks_esp8266.go", "blocks_car.go",
            "blocks_schema.go", "blocks_wireless_mesh.go", "components.go", "components_js.go", "components_gap_catalog_js.go", "gap_parts_data_js.go",
            "chip.go", "chip_catalog.go", "chip_arch_util.go", "core_catalog.go", "core_catalog_browser.go",
            "modules.go", "module_catalog.go", "module_drivers.go", "lora_multi_driver.go",
            "module_driver_sx128x.go", "module_driver_lr1121.go", "module_driver_lr2021.go",
            "module_driver_nrf24.go", "module_driver_pan3120.go", "module_drivers_uart.go",
            "module_drivers_lorawan.go", "module_drivers_zigbee.go", "module_drivers_sub1g_wired.go",
            "module_drivers_t2_connectivity.go", "module_drivers_t3_rf.go",
            "sensor_drivers_p1.go", "module_drivers_p1.go", "module_instances.go", "export_targets.go",
            "layout.go", "history.go", "user_vars.go", "oled.go", "oled_image.go", "oled_pixelart.go",
            "oled_hzk.go", "oled_system_font_js.go", "block_disable_core.go",
            "browser_reverse_stubs_js.go", "c_source_parse.go"
        )
        & go build -tags ai_worker -trimpath -ldflags "-s -w" -o (Join-Path $chunksDir "ai_worker.wasm") @aiWorkerFiles
        if ($LASTEXITCODE -ne 0) { throw "AI 对话 Worker 构建失败" }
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
    foreach ($workerAsset in @("assets\ide_writer_worker.js", "assets\codegen_worker.js", "assets\import_worker.js", "assets\ai_worker.js")) {
        $workerAssetPath = Join-Path $PSScriptRoot $workerAsset
        if (Test-Path $workerAssetPath) { $shellSeed += (Get-FileHash $workerAssetPath -Algorithm SHA256).Hash }
    }
    foreach ($workerWasm in @("ide_writer.wasm.gz", "codegen_worker.wasm.gz", "import_worker.wasm.gz", "ai_worker.wasm.gz")) {
        $workerWasmPath = Join-Path $chunksDir $workerWasm
        if (Test-Path $workerWasmPath) { $shellSeed += (Get-FileHash $workerWasmPath -Algorithm SHA256).Hash }
    }
    $dataSeed = ""
    foreach ($chunkName in @("chip_catalog.json.gz", "templates.json.gz", "spl_f1.json.gz", "hzk16.bin.gz", "ai_prompts.json.gz", "codegen_templates.json.gz", "codegen_extras.json.gz", "project_templates.json.gz", "drivers.json.gz", "core_catalog.json.gz", "gap_parts.json.gz", "gap_parts_v2.json.gz")) {
        $chunkPath = Join-Path $chunksDir $chunkName
        if (Test-Path $chunkPath) { $dataSeed += (Get-FileHash $chunkPath -Algorithm SHA256).Hash }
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
    Copy-Item -Force (Join-Path $PSScriptRoot "assets\ai-proxy.php") (Join-Path $webDir "ai-proxy.php")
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
go build -ldflags $desktopLdflags -o tilemcu.exe .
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