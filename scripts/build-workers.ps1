param(
    [string]$Root = (Split-Path -Parent $PSScriptRoot),
    [string]$ChunksDir = ""
)
$ErrorActionPreference = "Stop"
$env:Path = "$env:LOCALAPPDATA\Programs\go\bin;$env:Path"
if (-not $ChunksDir) { $ChunksDir = Join-Path $Root "web\chunks" }
New-Item -ItemType Directory -Force -Path $ChunksDir | Out-Null

function Build-WorkerWasm {
    param(
        [string]$Name,
        [string]$OutPath,
        [string[]]$Files,
        [string]$Tags = ""
    )
    $stageRoot = Join-Path $Root "worker_stage"
    $stage = Join-Path $stageRoot $Name
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
    New-Item -ItemType Directory -Force -Path $stage | Out-Null
    foreach ($f in ($Files | Select-Object -Unique)) {
        $src = Join-Path $Root "internal\app\$f"
        if (-not (Test-Path -LiteralPath $src)) { throw "Worker $Name 缺少源文件: $f" }
        $lines = [System.IO.File]::ReadAllLines($src, [System.Text.UTF8Encoding]::new($false))
        $outLines = [System.Collections.Generic.List[string]]::new()
        $pkgDone = $false
        foreach ($line in $lines) {
            if ($line -match '^\s*//go:build\s') { continue }
            if ($line -match '^\s*// \+build\s') { continue }
            if (-not $pkgDone -and $line -match '^package\s+app\b') {
                $outLines.Add('package main')
                $pkgDone = $true
                continue
            }
            $outLines.Add($line)
        }
        if (-not $pkgDone) { throw "Worker $Name 源文件缺少 package app: $f" }
        [System.IO.File]::WriteAllLines((Join-Path $stage $f), $outLines, [System.Text.UTF8Encoding]::new($false))
    }
    $assetsSrc = Join-Path $Root "internal\app\assets"
    if (Test-Path -LiteralPath $assetsSrc) {
        Copy-Item -LiteralPath $assetsSrc -Destination (Join-Path $stage "assets") -Recurse -Force
    }
    $oldGOOS = $env:GOOS; $oldGOARCH = $env:GOARCH
    $env:GOOS = "js"; $env:GOARCH = "wasm"
    try {
        $buildArgs = @("build")
        if ($Tags -ne "") { $buildArgs += @("-tags", $Tags) }
        $buildArgs += @("-trimpath", "-ldflags", "-s -w", "-o", $OutPath, "./worker_stage/$Name")
        & go @buildArgs
        if ($LASTEXITCODE -ne 0) { throw "Worker $Name 构建失败" }
    } finally {
        if ($null -eq $oldGOOS) { Remove-Item Env:GOOS -ErrorAction SilentlyContinue } else { $env:GOOS = $oldGOOS }
        if ($null -eq $oldGOARCH) { Remove-Item Env:GOARCH -ErrorAction SilentlyContinue } else { $env:GOARCH = $oldGOARCH }
        # Remove the temporary staging package so `go test ./...` / `go list ./...`
        # never picks up js/wasm worker sources on the host platform.
        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
        if ((Test-Path -LiteralPath $stageRoot) -and -not (Get-ChildItem -LiteralPath $stageRoot -Force | Select-Object -First 1)) {
            Remove-Item -LiteralPath $stageRoot -Force
        }
    }
}

