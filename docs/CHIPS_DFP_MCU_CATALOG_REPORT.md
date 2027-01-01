# DFP MCU 缺口批次接入报告（2026-12-28）

## 范围与数量

- 证据源：`missing_sdk_targets_real_dfp_ready.csv`（1063 行；`type=MCU`）。
- 去重：34 行为 Toshiba `txz*aplus` / `txzplus*a` 重叠 pack 的同名目标（同一型号只保留一个 catalog 条目，`source_packs` 记录全部来源 pack）。
- 排除 1 条：`ARMCM0P`（Holtek HT32F675x5_DFP 中的 CMSIS 通用模板设备，不是具体 MCU；同 pack 真实型号 HT32F675xx 在 manifest 中 header/defines/startup 为空），列入 blocked CSV。
- **新增接入芯片目录：1028 个唯一真实 MCU 型号**（覆盖 1062 条源行）。
- 型号逐条字段推导依据：`assets/chips-dfp-mcu-provenance.csv`；blocked 明细：`assets/chips-dfp-mcu-blocked.csv`；官方来源与 HTTP 证据：`assets/chips-dfp-mcu-sources.csv`；每 vendor 编译抽样记录：`assets/chips-dfp-mcu-build-samples.csv`。

## 字段推导口径（只使用官方 DFP/manifest/PDSC/设备头，不猜测）

- Core：manifest `target.core`（非空时）否则 PDSC `<processor Dcore>`（1063/1063 可得）。
- ClockMHz：PDSC `<processor Dclock>` 折算 MHz（1061/1063 可得；SinoWealth `SH32F9861`、`SH32F9B00` 的 PDSC 无 Dclock，catalog clock=0 并标 `clock_mhz` blocked）。
- FlashKB/RAMKB：manifest `flash_kb/ram_kb`；为 0 时从 PDSC `<memory>` 机械推导（ADuCM362/363、Ambiq AP330/AP510、SinoWealth SH3xF2xx 等 30 条均补齐）。nRF52840_xxAA 的 harvest 值误取外部 IROM2 ExtFlash=131072KB，已按 PDSC IROM1 `0x00100000` 修正为 1024KB。
- 外设：对每个目标的 DFP 设备头执行 `arm-none-eabi-gcc -E -dM`，从实际 `*_BASE` / `pADI_*` 实例宏提取 UART/USART/UARTE/LPUART/LEUART、I2C/TWI、SPI/TSPI、TIM/TIMER/WTIMER/LPTIM/T32A/TMR、ADC/SAADC/VADC 实例；另由 `EXTI*`/`PWM*` 宏及 PDSC 的 `ExtInt`/`PWM` feature 推导 flags。1037/1063 可展开；其余 26 条标 `peripherals`/`flags` blocked。未映射/未展开的单项列（如 Silabs SPI=USART 复用、XMC USIC、Megawin 头未含外设寄存器头）留空并逐项记入 blocked CSV，不推断实例。
- Pins：DFP manifest/PDSC 不提供引脚名/复用表；PDSC 仅有封装 feature 与引脚数（记录在 provenance `package_features`/`pin_count_pdsc` 供核对），**不写入 catalog**，避免 `arm:N` 生成占位引脚名；全部 1028 条标 `pins` blocked，`catalogPins` 已修复空 pin 代码不再生成 6 个占位引脚。
- Family/FamilyLabel：沿用同 vendor 既有官方 catalog 的 family id/label。

## 官方来源核验

- 76 个 pack（15 个 vendor），访问日期 2026-12-28；逐 pack URL/HTTP 状态/最终 URL 见 `assets/chips-dfp-mcu-sources.csv`。
- 结果：75 个 HTTP 200 + 1 个 HTTP 206（Infineon TLE984x，分段 GET 探测）；无失败 pack。
- 修正 2 个 manifest.source 拼接缺 `/` 的 Toshiba 链接（`toshiba-txz4aplus-m4k1-dfp`、`toshiba-txzplus3a-m3h1-dfp`，按 PDSC `<url>` 基址 + pack 文件名拼接后复测 200）。Megawin 并行探测超时，串行复测 4 个 pack 均 200。

## 代码修复（均走现有 chip catalog / DFP codegen 链路）

