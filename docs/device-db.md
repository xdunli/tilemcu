# TileMCU 外部器件数据库与覆盖率看板

本页说明 TileMCU 的版本化外部器件数据库（`assets/device_db.json`）、驱动支持状态分级、厂商资料导入器，以及自动生成的覆盖率看板。

> 结论先行：当前目录可检索 **10,413 个型号 / 51 家厂商**，但“能搜到”不等于“驱动已移植”。当前只有 **73 个 curated 型号**（原有 34 + 外部数据库新增 39）进入固件支持列表，状态均为 `ported`（已具备真实 BSP/导出模板与 SDK 解析，**尚未完成目标板硬件验证**，所以 `verified = 0`）；其余 **10,340 个目录条目为 `selection_only`**，只提供选型/引脚/内存等参数，不宣称驱动可用。

## 状态分级

| 状态 | 含义 | 是否进入固件支持列表 |
| --- | --- | --- |
| `verified` | 有编译/测试/上板验证证据记录 | 是 |
| `ported` | 有真实 BSP/导出模板与架构支持，等待目标板验证 | 是 |
| `selection_only` | 只有型号/选型目录参数，驱动尚未移植 | 否 |
| `unsupported` | 无公开 datasheet/SDK，或明确不支持；禁止编造驱动 | 否 |

合并优先级固定为 `verified > ported > selection_only > unsupported`，导入操作不会把已有 `ported`/`verified` 记录降级。

## 目标 MCU 家族覆盖

| 家族 | 目录型号 | curated（ported） | selection_only |
| --- | ---: | ---: | ---: |
| NXP i.MX RT | 140 | 2 | 138 |
| NXP LPC | 240 | 1 | 239 |
| TI MSPM0 | 56 | 2 | 54 |
| TI MSP430 | 19 | 1 | 18 |
| TI TM4C | 16 | 1 | 15 |
| Nordic nRF52 | 14 | 2 | 12 |
| Nordic nRF53 | 3 | 1 | 2 |
| Nordic nRF91 | 4 | 1 | 3 |
| Raspberry Pi RP2040/RP2350 | 3 | 2 | 1 |
| AVR ATmega/ATtiny | 26 | 3 | 23 |
| Microchip SAMD | 50 | 1 | 49 |
| Microchip PIC | 142 | 2 | 140 |
| Renesas RA | 124 | 1 | 123 |
| Renesas RX | 24 | 1 | 23 |
| Renesas RL78 | 62 | 1 | 61 |
| Infineon XMC | 69 | 1 | 68 |
| Infineon PSoC | 237 | 1 | 236 |
| WCH CH32V | 81 | 3 | 78 |
| WCH CH32F | 17 | 1 | 16 |
| Nuvoton M0/M4 | 199 | 2 | 197 |
| GD32 其他系列 | 754 | 6 | 748 |
| APM32 | 140 | 1 | 139 |
| HC32 | 130 | 1 | 129 |
| MM32 | 186 | 1 | 185 |
| N32 | 139 | 1 | 138 |
| BL602/BL808 | 4 | 2 | 2 |
| WinnerMicro W806 | 2 | 1 | 1 |

新增的 39 个代表性型号覆盖上表全部目标家族，记录中包含引脚、外设、封装、频率、Flash/RAM、官方 SDK/数据手册链接、`source` 与 `protocolLevel` 等字段；软件即可在 `ListChips()` / `ChipByName()` 中找到它们，并可通过架构导出链路生成真实工程。`TestExternalDeviceDBAllEntriesGenerateRealProject` 会逐一验证 39 个型号都能解析 SDK Pack 并生成非空真实工程。

## 自动生成覆盖率看板

```powershell
go run . device-coverage --out docs --json
```

产物：

- `docs/device-coverage.html`：离线可打开的静态看板（总览卡片、目标家族覆盖、厂商覆盖、状态定义）
- `docs/device-coverage.json`：机器可读汇总（便于 CI/脚本消费）

也可以直接运行 `TestDeviceCoverageReportWritesHTMLAndJSON` 与 `TestCLIDeviceCoverageAndImport` 验证看板与 CLI。

## 导入厂商资料（CMSIS-Pack / Arduino core / 立创 EDA）

导入器默认把新记录标记为 `selection_only`，因为“拿到型号/板卡/物料元数据”不等于“TileMCU 已有该芯片驱动”。

```powershell
# CMSIS-Pack PDSC（型号、Core、IROM/IRAM）
go run . device-import --type cmsis-pdsc --file Vendor.pdsc --out assets/device_db.json

# Arduino core 的 boards.txt
go run . device-import --type arduino-boards --file boards.txt --out assets/device_db.json

# 立创EDA/LCSC BOM CSV（支持中文或英文列名）
go run . device-import --type lcsc-csv --file bom.csv --out assets/device_db.json
```

不传 `--out` 时只预览解析结果，不写文件。写入前会执行 `ValidateDeviceDB` 校验状态合法性、重名、`ported/verified` 必须带 Core/引脚、`verified` 必须有验证证据等约束；校验失败不会落盘。

## 已知边界

- 目录中 10,340 个 `selection_only` 型号尚未移植各自驱动；它们可被搜索/选型，但生成固件前必须先按官方资料补齐 BSP 与导出模板并升级状态。
- `verified = 0`：新增 39 个 `ported` 型号已通过 SDK 解析与工程生成测试，但还没有逐型号在真实开发板上烧录验证；在拿到验证记录前不会标 `verified`。
- 外部数据库目前经 `core_catalog.json` 同步 73 个 curated 型号到浏览器端；`selection_only` 的导入记录用于桌面端选型/覆盖率统计，浏览器端导入与在线呈现尚未接入。
