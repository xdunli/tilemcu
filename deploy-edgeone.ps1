param(
    [string]$WebDir = (Join-Path $PSScriptRoot "web"),
    [long]$MaxFileBytes = 25MB,
    [long]$PartBytes = 20MB
)

$ErrorActionPreference = "Stop"

function Split-LargeFileInPlace {
    param([string]$Source, [long]$ChunkBytes)
    $in = [System.IO.File]::OpenRead($Source)
    try {
        $buffer = New-Object byte[] (4 * 1024 * 1024)
        $partIndex = 0
        $parts = @()
        while ($true) {
            $partIndex++
            $partPath = $Source + ".part" + $partIndex.ToString("00")
            $out = [System.IO.File]::Create($partPath)
            try {
                $written = [long]0
                while ($written -lt $ChunkBytes) {
                    $want = [int][Math]::Min($buffer.Length, $ChunkBytes - $written)
                    $read = $in.Read($buffer, 0, $want)
                    if ($read -le 0) { break }
                    $out.Write($buffer, 0, $read)
                    $written += $read
                }
            } finally {
                $out.Dispose()
            }
            $info = Get-Item -LiteralPath $partPath
            $parts += $partPath
            Write-Host ("  拆分 {0} -> {1} ({2:N2} MB)" -f (Split-Path -Leaf $Source), $info.Name, ($info.Length / 1MB))
            if ($in.Position -ge $in.Length) { break }
        }
    } finally {
        $in.Dispose()
    }
    Remove-Item -LiteralPath $Source -Force
    return $parts
}

if (-not (Test-Path -LiteralPath $WebDir)) {
    throw "找不到网页构建目录：$WebDir，请先运行 build.ps1"
}
$resolvedWeb = (Resolve-Path -LiteralPath $WebDir).Path.TrimEnd('\', '/')
$gzWasm = Join-Path $resolvedWeb "tilemcu.wasm.gz"
if (-not (Test-Path -LiteralPath $gzWasm)) {
    throw "找不到 tilemcu.wasm.gz：没有压缩核心模块就无法在 25MB 单文件限制下部署"
}

$removedRawWasm = $false
$rawWasm = Join-Path $resolvedWeb "tilemcu.wasm"
if (Test-Path -LiteralPath $rawWasm) {
    Remove-Item -LiteralPath $rawWasm -Force
    $removedRawWasm = $true
}

# EdgeOne 构建器会把整个仓库再复制一份到 .edgeone/assets；当前 web 仓库
# 仅 SDK 包就超过 1.1 GB，接近构建节点 /dev/shm 上限。运行时优先读取
# sdk/index.json.gz，未压缩的 index.json 只是极老浏览器的兜底副本，
# 在已生成 .gz 时删除可省约 3.7 MB 仓库体积（构建期双份约 7.4 MB），
# 避免最后复制 tilemcu.wasm.gz 时 ENOSPC 被跳过。
$sdkIndexRaw = Join-Path $resolvedWeb "sdk\index.json"
$sdkIndexGz = Join-Path $resolvedWeb "sdk\index.json.gz"
if ((Test-Path -LiteralPath $sdkIndexRaw) -and (Test-Path -LiteralPath $sdkIndexGz)) {
    Remove-Item -LiteralPath $sdkIndexRaw -Force
    Write-Host "  - 已移除冗余的 sdk/index.json（保留 sdk/index.json.gz，节省构建节点空间）"
}

$splitFiles = @()
$oversized = @()
$assetFiles = @()
foreach ($f in Get-ChildItem -LiteralPath $resolvedWeb -Recurse -File -Force) {
    $relative = $f.FullName.Substring($resolvedWeb.Length).TrimStart('\', '/')
    # web 本身可能是一个 Git 部署仓库，.git 内部对象不是站点资产，跳过。
    if ($relative -eq ".git" -or $relative.StartsWith(".git\")) { continue }
    $assetFiles += $f
    if ($f.Length -le $MaxFileBytes) { continue }
    if ($relative.StartsWith("sdk\packs\") -and $f.Name.EndsWith(".zip", [System.StringComparison]::OrdinalIgnoreCase)) {
        $parts = Split-LargeFileInPlace -Source $f.FullName -ChunkBytes $PartBytes
        $splitFiles += [PSCustomObject]@{ Original = $f.Name; Parts = $parts }
    } else {
        $oversized += $f
    }
}

if ($oversized.Count -gt 0) {
    $oversized | ForEach-Object { Write-Host ("  超限且无法自动拆分: {0} ({1:N2} MB)" -f $_.FullName, ($_.Length / 1MB)) }
    throw "web 目录仍存在超过单文件限制的文件"
}

$assetFiles = @()
foreach ($f in Get-ChildItem -LiteralPath $resolvedWeb -Recurse -File -Force) {
    $relative = $f.FullName.Substring($resolvedWeb.Length).TrimStart('\', '/')
    if ($relative -eq ".git" -or $relative.StartsWith(".git\")) { continue }
    $assetFiles += $f
}
$remaining = @($assetFiles | Where-Object { $_.Length -gt $MaxFileBytes })
if ($remaining.Count -gt 0) { throw "web 目录校验失败：仍存在超过 25MB 的文件" }
$totalSize = ($assetFiles | Measure-Object Length -Sum).Sum
Write-Host ""
Write-Host "web 目录已整理完成，可直接上传到 EdgeOne Pages：$resolvedWeb"
Write-Host ("  - 已移除原始 tilemcu.wasm，保留 tilemcu.wasm.gz（客户端自动解压）: {0}" -f $removedRawWasm)
Write-Host ("  - 本次拆分 SDK 支持包: {0} 个" -f $splitFiles.Count)
Write-Host ("  - 站点资产文件数: {0}，总大小: {1:N1} MB（不计 .git）" -f $assetFiles.Count, ($totalSize / 1MB))
Write-Host "  - 已校验：站点资产中单个文件均不超过 25MB"