- `internal/app/codegen_dfp.go`
  - `dfpAdaptBSPCMSSource`：适配 Silabs 等 `static inline SystemCoreClockUpdate` 头文件（避免弱定义重定义）；对未声明 `SystemCoreClock` 的 DFP（ADI ADuCM302x/355、MindMotion、Megawin、SinoWealth 等）注入 extern 或弱兜底定义（仅当 DFP 无 strong 定义时）。
  - `dfpFilterSystemSources`：支持 `startup_arm_startup_*`、`*_keil` 等启动名与多子系列 system_*.c 匹配（Nordic、SinoWealth SH3xF9xx），支持目标名/头文件目录 hint（ADI ADuCM3029-1/-2 变体），避免多个 system_*.c 重复定义。
  - `dfpVendorSourceClosure`：把 system_*.c 直接调用的同 pack 非 system 驱动源（如 Holtek `ht32f4913_crm.c`）纳入编译。
  - `dfpCMSISDSPFilesOpts`：当厂商头引用 `arm_math.h` 时复用本地 DFP 自带的官方 CMSIS-DSP 头（Silabs EFM32HG/TG11B/EZR32HG 等），无伪造头文件。
  - 启动文件兼容别名：GCC 启动表符号 `g_pfnVectors` 按厂商 SystemInit 实际引用补充 `__Vectors` / `__vector_table` 别名（Silabs、ADI ADuCM355）。
  - 宏修正：Geehy APM32F0xx/APM32E030 大小写密度宏补全；GD32E50x `GD32E50X_HD` / `GD32E50X` 及 RTC RTE 宏规避；RTE 补 `RTE_DEVICE_STDPERIPHERALS_PMU/FMC/MISC`。
- `internal/app/codegen_real.go`：Makefile/CMake 对含空格 SDK include 路径加引号（Megawin `Board Support/...`）。
- `internal/app/compile_firmware.go`：传给 make 的工具链路径转正斜杠，避免 POSIX shell 吃反斜杠。
- `internal/app/sdk.go`：DFP 索引对磁盘 pack 校验 header/startup 是否存在，真实设备 pack 优先于只有 manifest/header 的 GeckoPlatform 元包（修复 MGM12 解析到空 startup pack）。
- `internal/app/chip_catalog.go`：空 pin code 不生成占位引脚；注释同步。

## manifest 数据修复（仅修正官方文件路径/字段）

- `sdks/nordic-nrf-devicefamilypack/manifest.json`：nRF52832_xxAB 启动文件由误指的 nrf51 改为同 pack 官方 `*_nrf52.s`；nRF52840_xxAA flash_kb 131072→1024（PDSC IROM1）。
- `sdks/megawin-cm3-dfp/manifest.json`、`sdks/megawin-cm0plus-dfp/manifest.json`：PDSC compile header 误指向 `system_*.h`，改为同目录真实设备头 `mg32f10x.h` / `mg32f157.h` / `mg32l003.h`。
- `sdks/toshiba-txz4aplus-m4k1-dfp/manifest.json`、`sdks/toshiba-txzplus3a-m3h1-dfp/manifest.json`：source 链接缺 `/` 修正。

## 验证结果

- `go test ./internal/app -run '^TestChipDFPMCU' -count=1` → PASS（3 项：1028 条 catalog/DFP 解析、15 vendor 真实头/启动文件生成、不可猜测边界+blocked 原因；加样本记录测试共 4 项）。
- 15 个 vendor 代表型号执行 `tilemcu compose ... --strict --json` + `tilemcu build ... --compiler arm-none-eabi-gcc --json`：全部 errors=0 / warnings=0，状态“编译验证通过、待上板”（明细见 `assets/chips-dfp-mcu-build-samples.csv`）。
- 发现并记录的既有无关测试失败（非本批改动导致）：`TestReloadChipCatalogData`、`TestCatalogChipMaterialization`、`TestChipPickerSearchAndClassification`、`TestAllCatalogCortexMChipsResolveSDK`（现有 curated/catalog 与重构后 SDK 索引数据问题，本批新增测试全部通过）。

## 仍 blocked

- `assets/chips-dfp-mcu-blocked.csv` 共 2342 行：
  - `model_excluded` 1：ARMCM0P（CMSIS 模板设备）。
  - `compile_blocked` 152 个唯一型号（vendor DFP 自身 GCC 限制，具体文件与原因见 CSV）：
    - Puya 35：PY32F001Cx4 缺 py32f001x4.h；5 个型号 py32f0xx.h 无选择分支；PY32F071Ex6 子头文件名带空格；system_py32f040/071/072.c 引用 DFP 未包含的 HAL RCC_* 宏。
    - Toshiba 67：TXZ3A+/4A+ 系列 system_*.c 只为 __CC_ARM/__ICCARM__ 定义 FLASH_API_RAM/ROM/SIZE_FLASH_API，无 __GNUC__ 分支。
    - SinoWealth 15：SH3xF2xx system_*.c 的 SystemInit 在 #ifdef DEFAULT_SYSTEMINIT 内且未包含 CFG/设备头。
    - GigaDevice 12：GD32C10x/GD32E10x 头文件要求板级宏 GD32C103*_EVAL/START 或 HXTAL_VALUE（PDSC 未提供）。
    - Infineon 13：TLE984x/985x/986x/987x system_tle98xx.c 只支持 ARMCC/IAR（#error Unsupported compiler）。
    - Geehy 6：APM32E030G4 头文件无 x4 分支；APM32F030G4/F070*/F071* 无对应 density/子头。
    - Megawin/KungFu 4：MG32L003* system_mg32l003.c 引用 RCC_* 但未包含 mg32l003_rcc.h，mg32l003_conf.h 缺失。
  - `field_blocked` 2189：pins 1028、spis 570、i2cs 163、timers 137、uarts 119、adcs 118、peripherals+flags 26、clock_mhz 2。
