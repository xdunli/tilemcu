param(
    [string]$Root = (Split-Path $PSScriptRoot -Parent)
)

$ErrorActionPreference = "Stop"
$Root = [System.IO.Path]::GetFullPath($Root)
$resRoot = Join-Path $Root "resources"
$catalogDir = Join-Path $resRoot "catalogs"
$chunkDir = Join-Path $resRoot "chunks"
$tplDst = Join-Path $resRoot "templates"

Add-Type -AssemblyName System.IO.Compression
New-Item -ItemType Directory -Force -Path $catalogDir, $chunkDir | Out-Null

$pairs = @(
    @("assets\chips-vendor.tsv", "catalogs\chips-vendor.tsv.gz"),
    @("assets\chips-stm32.tsv", "catalogs\chips-stm32.tsv.gz"),
    @("assets\parts-gap.tsv", "catalogs\parts-gap.tsv.gz"),
    @("assets\parts-gap-v2.tsv", "catalogs\parts-gap-v2.tsv.gz"),
    @("assets\parts-gap-v3.tsv", "catalogs\parts-gap-v3.tsv.gz"),
    @("assets\lazy\gap_sensors.json", "catalogs\gap_sensors.json.gz"),
    @("assets\lazy\gap_sensors_v2.json", "catalogs\gap_sensors_v2.json.gz"),
    @("assets\lazy\gap_modules.json", "catalogs\gap_modules.json.gz"),
    @("assets\lazy\gap_modules_v2.json", "catalogs\gap_modules_v2.json.gz"),
    @("assets\lazy\gap_modules_v3.json", "catalogs\gap_modules_v3.json.gz"),
    @("assets\device_db.json", "catalogs\device_db.json.gz"),
    @("assets\hzk16.bin", "catalogs\hzk16.bin.gz"),
    @("assets\lazy\project_templates.json", "chunks\project_templates.json.gz"),
    @("assets\lazy\codegen_templates.json", "chunks\codegen_templates.json.gz"),
    @("assets\lazy\codegen_extras.json", "chunks\codegen_extras.json.gz"),
    @("assets\lazy\ai_prompts.json", "chunks\ai_prompts.json.gz"),
    @("assets\lazy\drivers.json", "chunks\drivers.json.gz")
)
if (Test-Path -LiteralPath (Join-Path $Root "assets\parts-gap-v4.tsv")) {
    $pairs += ,@("assets\parts-gap-v4.tsv", "catalogs\parts-gap-v4.tsv.gz")
}

foreach ($pair in $pairs) {
    $src = Join-Path $Root $pair[0]
    $dst = Join-Path $resRoot $pair[1]
    if (-not (Test-Path -LiteralPath $src)) { throw "缺少桌面资源源文件：$src" }
    if ((Test-Path -LiteralPath $dst) -and ((Get-Item -LiteralPath $dst).LastWriteTimeUtc -ge (Get-Item -LiteralPath $src).LastWriteTimeUtc)) {
        continue
    }
    $dir = Split-Path $dst -Parent
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    $in = [System.IO.File]::OpenRead($src)
    try {
        $out = [System.IO.File]::Create($dst)
        try {
            $gz = New-Object System.IO.Compression.GZipStream($out, [System.IO.Compression.CompressionLevel]::Optimal, $true)
            try { $in.CopyTo($gz) } finally { $gz.Dispose() }
        } finally { $out.Dispose() }
    } finally { $in.Dispose() }
}

$tplSrc = Join-Path $Root "templates"
if (Test-Path -LiteralPath $tplDst) { Remove-Item -Recurse -Force -LiteralPath $tplDst }
Copy-Item -Recurse -Force -LiteralPath $tplSrc -Destination $tplDst

$manifest = @'
{
  "format": "tilemcu-resources",
  "schemaVersion": 1,
  "layout": {
    "catalogs": "catalogs",
    "chunks": "chunks",
    "templates": "templates"
  }
}
'@
[System.IO.File]::WriteAllText((Join-Path $resRoot "manifest.json"), $manifest, [System.Text.UTF8Encoding]::new($false))