Write-Host "构建按需加载的 IDE 工程导出模块（独立 WASM Worker）..."
$ideWorkerFiles = @(
    "ide_writer_worker_main.go", "ide_writer_worker_model.go", "protocol_compat.go",
    "mounriver_project.go", "mounriver_common.go", "keil_project.go", "iar_project.go",
    "format_float_integer.go", "cubeide_project.go", "extra_ide_targets.go", "extra_ide_projects.go", "c_main_return_rewrite.go",
    "export_targets.go", "codegen_util_compat.go", "c51_platform.go",
    "esp8266_arduino_runtime.go", "esp8266_arduino_business.go",
    "stm32_arduino_glue.go", "extra_ide_export_bsp_worker.go"
)
Build-WorkerWasm -Name "ide_writer" -OutPath (Join-Path $ChunksDir "ide_writer.wasm") -Files $ideWorkerFiles -Tags "ide_writer_worker"
Write-Host "构建按需加载的代码生成与导出附加模块（独立 WASM Worker）..."
$codegenWorkerFiles = @(
    "codegen_worker_main.go", "codegen_worker_protocol.go", "codegen_worker_support_js.go",
    "model.go", "project_model.go", "codegen_compat.go", "codegen_context_types.go",
    "format_float_integer.go", "at_http_runtime.go", "codegen_helpers.go", "export_extras_types.go", "export_path_helpers.go",
    "codegen_util_compat.go", "codegen_path_compat.go", "bsp_prune.go", "resources_compat.go", "catalog_compat.go",
    "drivers_compat.go", "protocol_compat.go",
    "ide_writer_capture_js.go", "embed_assets_js.go",
    "sdk_virtual_js.go", "sdk_index_js.go", "blocks.go", "blocks_schema.go", "blocks_esp_idf.go",
    "core_catalog.go", "core_catalog_browser.go", "chip.go", "chip_catalog.go",
    "pinyin_search_worker_stub.go",
    "history.go", "user_vars.go", "oled_image.go", "oled_pixelart.go", "oled_hzk.go",
    "model_blocks.go", "module_block_support_native.go", "components.go", "components_js.go",
    "module_catalog.go", "modules.go",
    "browser_reverse_stubs_js.go", "components_gap_catalog_js.go", "gap_parts_data_js.go", "layout.go", "module_instances.go", "oled.go",
    "blocks_esp8266.go", "esp8266_arduino_runtime.go",
    "export_targets.go", "sdk.go", "sdk_files.go", "sdk_compliance.go", "sdk_external_packs.go", "sdk_fallback.go", "symbols.go",
    "fuzzy_control.go", "bldc_codegen.go", "bldc_runtime_native.go", "block_disable_core.go", "c51_platform.go",
    "wireless_mesh_runtime.go",
    "extra_ide_targets.go", "mounriver_common.go", "mounriver_readme.go",
    "c_source_parse.go", "signal_filter.go", "uart_format_buffer.go", "codegen.go", "codegen_real.go",
    "codegen_wireless_mesh.go", "platform.go", "codegen_dfp.go", "arch_support.go", "codegen_ch32v_compat.go",
    "arch_vendor.go", "esp_idf_export.go", "c_main_return_rewrite.go", "export_report.go", "export_dts.go",
    "export_websim.go", "export_rtthread.go", "pdf_report.go", "pdf_vector_js.go",
    "export_extras.go", "oled_system_font_js.go", "codegen_worker_keil_stub.go", "gap_parts_apply_worker_js.go",
    "esp_bsp.go", "stm32_arduino_bsp.go"
)
Build-WorkerWasm -Name "codegen_worker" -OutPath (Join-Path $ChunksDir "codegen_worker.wasm") -Files $codegenWorkerFiles -Tags "codegen_worker"
Write-Host "构建按需加载的工程导入模块（独立 WASM Worker）..."
$importWorkerFiles = @(
    (@($codegenWorkerFiles | Where-Object { $_ -ne "codegen_worker_main.go" -and $_ -ne "codegen_worker_keil_stub.go" -and $_ -ne "browser_reverse_stubs_js.go" }) + @(
        "import_worker_main.go", "import_worker_protocol.go",
        "import.go", "import_pipeline.go", "import_ino.go", "jlc_import.go", "eda_bus_analyzer.go", "easyeda_std_import.go", "kicad_import.go", "eda_import.go", "eda_generic_components.go", "reverse.go", "reverse_http_client.go", "reverse_arduino.go", "keil_config.go",
        "project_file.go", "project_meta_embed.go", "source_context.go"
    )) | Select-Object -Unique
)
Build-WorkerWasm -Name "import_worker" -OutPath (Join-Path $ChunksDir "import_worker.wasm") -Files $importWorkerFiles -Tags "codegen_worker import_worker"
Write-Host "构建按需加载的 AI 对话与布局模块（独立 WASM Worker）..."
$aiWorkerFiles = @(
    "ai_worker_main.go", "ai_worker_support_js.go", "ai_worker_assets_js.go", "ai_worker_protocol.go", "ai_cloud_token.go",
    "ai_chat_shared.go", "ai.go", "ai_call_worker.go", "ai_reply_view.go",
    "ai_chat.go", "ai_chat_llm.go", "ai_chat_recover.go", "ai_chat_rebuild.go", "ai_chat_fallback.go",
    "ai_debug.go", "ai_gate.go", "ai_http_js.go", "ai_pin_edit.go",
    "pin_uses.go", "text_helpers.go", "templates.go", "templates_browser.go",
    "resources_compat.go", "protocol_compat.go", "codegen_compat.go", "codegen_util_compat.go", "codegen_path_compat.go",
    "catalog_compat.go", "drivers_compat.go",
    "browser_files_js.go",
    "model.go", "project_model.go", "codegen_context_types.go", "codegen_browser_stubs_js.go",
    "model_blocks.go", "module_block_support_native.go", "blocks.go", "blocks_esp_idf.go", "blocks_esp8266.go", "blocks_car.go",
    "blocks_schema.go", "blocks_wireless_mesh.go", "components.go", "components_js.go", "components_gap_catalog_js.go", "gap_parts_data_js.go",
    "chip.go", "chip_catalog.go", "core_catalog.go", "core_catalog_browser.go",
    "pinyin_search_worker_stub.go",
    "modules.go", "module_catalog.go",
    "module_instances.go", "export_targets.go",
    "layout.go", "history.go", "user_vars.go", "oled.go", "oled_image.go", "oled_pixelart.go",
    "oled_hzk.go", "oled_system_font_js.go", "block_disable_core.go",
    "browser_reverse_stubs_js.go", "c_source_parse.go"
)
Build-WorkerWasm -Name "ai_worker" -OutPath (Join-Path $ChunksDir "ai_worker.wasm") -Files $aiWorkerFiles -Tags "ai_worker"
Write-Host "构建按需加载的邀请海报模块（独立 WASM Worker）..."
$posterWorkerFiles = @(
    "poster_worker_main.go", "poster_worker_support_js.go", "invite_poster_render.go",
    "invite_poster_common.go", "poster_assets_js.go"
)
Build-WorkerWasm -Name "poster" -OutPath (Join-Path $ChunksDir "poster_worker.wasm") -Files $posterWorkerFiles -Tags "poster_worker"
