# TileMCU（测试用例上手指南 · 原生版）

TileMCU 是一个原生 Go 桌面应用：桌面端界面完全由 [mygo](https://github.com/egoist/mygo) 的 `ui` 包在 GPU 上直接绘制，单个 Go 可执行文件即可运行；同一个程序也支持 **mygo 浏览器 / WebAssembly 模式无头启动**（`tilemcu.exe --headless` 启动本地 HTTP 链接，在浏览器里通过 WebGL 2 打开完整界面）。它把嵌入式 C / Keil 工程变成可拖动、可连线、可读执行链路的可视化积木画布，并继续编写业务代码、用真实大模型对话式生成 / 修改工程、导出完整可编译的真实厂商 HAL 工程。

> #嘉立创EDA AI生态热身赛
## 功能一览

- **原生可视化画布**：积木拖动、端口拖线、贝塞尔连线、缩放 / 平移（滚轮平移、Ctrl+滚轮缩放）、自动布局、适应窗口、右键菜单、撤销 / 重做、复制 / 删除代码块与连线。空白处左键拖动框选多个块，Ctrl/Shift 点击增减选择，Alt+左键拖动平移画布；多选后可整体拖动、批量复制/删除，或点工具栏「封装模块」把一组块自动封装成新的 C 子程序并用一个调用块替换。
- **代码块四向旋转（空格）**：选中积木后按 **空格**（或工具栏「旋转 90°」/ 右键菜单）可把卡片顺时针旋转 90°，在四个方向间循环：头在左（向右流）→ 头在上（向下流）→ 头在右（向左流）→ 头在下（向上流）。卡片、端口、文字、连线入口/出口与箭头都会随方向一起旋转，双击/拖拽/框选命中区同步使用旋转后的实际尺寸；按空格只在画布获得焦点时生效，不会干扰输入框打字。
- **逐行四向自动布局**：自动布局会先把图拆成「流单元」——每个循环（`flow.loop` / `flow.for`）以及每条由头到尾的独立链各占一行，下一个流单元从下一行开头开始；同一流单元内保持一条主链路，长工程不再全部堆成一条无限长的线。方向按 `左、右、上、下` 循环分配：**2 个循环一行头在左、一行头在右；4 个循环覆盖四个方向；8 个循环每个方向 2 个**，更多循环依此循环；分支会占用该行内的并列泳道，行与行之间不重叠，循环连线不再互相交错。
- 所有绘制在单个原生 `Draw` 回调中完成并显式裁剪到画布矩形内，移动/缩放只改变变换参数，不会重新加载画布，也不会覆盖/挡住顶栏、左侧栏、右侧检查器和状态栏。
- **五大类积木 + JSON Schema**：基础语法（变量、if/else、switch、for/while、break/continue、函数、宏）、外设驱动（GPIO/UART/I2C/SPI/定时器 PWM/ADC/DMA/外部中断）、工具逻辑（延时、位运算、数学、字符串/缓冲）、工程配置（时钟树、引脚复用、中断优先级、全局头文件）、原生 C 代码（内联语句、全局变量、自定义函数）。所有块由 JSON Schema 描述并以 `blocks_schema.json` 随工程导出，方便扩展。
- **右侧检查器与实时符号表**：修改画布或业务代码后，右侧「实时符号表」自动刷新变量、函数、子程序、宏、模块、引脚占用与冲突提示；原生 C 代码可直接引用图形块定义的变量，图形块也可调用原生 C 代码定义的函数。
- **双向转换引擎**：正向遍历积木执行流按模板生成规整 C 代码（自动处理头文件去重、作用域、变量重名）；逆向把外部 C 源码解析为积木（if/while/for/switch/break/continue/return/延时/GPIO/UART/子程序调用，并识别 `HAL_GPIO_WritePin`、`HAL_GPIO_TogglePin`、`HAL_UART_Transmit` 与标准 CubeMX `GPIO_InitTypeDef` + `HAL_GPIO_Init` 单引脚初始化），**无法识别的语句一律用原生 C 代码块完整兜底**，绝不丢失任何业务逻辑，保证导入→导出语义无损。
- **子程序（函数级画布）**：左侧「子程序」可新建 / 切换 / 删除，导入工程后支持**按源码文件分页筛选**；主画布通过「调用子程序」积木调用，**双击调用块直接展开目标子程序画布**。导入工程时解析出的每个 C 函数都会成为独立子程序画布，不会全部塞进 `main`。
- **工程文件、模板与版本管理**：顶部「工程 ▾」菜单集中提供新建（8 个内置模板：空白 / 闪灯 / 串口 / I2C / SPI / ADC / LoRa Ra-01 / UWB BU03）、打开 / 保存 / 另存为 `.tilemcu`（单文件容器，兼容旧 raw JSON）、版本历史与手动快照。每次覆盖保存前自动把上一版归档到同目录 `.tilemcu_versions/<文件名>/`，保留最近 12 份，可在版本弹窗一键恢复；支持 Ctrl+S 保存、Ctrl+Shift+O 打开、Ctrl+Shift+S 另存为。
- **未保存状态跟踪与保护**：任何积木/连线/参数/源码/业务代码编辑、模板新建、AI 生成、导入或恢复版本都会更新脏状态；顶部工程名旁与状态栏会显示醒目的「● 未保存」，保存或打开后变为「已保存」。在 AI 替换工程、模板新建、打开其他工程、导入文件夹/单文件、恢复历史版本以及关闭窗口之前，若当前工程有未保存修改，会先弹出「保存并继续 / 不保存，继续 / 取消」确认弹窗（未保存的新工程选保存会进入另存为）；撤销/重做会恢复到对应历史节点的保存基线，AI 生成的新工程会清空旧 `projectPath` 并明确标记为未保存，避免 Ctrl+S 误覆盖旧文件。
- **本地编译检查与错误定位到积木**：顶部「编译」按钮调用本机已安装的 `armclang`（Keil MDK AC6）、`arm-none-eabi-gcc` 或主机 `gcc` 对生成代码做语法检查（自动探测常见安装路径，也支持 `TILEMCU_ARMCLANG` / `TILEMCU_ARM_GCC` / `CC` 环境变量），编译器诊断按隐藏源映射还原到具体子程序与积木，可一键跳转定位；导出文件不包含任何映射标记。
- **真实厂商 SDK / HAL 插件（`sdks/`）**：真实 ST HAL / CMSIS 源码不封装进 exe，而是作为外部插件包放在软件旁的 `sdks/` 目录随软件分发；导出时按芯片匹配插件并把真实源文件、官方启动文件、链接脚本 / 分散加载文件拷贝进工程。当前已接入 `sdks/stm32f1-hal`（19 MB，221 个文件）与 `sdks/stm32f4-hal`（37 MB，299 个文件），覆盖 STM32F1 / F4 主流型号；导出工程不含伪造的 `tile_hal`，可直接用 Keil AC6 或 Arm GNU GCC 构建（已实测 F1 的 GCC / Keil 和 F4 的 GCC 构建通过）。没有已安装 SDK 插件的芯片会回退到可移植骨架并给出明确 warning。
- **卡片显示真实配置意图**：所有已配置参数的积木卡片与摘要直接显示真实含义，例如 `延时 500ms`、`OLED 初始化（I2C · 0x3C · 128x64）`、`OLED 显示：123（16x16 · 第 1 行）`、`UART 发送：hello`，不再显示「指定毫秒数」这类参数占位文字。
- **工程搜索与替换（Ctrl+F / Ctrl+H）**：搜索范围覆盖子程序名、积木标题、积木参数、业务代码和全部工程源码；结果可点击跳转到对应积木 / 源码位置，支持单条替换与全部替换（保留撤销记录）。
- **积木块剪贴板**：画布上 Ctrl+C / Ctrl+X / Ctrl+V / Ctrl+D / Ctrl+A，右键菜单同步提供入口；多选复制会保留块间连线，并支持跨子程序粘贴。
- **命令面板与快速打开（Ctrl+P / Ctrl+Shift+P）**：输入关键词筛选全部常用命令，也可直接输入子程序名或源码文件名快速跳转。
- **最近打开的工程**：打开 / 保存过的 `.tilemcu` 工程记录在「工程 ▾ → 最近打开的工程」子菜单（最多 10 个，可一键清空）。
- **真实固件烧录**：编译产出 `.elf/.bin/.hex` 后可打开烧录窗口，自动探测并调用本机 STM32CubeProgrammer / ST-LINK Utility / st-flash / OpenOCD / pyOCD / esptool，真实执行并显示输出；未安装工具时会明确提示，不伪造成功。
- **串口监视器（Ctrl+Shift+M）**：枚举本机 COM 串口并以 8N1 打开，实时显示 MCU 串口输出，支持发送文本 / AT 指令、CRLF/LF/CR 行尾、刷新串口、复制与清空日志、收发字节计数；关闭窗口自动释放串口（Windows 桌面版；浏览器版提示不可用）。
- **真实 LLM 对话式 AI 助手 + 显眼 AI 设置**：画布右下角 AI 图标打开对话面板，请求直接交给 OpenAI 兼容大模型（提示词携带当前工程快照、候选芯片、积木目录与未保存状态），不再用本地写死规则冒充 AI；支持自然语言多轮追问并反弹选项卡片（如「用 ESP 做显示屏」会先确认 ESP8266EX/ESP32 等具体型号、外设、OLED 接口、显示内容、字库与行号），再生成工程、加块、改参数、删块、加子程序、自动布局、切芯片等。高危操作（重建工程 / 切换芯片 / 删除块或子程序）只在 `proposal` 中返回，必须用户手动点击确认卡片才执行；自由文本输入「确认」不会执行。每次 AI / 手动修改都写入可溯源历史节点，可回退与回到最新，修改后自动分叉。对话记录与历史随 `.tilemcu` 工程保存。顶部栏和 AI 面板都有显眼的「AI 设置」按钮，可配置 Endpoint / Model / API Key。
- **无头启动 + 浏览器链接访问（mygo Web / WASM）**：运行 `tilemcu.exe --headless`（或 `.\build.ps1 -Headless`）会启动本地 HTTP 服务并打开默认浏览器；界面是 `GOOS=js GOARCH=wasm` 编译的 mygo 原生 WebGL 2 页面，资源在 `web/` 目录（`index.html`、`wasm_exec.js`、`tilemcu.wasm`、图标）。链接同时写入 `%APPDATA%\TileMCU\web-url.txt`，支持 `--port`、`--host`、`--web-dir`、`--no-open`。
- **23 个 Ai-Thinker 无线模块组件**：
  - LoRa 14 个：Ra-01 / Ra-01H / Ra-01S / Ra-01S-P / Ra-01SC / Ra-01SC-P / Ra-01SCH / Ra-01SCH-P / Ra-01SH / Ra-01SH-P / Ra-02 / Ra-03SCH / Ra-05 / Ra-05U；
  - 2.4G 4 个：BK2425 / CI24R1 / NRF24L01P / SI24R1；
  - RF433 2 个：Ai-SG01 / Ai-SG01-P；
  - UWB 3 个：BU01 / BU03 / BU04。
- **全量万余款 MCU 芯片库 + 搜索选择弹窗**：内置 **10,411 款芯片**（33 款手工校准引脚表的精选型号 + 2,717 款 STM32CubeMX 6.17 全量目录 + 7,661 款去重后的 51 家厂商目录型号，加上 ST 共 54 个厂商分类），覆盖 ST、GD32、ESP32/ESP8266、WCH 沁恒、STC 宏晶、雅特力、灵动、极海、国民技术、复旦微、NXP、Renesas、Microchip、Infineon、Silicon Labs、Nordic、Bouffalo、Telink、ASR、PY32 等。顶部不再使用下拉列表，而是「芯片 · 当前型号 ▾」按钮（快捷键 **Ctrl+K**）弹出选择器：支持按型号/中文厂商名（兆易、乐鑫、沁恒、宏晶、雅特力、灵动、极海…）搜索，按厂商 / 内核 / 系列分类筛选、分页浏览（每页 80 款）、展示主频/Flash/RAM/引脚数；选中确认后自动切换工程芯片并适配引脚与外设。目录行按需实例化，只有当前工程和已选芯片才会生成完整引脚/外设表，启动与搜索保持轻量。
- **业务代码与源码编辑**：
  - 中间「生成代码」页只读预览全部生成文件并可复制全文；
  - 中间「业务代码」页编写工程级 C 代码（全局变量、辅助函数、状态机等），写入生成 `main.c` 的用户业务代码区；
  - 左侧「源码」页可添加已有 `.c/.h`、新建 `.c`、打开源码弹窗编辑保存（Ctrl+S）；导入的原工程文件（含 GBK 编码文件）会按原编码写回。
- **AI 对话式助手**：中文自然语言直接驱动真实大模型（OpenAI 兼容 `/v1/chat/completions`）。顶部栏「AI 设置」和 AI 面板内「AI 设置」均可打开配置弹窗，修改 Endpoint / Model / API Key 并立即保存；未配置 Key 时面板会显示红色横幅和「去设置」按钮，AI 调用前也会明确提示。对话中的芯片候选由芯片库实时搜索注入提示词，型号不完整时由模型反问完整型号卡片；生成工程前对高危操作弹确认卡并提醒未保存状态。请求会自动关闭推理模型的思考模式（兼容 DashScope 的 `enable_thinking` 与 vLLM 的 `chat_template_kwargs`），超时 240 秒。
- **引脚图弹窗**：左右布局小窗——左侧大图显示芯片全部引脚（未占用 / 已占用 / 冲突 / 系统晶振着色），右侧显示所选引脚说明、所有占用位置与冲突修复按钮；不跳出主界面。
- **工程体检与冲突修复**：右侧面板列出引脚冲突、无效子程序调用、重复模块初始化，并给出可点击的一键修复（改到空闲引脚或删除冲突块），保留撤销记录。
- **统一工程模型与单目标导出**：顶部「工程设置」弹窗集中配置工程名、芯片、目标平台（Keil MDK-ARM / CMake / 裸机 Makefile）、工具链（armcc5 / armcc6 / arm-none-eabi-gcc）、C 标准、优化等级、浮点 ABI、宏定义、头文件路径、链接脚本/分散加载文件、启动文件与依赖库。**导出时只生成工程设置里选中的那一个目标平台**，不会把三套构建系统一股脑全写出来：
  - Keil：只生成 `MDK-ARM/<工程名>.uvprojx`、启动文件 `Core/Startup/startup_armasm.s` 与分散加载文件 `Core/Linker/generated_flash.sct`；`.uvprojx` 写入完整片上内存布局（IROM/RAM）、`<umfTarg>0</umfTarg>` 与可用的两区域堆栈启动代码，Keil AC6 可直接 Build 出 `.axf`；
  - CMake：只生成 `CMakeLists.txt`、`cmake/*.cmake`、`Core/Startup/startup_gnu.s` 与 `generated_flash.ld`；
  - 裸机 Makefile：只生成 `Makefile`、`Core/Startup/startup_gnu.s` 与 `generated_flash.ld`；
  - **导出目标与目录记忆**：顶部「导出工程」首次点击弹出导出设置（选择目标 + 导出目录）；导出成功后把目标目录与目标平台写回工程配置并记录到本机（`%APPDATA%\TileMCU\export_state.json`）。之后点击「导出工程」会直接按上次目录一键更新，不再弹窗；右侧 `▾` 或工程菜单可随时切换目标 / 目录。同一目录切换目标重新导出时，会自动清理上一次目标生成的过期构建文件，同时保留源码与导入的原工程文件。
  - 自动为 Cortex-M 生成启动文件（GNU `.s` / armasm `.s`）与链接脚本（`.ld` / `.sct`），芯片资源自动匹配。
- **杂乱 Keil / C 工程导入导出**：
  - 工程级导入：任意杂乱工程文件夹，自动识别芯片与模块线索，保留原工程全部源码 / 工程文件，拆分 C 函数为子程序画布并逆向生成图形块，识别 `main()`；同时解析 `.uvprojx` 或 `CMakeLists.txt` 中的目标芯片、工具链（armcc5/armcc6/GNU）、优化等级、C 标准、宏定义、头文件路径与分散加载/链接脚本，自动填入「工程设置」；
  - 文件级导入：顶部「导入文件」选择任意单个 `.c/.h`，C 函数逆向解析为图形块 + 原生 C 兜底块，`ImportReport` 统计已识别块数与兜底块数；
  - 导出：导入工程会保留全部原文件与原目录结构，并在 `TileMCU/` 子目录输出新生成的代码工程与 `project.tilemcu.json`；全新工程直接输出完整可编译 C 工程（`Core/`、`drivers/`、启动文件、链接脚本、`README.md`，以及当前所选目标平台对应的 Keil / CMake / Makefile 文件）。
- **其他**：深浅主题切换、软件内上手指南、状态栏进度提示、文件拖入窗口直接导入文件夹。

## 构建与运行

要求：Windows 10/11，Go 1.27.5 及以上；原生 GPU 绘制不依赖 WebView2。

```powershell
cd D:\tilemcu

# 常规测试（离线，约 40 秒；含真实 SDK 生成、ARM GCC / Keil 语法检查与编译器映射）
go test ./...

# 实时调用 AI 接口的集成测试（可选，约 25 秒）
$env:TILEMCU_LIVE_AI = "1"
go test -run TestLiveAIGenerate -v .
Remove-Item Env:TILEMCU_LIVE_AI

# 构建：先生成浏览器版 web/（GOOS=js GOARCH=wasm），再构建纯 GUI 原生 exe
.\build.ps1
# 只重建原生 exe（沿用已有 web/）：.\build.ps1 -SkipWeb

# 构建并立即启动桌面窗口
.\build.ps1 -Run

# 启动桌面版（可直接带一个工程文件夹参数，启动后自动导入）
.\tilemcu.exe
.\tilemcu.exe D:\Ai-Thinker-LoRa-Driver\Ra-01\STM32F103C8T6-PingPong

# 无头启动浏览器 / WASM 版：启动本地 HTTP 服务并自动打开默认浏览器
.\tilemcu.exe --headless
.\tilemcu.exe --headless --port 17890 --no-open
# 链接同时写入 %APPDATA%\TileMCU\web-url.txt；也可用 .\build.ps1 -Headless
```

> 真实 SDK 资源：`sdks/stm32f1-hal/` 与 `sdks/stm32f4-hal/` 是随软件分发的外部 HAL/CMSIS 插件目录，导出工程时由 `sdk.go` / `codegen_real.go` 读取并拷贝到目标工程；不要把它们嵌入 exe。浏览器版资源生成在 `web/`（`index.html`、`wasm_exec.js`、`tilemcu.wasm`、`icon.svg`、`icon.png`）。
>
> 图标资源：`assets/icon.svg` 是M 电路走线矢量，`assets/icon.png` 由它导出为 512×512 透明底 PNG（窗口图标与左上角 Logo 共用），`assets/icon.ico` 为 16–256 多尺寸透明 ICO；`assets/icon.rc` 通过 `windres` 编译成 `rsrc_windows_amd64.syso` 后嵌入 exe 资源。修改图标后可用 `windres -i assets/icon.rc -O coff -o rsrc_windows_amd64.syso`（在 `assets` 目录内执行）重新生成资源文件。

## AI 接口配置

默认接口已内置（OpenAI 兼容接口），配置文件 `ai.local.json` 通过 `go:embed` 编入可执行文件并已被 `.gitignore` 忽略。程序按以下优先级合并配置：

1. 内置 `ai.local.json`（默认 endpoint / model / key）；
2. 界面顶部栏或 AI 对话面板里的「AI 设置」弹窗保存的 `%APPDATA%\TileMCU\ai.json`；
3. 环境变量 `TILEMCU_AI_ENDPOINT` / `TILEMCU_AI_KEY` / `TILEMCU_AI_MODEL`。

AI 对话完全由真实 LLM 驱动：`ai_chat_llm.go` 发送包含工程快照、候选芯片和积木目录的系统提示词，解析模型返回的 `reply / card / actions / proposal`；没有配置 API Key 时不会偷偷回退到本地假规则，而是返回 `NeedsAISettings=true` 并提示打开 AI 设置。

## 目录结构

```
tilemcu/
├─ main.go          # 原生入口：mygo 窗口、图标、文件拖入、启动参数、--headless 分派
├─ web_server.go    # 无头模式：本地 HTTP 服务、静态 wasm 资源、URL 写入与自动开浏览器（!js）
├─ web_server_js.go # 浏览器构建下的无头入口桩
├─ app.go           # 应用状态、撤销/重做、校验与冲突修复、导入导出、AI 设置与异步 LLM 调用
├─ ui.go            # 主界面：顶栏、左侧积木/子程序/源码、画布/代码/业务代码、右侧检查器、状态栏
├─ ui_ai_chat.go    # 右下角对话式 AI 面板（卡片、输入、忙碌态、缺 Key 提示）与 AI 设置弹窗
├─ ai_chat_llm.go   # 真实 LLM 对话协议、动作执行、高危 proposal 拦截、历史留痕与同步入口
├─ ai_chat.go       # 旧本地对话状态机（保留兼容原语/旧数据，UI 不再使用）
├─ sdk.go           # 外部 sdks/ 真实厂商 SDK 插件扫描、芯片匹配与 manifest 解析
├─ codegen_real.go  # 真实厂商 HAL 工程生成：HAL/CMSIS/启动/链接拷贝、单目标过滤、main/BSP 适配
├─ templates/bsp_stm32.c # 真实 STM32F1/F4 HAL BSP 模板
├─ sdk_real_test.go # STM32F1/F4 真实 SDK 生成与单目标导出测试
├─ web_server_test.go # 无头模式静态资源、MIME 与端口测试
├─ ai_chat_llm_test.go # 真实 LLM 协议 mock 测试：ESP 追问、高危确认、8051、加块/子程序、缺 Key
├─ ui_dialogs.go    # 原生弹窗：引脚图（左图右信息）、源码编辑、上手指南等
├─ search_replace.go # 全局工程搜索与替换：子程序/积木/业务代码/源码文件，可撤销替换
├─ clipboard.go     # 积木块剪贴板：保留连线、跨子程序粘贴、剪切与原地复制
├─ recent.go        # 最近打开的工程持久化（最多 10 条）与工程菜单子菜单
├─ flash.go / ui_flash.go # 真实烧录工具探测、参数构造、执行与烧录对话框
├─ serial.go / serial_windows.go / serial_stub.go / ui_serial.go # 串口监视器：COM 枚举、8N1 读写、发送与日志
├─ ui_unsaved.go    # 未保存脏状态、确认弹窗、保存/放弃/取消流程
├─ chip.go          # 精选芯片（手工引脚表/系统引脚）与提示词芯片识别（DetectChipFromPrompt / ResolveAIChip）
├─ chip_catalog.go  # 全量 10,411 款芯片目录：嵌入 TSV、按需实例化、轻量索引、搜索评分与厂商/内核/系列分类
├─ chip_catalog_test.go # 全量目录、中文厂商搜索、分类筛选、分页、芯片识别与 Keil 映射回归测试
├─ ui_chip_picker.go # 芯片选择弹窗：搜索、分类侧栏、分页列表、选中确认
├─ ui_extra.go      # 多选/框选、批量操作、封装子程序、实时符号面板、工程设置弹窗、单文件导入
├─ canvas.go        # 自绘画布：四向旋转卡片、旋转后端口映射、贝塞尔连线（按端口法线出入）、箭头、画布裁剪、命中测试、框选/多选拖拽/平移/缩放
├─ layout.go        # 自动布局：循环/链拆分为流单元逐行排布、左/右/上/下四向轮转分配、分支泳道与长链换行不重叠
├─ model.go         # 工程/画布/积木/连线数据模型（Block.Rotation）、ProjectSettings、深拷贝与撤销快照
├─ project_model.go # 统一工程抽象模型（芯片/源文件/编译选项/依赖库/平台目标）
├─ blocks.go        # 五大类积木定义库与参数、摘要、端口、代码模板、匹配规则
├─ blocks_schema.go # 积木 JSON Schema 导出（blocks_schema.json）
├─ symbols.go       # 实时符号表（变量/函数/子程序/宏/模块/引脚/头文件/冲突）
├─ modules.go       # 23 个 Ai-Thinker 模块组件与驱动头文件生成
├─ codegen.go       # 正向代码生成：main.c、blocks.c、tile_app_config.h、tile_hal、board_pins 等
├─ reverse.go       # 逆向引擎：C 源码 → 积木（模式匹配 + 原生 C 代码块无损兜底）
├─ platform.go      # 平台适配层：Keil .uvprojx / CMake / Makefile、启动文件与链接脚本
├─ keil_config.go   # Keil .uvprojx / CMakeLists.txt 工程配置解析并写入统一工程模型
├─ project_file.go  # .tilemcu 单文件容器、原子保存、版本快照归档/恢复
├─ templates.go     # 8 个内置工程模板（blank/blink/uart/i2c/spi/adc/lora/uwb）
├─ compile.go       # 本地编译器探测、语法检查、诊断解析与积木源映射定位
├─ compile_dialog.go # 「编译」弹窗：编译器选择、诊断卡片、一键定位到积木
├─ ui_workspace.go  # 工程菜单、模板弹窗、版本历史弹窗、打开/保存工程
├─ import.go        # 杂乱工程扫描、编码识别（UTF-8/GBK）、C 函数解析与子程序拆分、单文件导入
├─ export.go        # 单目标导出、导出清单与旧目标文件清理、原工程文件保留（按原编码写回）、导出目录记忆
├─ export_ui.go     # 导出设置弹窗（目标卡片 / 目录选择）与一键更新导出逻辑
├─ ai.go            # AI 提示词、OpenAI 兼容请求、JSON 解析、积木类型归一化与别名
├─ theme.go         # 深色/浅色配色
├─ core_test.go     # 模块/芯片、demo gcc 编译、杂乱工程导入导出、AI 解析、冲突修复、撤销测试
├─ architecture_test.go # 架构测试：逆向导入编译运行、兜底块、符号表、新积木、单目标导出、Keil XML 内存/scatter
├─ roadmap_test.go  # 路线图测试：工程文件/版本、8 模板编译、GD32/ESP32、Keil/CMake 配置、HAL 逆向、导出切换清理、导出目录记忆、本地编译错误定位、Keil UV4 实机构建（已安装时）
├─ ai_live_test.go  # 可选的真实 AI 接口生成测试（TILEMCU_LIVE_AI=1）
├─ build.ps1        # 发布构建脚本：web/WASM + 原生 -H=windowsgui 纯 GUI 子系统，支持 -Headless
├─ assets/          # icon.svg / icon.png / icon.ico / web_index.html 模板，以及全量芯片目录 TSV
├─ sdks/            # 外部真实厂商 SDK 插件：stm32f1-hal/（221 文件）、stm32f4-hal/（299 文件）
├─ web/             # build.ps1 生成的浏览器/WASM 静态站点（index.html、wasm_exec.js、tilemcu.wasm）
└─ go.mod / go.sum / README.md
```

## 导入与导出说明

- 样例工程 `D:\Ai-Thinker-LoRa-Driver\Ra-01\STM32F103C8T6-PingPong` 导入后会保留 80 个原工程文件（`.c/.h/.s/.uvprojx/.uvoptx/.bat/.md` 等），识别 54 个函数 / 53 个子程序画布并自动识别为 STM32F103C8T6；`USER/main.c` 的 GBK 中文注释在软件内正常显示与编辑，导出时恢复 GBK 编码写回。
- 导出导入工程时，原文件写到导出目录根下保持相对路径不变，新生成工程写到 `TileMCU/` 子目录；原始 `USER/main.c` 不会被覆盖，方便对比与继续在原 Keil 工程里编译。
- 全新工程（未导入）按目标平台只生成一套构建文件：选 Keil 时用 uVision 打开 `MDK-ARM/<工程名>.uvprojx` 直接 Build（已用本机 Keil AC6 V6.22 验证 0 error 产出 `.axf`）；选 CMake / Makefile 时生成对应 GNU 工具链文件，并可用 `gcc` 构建主机仿真可执行文件验证逻辑。无线模块驱动头文件为可编译占位实现，面向真实硬件时替换为 `D:\Ai-Thinker-*-Driver` 对应模块目录中的官方驱动即可。
- 如果之前的工程已经导出过，软件会从 `.tilemcu` 的 `exportDir` 或 `%APPDATA%\TileMCU\export_state.json` 恢复上次导出目录；打开旧工程后直接点「导出工程」即可覆盖更新上次的导出，想换目录或换目标点导出按钮右侧 `▾`。

## 性能说明

- 画布内容全部在单个原生 `Draw` 回调内用 `Painter` 绘制，平移/缩放只改变变换参数，不会重新初始化画布或触发加载动画；所有积木、连线、网格和选择框都显式裁剪到画布窗口矩形，不会溢出到顶栏/侧栏；采用虚拟画布裁剪，视口外的积木与连线直接跳过绘制，导入的大工程通过左侧「子程序」按源码文件分页，只列出当前文件的函数画布。
- 旋转/自动布局回归测试在 `layout_test.go`：覆盖 2/4/8 个循环（分离与顺序串联）的方向分布、头在左/右校验、逐行不重叠、链一行排布、旋转四向循环与中心保持、空格旋转的撤销恢复。
- 每次帧构建只做轻量布局计算；导入扫描、导出写盘、AI 网络请求、本地编译检查都在后台 goroutine 执行，完成后回到主线程刷新界面。
