<div align="center">

<img src="assets/icon.png" width="170" alt="TileMCU logo">

# TileMCU

**拖拽一下，单片机开发如此简单。**

在浏览器或桌面端拖积木、看引脚、写代码、做体检，需要时让 AI 一起改；画完导出完整 Keil、CMake、Makefile 等标准 C 工程，回到熟悉的 IDE 继续开发。

![Website](https://img.shields.io/badge/website-tilemcu.com-1F8A70?style=for-the-badge&logo=googlechrome&logoColor=white&labelColor=000000) ![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=000000) ![WebAssembly](https://img.shields.io/badge/WebAssembly-browser%20IDE-654FF0?style=for-the-badge&logo=webassembly&logoColor=white&labelColor=000000) ![STM32](https://img.shields.io/badge/STM32-ARM%20Cortex--M-03234B?style=for-the-badge&logo=stmicroelectronics&logoColor=white&labelColor=000000) ![License](https://img.shields.io/badge/license-AGPL--3.0-3DA639?style=for-the-badge&labelColor=000000)

**[官网](https://tilemcu.com)** &nbsp;·&nbsp; **[在线编辑器](https://go.tilemcu.com)** &nbsp;·&nbsp; **[文档站](https://docs.tilemcu.com)** &nbsp;·&nbsp; **[GitHub](https://github.com/xdunli/tilemcu)** &nbsp;·&nbsp; **[功能总览](#功能总览)** &nbsp;·&nbsp; **[快速开始](#快速开始)** &nbsp;·&nbsp; **[命令行](#命令行与-agent-接口)** &nbsp;·&nbsp; **简体中文** &nbsp;·&nbsp; **[English](README_EN.md)**

</div>

<br>

<div align="center">

![TileMCU desktop editor](assets/readme/editor.webp)

<sub>桌面端主界面：左侧积木库、中间可视化流程画布、右侧属性 / 工程体检 / 引脚占用</sub>

</div>

<br>

> #嘉立创EDA AI生态热身赛
## 功能总览

TileMCU 是一款面向嵌入式开发的**图形化编程与工程管理工具**。它把单片机工程变成可拖动、可连线的积木画布，也允许在「生成代码」和「业务代码」中直接查看、修改标准 C 代码。从新建模板、AI 生成、导入已有 Keil 工程，到引脚检查、编译烧录、串口调试和最终导出，都在同一个工作区完成。

| 维度 | 当前内置 |
|---|---|
| 芯片目录 | **10,412** 款 MCU，覆盖 STM32、STC、CH32、ESP32、ESP8266、GD32、AT32、NXP、TI 等系列 |
| 工程模板 | **803** 套，覆盖基础示例、课程设计、毕业设计、传感采集、通信组网、电机控制等 |
| 通信模组 | **224** 款，覆盖 LoRa、2.4G、RF433、UWB、Wi-Fi、蓝牙、NB-IoT 等 |
| 积木目录 | **49,317** 个积木定义（通用核心积木 + 厂商 / 型号专属积木） |
| 导出目标 | **12** 种：Keil、CMake、Makefile、IAR、STM32CubeIDE、MounRiver、PlatformIO、VS Code、SES、Eclipse CDT、Microchip Studio、纯源码 |
| 运行形态 | Windows 桌面端（内置编译 / 烧录 / 串口）+ 浏览器 WASM 版（可安装为 PWA，适配手机） |

核心不是“只生成一段示意图代码”，而是把**积木关系、引脚占用、芯片资源、代码生成和工程文件**放在同一套模型里。画布上的操作会同步落到真实 C 代码，代码体检也能反过来定位到具体积木。

## 设计模型

<p align="center"><img src="assets/readme/lora.png" alt="LoRa CAD low-power wakeup project in TileMCU" width="900"><br><sub>真实 LoRa 低功耗 CAD 唤醒工程：积木链、引脚占用与右侧工程体检保持同步</sub></p>

TileMCU 的工作区围绕三件事展开：

| 层 | 在界面里的位置 | 负责什么 |
|---|---|---|
| 画布 | 左侧积木库 + 中间可视化画布 | 拖拽积木、连接执行链、表达条件 / 循环 / 子程序 |
| 代码 | 生成代码 / 业务代码页签 | 从积木渲染标准 C；也允许手写业务逻辑和附加源码 |
| 工程 | 右侧属性面板 + 工程设置 | 芯片、引脚、外设资源、目标平台、编译与链接配置 |

所有视图共用同一份 `.tilemcu` 工程数据：

```text
模板 / 导入 / AI / 画布编辑
          ↓
   .tilemcu 工程模型   ←→   校验 / 工程体检 / 引脚占用
          ↓
 标准 C 代码 + 芯片启动文件 + HAL / SDK 驱动
          ↓
 Keil / CMake / Makefile / IAR / PlatformIO …
```

因此换一种打开方式，工程还是同一份：桌面端可以本地编译烧录，浏览器端可以预览代码、编辑积木并导出工程 ZIP，CLI 可以无头批量校验、修复、导出和构建。

## 图形化画布

![TileMCU block editor](assets/readme/editor.webp)

- **拖拽与连线**：从左侧拖出积木，拖动输出端点到输入端完成连线；也可以依次点击两个端点连线。端点会自动吸附，连线经过的积木关系清晰可见。
- **编辑效率**：支持框选、Ctrl 多选、Shift 沿链路头尾全选、Delete / Backspace 删除、Ctrl+C / X / V 复制剪切粘贴、Ctrl+D 复制块、空格旋转、撤销重做和命令面板。
- **画布导航**：滚轮 / 双指缩放、拖动平移、右下角缩略图导航（可点击跳转或拖动）；支持一键自动布局，循环体按行列展开。
- **智能接线**：支持一键串联选中积木、在连线中插入积木时自动完成前后接线、删除中间积木后接回前后连线；断开的执行链会在工程体检中提示并可一键修复。
- **子程序画布**：主程序和子程序独立成画布，左侧支持「积木 / 子程序 / 源码」分页管理；支持新增变量、引用计数与全工程重命名。
- **OLED / 像素画创作**：内置 OLED 图片与像素画编辑器，配套字库、多行分页与 I2C / SPI / 软件 I2C 显示积木，右侧可模拟屏幕预览。
- **双模式界面**：默认「专业模式」显示完整工具栏和三栏检查器；「简洁模式」只保留常用功能积木（默认 50+ 项，可展开全部积木库），首次使用会进入 8 步交互式新手引导（搜索 MCU、配置 MCU、搜索并拖入模块、连线、修改参数、查看代码、生成工程），右上角可随时跳过，也可在设置中切换界面模式。
- **侧栏可调整**：左右侧栏均可收缩、展开和拖动调宽，分隔线按钮垂直居中；右侧检查器支持上下分区拖动。

## 代码双向转换

TileMCU 既可以把积木生成代码，也可以把现有 C 工程反向还原成积木。

- **生成代码**：根据芯片、外设资源、引脚映射和驱动配置，生成完整 `Core/`、驱动文件、启动文件、链接脚本和 IDE 工程文件。生成的代码是标准 C，不依赖 TileMCU 运行时。
- **业务代码**：每个画布可附带业务 C 代码，和生成的初始化 / 调度代码分开保存；右侧「源码」页签可管理用户自己添加的附加源码，导出源码 ZIP 时只打包用户源码。
- **导入工程**：支持导入 Keil `.uvprojx` / C 工程文件夹或单个源码文件，自动识别芯片、模块、宏定义、头文件路径、优化等级和链接配置；兼容 UTF-8 / GBK，保留原文件与目录结构，原工程不被覆盖。
- **多 EDA 原理图导入**：支持嘉立创EDA专业版 `.eprj3`、标准版 JSON 原理图（单页 `head/shape` 或项目 `docType=5` 的 `schematics[].dataStr`）与 KiCad 6/7/8/9 `.kicad_sch` 文件夹，自动识别主控、引脚、网络与 I2C / SPI / UART 总线（按网络标签、器件引脚和 MCU 复用引脚确定外设实例与 TX/RX 方向），生成总线初始化、OLED（I2C / SPI）、传感器、按键、继电器等初始化积木与迁移分析报告；支持同一 SPI 总线挂载多个从机并按器件保留各自 CS（SPI 器件初始化会把检测到的 SCK/MOSI/MISO 动态写入 BSP，支持 SPI2 等非默认引脚），自动识别 SHT3x/SHT2x、BMP280/BME280、MPU6050、BH1750、AT24Cxx、DS3231/PCF8563、W25Qxx、HC-SR04、DS18B20、MH-Z19/JW01 串口 CO2、PMS5003/PMS7003 颗粒物、INA219/INA226 电流电压监测、TCS34725 颜色、MLX90614 红外测温、HX711 称重（GPIO 位翻读取）、雨滴/土壤湿度/光敏/NTC 热敏电阻/pH/TDS/浊度/声音等 ADC 模拟量（自动选择合法 ADC 引脚）、MAX6675/MAX31855 热电偶（SPI）、SG90/MG90S/MG996R 等舵机（PWM 自动映射 TIM1–TIM4 通道）以及触摸按键/霍尔/红外接收/振动/水流量、LCD1602/LCD2004 字符屏（PCF8574 I²C 真实初始化/写字符串）、NEO-6M/ATGM336H 等 GNSS 模块、AS608/R307 等串口指纹模块等常见器件并生成带真实引脚与默认地址的初始化积木，遇到同总线 I2C 地址冲突或 UART 共用会给出提示；硬件资源规划与迁移报告会汇总 I2C/SPI/UART/PWM/ADC 引脚、驱动、中断与 DMA 分配；旧版 `.eprj/.eprj2/.sch` 会提示另存/转换路径。
- **C 反向识别**：导入的 C 函数拆分为独立子程序画布，可识别常见 GPIO、延时、串口、I2C、SPI、ADC、OLED 等模式；未识别的语句用 C 代码块保留，不会丢代码。
- **整工程搜索替换**：子程序、积木标题与参数、变量、业务代码、附加源码均可独立搜索和替换；变量重命名按完整 C 标识符匹配，不会误改包含相同子串的名字。

## AI 工程助手

<p align="center"><img src="assets/readme/ai.webp" alt="TileMCU AI assistant" width="820"><br><sub>AI 对话式工程助手：根据当前芯片和工程状态给出方案、修改积木或请求确认重建</sub></p>

- **对话式改工程**：用自然语言描述需求，例如「用 STM32 做 OLED 显示 123」「用 ESP 做显示屏」「我要轮播，创建数组{123,456,789}，延时 5 秒」，AI 会结合当前芯片、模板和已安装积木生成或修改工程。
- **有边界的自动操作**：重建工程、批量删除等破坏性操作先显示确认卡片；修改记录可回溯，失败会重试并回退，不会直接破坏当前画布。
- **上下文感知**：读取当前工程芯片、变量、引脚占用和选中积木；分析编译失败时能根据诊断和积木映射给出修复建议。
- **可配置任意兼容接口**：在「AI 设置」填写 OpenAI 兼容接口的 Endpoint、Model、API Key；也可用 `TILEMCU_AI_ENDPOINT`、`TILEMCU_AI_KEY`、`TILEMCU_AI_MODEL` 环境变量，内置配置与用户自定义隔离。
- **Markdown 富文本**：对话支持代码块、列表、表格和卡片交互，回复中的模板卡片可直接点击应用。

## 引脚图与工程体检

<p align="center"><img src="assets/readme/pinout.webp" alt="STM32 pinout dialog" width="820"><br><sub>芯片引脚图：未占用 / 已占用 / 冲突 / 系统引脚分色，点击引脚定位到使用它的积木</sub></p>

- **可视化引脚图**：按芯片封装绘制逻辑引脚图，显示未占用、已占用、冲突和系统 / 晶振引脚；点击引脚查看用途和占用积木，并通过「在画布定位此代码块」跳转。
- **引脚冲突检查**：新增或修改积木时实时校验引脚、UART / I2C / SPI 总线、定时器和 ADC 通道；冲突会在画布、引脚图和体检面板同时提示。
- **工程体检 2.0**：除语法级校验外，还检查 OLED 初始化 / 字库 / 显示顺序、组件和模组初始化、断开或断链的执行链、引脚冲突等结构问题。
- **一键修复**：支持只修复错误 / 全部修复 / 安全预览；`audit --fix`、`tidy`、`fix` 可补齐缺失初始化与字库、接回断链、迁移冲突引脚并重新布局。
- **接线清单**：一键导出 Markdown / CSV / JSON 引线表，写文档或交付接线说明时直接使用。

## 芯片、模组与模板

TileMCU 把「芯片资源」和「可复用外设积木」做成了同一套可检索目录：

- **10,412 款芯片目录**：内置引脚、封装、Flash / RAM、UART / I2C / SPI / TIM / ADC 资源；选芯片时可搜索、按厂商 / 内核筛选，并记录最近使用。
- **224 款通信模组**：覆盖 Ai-Thinker LoRa（Ra-01 / Ra-01S / Ra-01SC / Ra-02 / Ra-08 等）、2.4G（nRF24 / Ci24R1）、RF433、UWB、Wi-Fi、蓝牙、NB-IoT 等；支持多 LoRa 实例共享 SPI、独立 IRQ / 复位、CAD 信道活动检测、低功耗睡眠唤醒和统一 PingPong 测试工程。
- **芯片上板直焊器件**：除了插接模组，还内置可直接焊在板上的元器件积木，例如 DHT11 / DHT22 / DS18B20 / BH1750 / MQ 系列、SSD1306 OLED、按键、LED、继电器、蜂鸣器、电机驱动、传感器等；支持按板级 + 引脚直接生成初始化代码。
- **803 套工程模板**：覆盖基础示例、课程设计、毕业设计、综合项目、开源工程复刻、竞赛 / 物联网、通信模组、视觉与串口屏等分类；模板库支持按分类选择、关键词搜索、分列懒加载，搜索有防抖。
- **我的模板与分享**：把当前工程保存成可复用模板，每个模板带唯一六位分享码；复制链接后在浏览器打开即可加载，「我的模板」链接自带工程快照，可跨设备导入。
- **常用能力覆盖**：GPIO / 中断 / ADC / PWM / DMA、波形发生器、示波器采集、功耗仪、模糊 PID、电机与步进控制、串口 / I2C / SPI、OLED、FreeRTOS、原生 C 代码等。

## 编译、烧录与串口

- **本机编译**：自动探测本机 Keil、GCC、ARMCC、Clang、MounRiver 等工具链并构建固件；编译在临时构建沙箱中进行，不污染工程源码和导出目录。
- **诊断定位**：编译错误会映射到对应子程序与积木；可一键复制全部诊断，或交给 AI 按诊断修复。
- **固件大小**：编译成功后显示 **Flash / RAM 占用条、容量百分比、剩余空间和主要段明细**，接近或超出芯片容量时提示；CLI 的 `size` 命令可分析 ELF / BIN。
- **烧录**：自动探测 STM32CubeProgrammer、ST-LINK、st-flash、OpenOCD、pyOCD、esptool 等烧录工具；F8 一键编译并烧录。
- **串口监视器**：桌面端支持串口收发、AT 指令、快捷指令宏、时间戳、日志保存，自动兼容 UTF-8 / GBK 跨分片中文；浏览器版在 Chrome / Edge 中可通过 Web Serial 使用（HTTPS 或 localhost，首次连接由浏览器授权）。
- **使用记录**：记录真实模板、导出、AI 等操作并可导出 Markdown 报告，方便演示、验收和上线留痕。

## 工程导出

<p align="center"><img src="assets/readme/export.webp" alt="TileMCU export targets" width="820"><br><sub>导出工程：选择目标 IDE 后生成完整工程目录，浏览器端可下载 ZIP</sub></p>

| 类别 | 导出目标 |
|---|---|
| 传统 MCU IDE | Keil MDK-ARM（`.uvprojx`）、IAR EWARM（`.ewp` + `.icf`）、STM32CubeIDE、MounRiver Studio |
| 开源 / 现代工具链 | CMake / CLion、Makefile / GCC、PlatformIO（VS Code）、VS Code C/C++（Cortex-Debug）、SEGGER Embedded Studio |
| 其他 | Eclipse CDT（MCUXpresso / e² studio / RT-Thread Studio / CCS）、Microchip Studio / Atmel Studio、仅源码（HAL / LL 与 C/H） |

- 导出时自动匹配芯片启动文件、链接脚本、厂商 HAL / SDK 驱动与板级支持包（BSP）。
- 导入工程的原文件保持不变，新生成代码输出到 `TileMCU/` 子目录；支持一键更新上次导出目录、打包 ZIP 工程包和打开导出目录。
- 浏览器端支持下载源码 ZIP / 工程 ZIP，重新导入可还原编辑；桌面端还可直接调用本机 IDE 与编译器。

## 浏览器版与手机端

<p align="center"><img src="assets/readme/mobile-editor.webp" width="235" alt="手机端可视化画布"> <img src="assets/readme/mobile-components.webp" width="235" alt="手机端积木与元器件库"> <img src="assets/readme/mobile-ai.webp" width="235" alt="手机端 AI 助手"></p>

<p align="center"><sub>手机端：可视化画布、常用积木 / 元器件库与 AI 助手；支持双指缩放、长按菜单与 PWA 安装</sub></p>

- 打开 **[go.tilemcu.com](https://go.tilemcu.com)** 即可使用浏览器版，无需安装；支持安装为 PWA。
- **移动端专属适配**：顶部保留「打开」主入口，底部导航按图标 + 文字排列；画布支持双指缩放、长按积木弹出菜单（复制 / 删除 / 旋转等），避免误拖端点连线；侧栏改为单列面板。
- **桌面端与网页端统一操作**：同一套积木、模板、AI 和导出逻辑；网页端可编辑、预览代码、导出 ZIP、使用 Web Serial，涉及本地编译 / 烧录 / 本机目录的操作会明确提示并引导下载桌面端。
- **主题**：内置深色 / 浅色主题，默认专业模式；所有界面图标使用 Remix Icon，支持中英文界面切换。

## 快速开始

### 使用桌面端

到官网或 GitHub Releases 下载对应平台的安装包：

| 平台 | 架构 | 安装包 |
|---|---|---|
| Windows | x64 | `TileMCU-Setup-<版本>-win-x64.exe`（NSIS 安装包） |
| Windows | ARM64 | `TileMCU-Setup-<版本>-win-arm64.exe`（NSIS 安装包） |
| macOS | Apple Silicon | `TileMCU-<版本>-macos-arm64.dmg` |
| macOS | Intel | `TileMCU-<版本>-macos-x64.dmg` |
| Linux | x64 | `TileMCU-<版本>-linux-x64.tar.gz`、`TileMCU_<版本>_amd64.deb` |
| Linux | ARM64 | `TileMCU-<版本>-linux-arm64.tar.gz`、`TileMCU_<版本>_arm64.deb` |

Windows 用户直接运行安装包；macOS 安装包为 ad-hoc 签名，首次打开若被拦截请右键选择「打开」；Linux 可用 `sudo apt install ./TileMCU_<版本>_amd64.deb` 安装 `.deb`，或解压 tar.gz 后运行 `TileMCU/tilemcu`（也可执行包内 `install-desktop.sh` 添加应用菜单项）。也可以直接运行仓库中构建出的 `tilemcu.exe`。

1. 启动后默认进入专业模式；首次打开会进入交互式新手引导，完成后可直接开始构建工程，也可在右上角跳过。
2. 在模板库选择模板新建工程，或「打开 / 导入」已有 `.tilemcu` / Keil / C 工程。
3. 在「工程设置」确认目标芯片、工具链和编译选项，点击「编译」查看诊断与固件容量。
4. 需要烧录时连接开发板执行烧录，或用串口监视器查看日志；需要继续在 IDE 中开发时点击「导出工程」。

也可以带工程启动：

```powershell
.\tilemcu.exe D:\MyProject.tilemcu
.\tilemcu.exe D:\MyKeilProject
```

### 本地启动浏览器版

```powershell
.\tilemcu.exe --headless
.\tilemcu.exe serve --port 8080 --no-open
```

无头模式默认使用 `8080` 端口，被占用时自动尝试后续端口；终端会输出实际地址。

## 命令行与 Agent 接口

TileMCU 只有 **一个主程序 `tilemcu.exe`**：图形界面和 CLI 共用同一可执行文件，双击打开 GUI，传入命令参数即以 CLI 运行并返回退出码。所有命令都支持 `tilemcu help <命令>` 查看完整选项，多数支持 `--json`。

```powershell
.\tilemcu.exe new blink .\BLINK.tilemcu      # 从模板创建工程
.\tilemcu.exe info .\BLINK.tilemcu           # 查看工程摘要
.\tilemcu.exe validate .\BLINK.tilemcu       # 校验引脚、平台与代码生成
.\tilemcu.exe fix .\BLINK.tilemcu --dry-run  # 预览自动修复
.\tilemcu.exe audit .\BLINK.tilemcu --fix    # 工程体检并修复
.\tilemcu.exe code .\BLINK.tilemcu           # 直接预览生成代码
.\tilemcu.exe pinout .\BLINK.tilemcu --format md
.\tilemcu.exe build .\BLINK.tilemcu          # 临时沙箱编译固件
.\tilemcu.exe run .\BLINK.tilemcu --port COM3 --monitor
.\tilemcu.exe export .\BLINK.tilemcu D:\out --target keil
.\tilemcu.exe import D:\MyKeilProject -o .\MyProject.tilemcu
.\tilemcu.exe import D:\MyEDAProject -o .\MyEDAProject.tilemcu --json  # 自动识别嘉立创EDA / KiCad 并生成初始化积木
.\tilemcu.exe eda analyze D:\MyEDAProject --out .\MyEDAProject-硬件资源与迁移报告.md
.\tilemcu.exe flash --list-tools
.\tilemcu.exe doctor
```

常用能力分组：

| 分组 | 命令 |
|---|---|
| 工程与模板 | `templates`、`new`、`import`、`info`、`diff`、`set-project`、`layout` |
| 检查与修复 | `validate`、`fix`、`audit`、`tidy`、`remap-pin`、`pinout`、`size` |
| 构建与烧录 | `export`、`build`、`run`、`watch`、`flash`、`monitor`、`doctor` |
| 代码与搜索 | `code`、`search`、`replace`、`rename-var` |
| 批处理 | `batch validate / fix / export / build --jobs N --json` |
| 目录查询 | `chips` / `chip`、`components` / `component`、`modules` / `module`、`blocks` / `block`、`cards`、`targets`、`manifest` |

**面向外部 Agent 的无头工作流**：不需要打开 GUI，即可查询积木、元器件、模组、芯片和卡片，检查端点与连线，并通过 JSON 生成或增量修改 `.tilemcu` 工程：

```powershell
.\tilemcu.exe init .\demo.tilemcu --name demo --chip STM32F103C8T6
.\tilemcu.exe add-block .\demo.tilemcu oled.init --id oled --param interface=I2C --param bus=I2C1 --json
.\tilemcu.exe add-block .\demo.tilemcu oled.show --id show --param text=你好 --param font=16x16 --json
.\tilemcu.exe connect .\demo.tilemcu oled:out show:in --json
.\tilemcu.exe inspect .\demo.tilemcu --json
.\tilemcu.exe compose .\spec.json .\demo.tilemcu --strict --json
.\tilemcu.exe apply .\demo.tilemcu .\actions.json --out .\demo2.tilemcu --strict --json
```

`compose` 用声明式 JSON 一次生成工程；`apply` 支持 `add_blocks`、`update_block`、`connect`、`disconnect`、`delete_blocks`、`add_routine`、`add_variables`、`switch_chip`、`auto_layout`、`replace_project` 等批量操作，失败时整批不保存。详细字段见 `tilemcu help compose` 和 `tilemcu help apply`。

## 从源码构建

环境要求：**Go 1.27+**，Windows 本地构建使用 PowerShell 7（桌面端发布包覆盖 Windows 10 / 11、macOS 11+ 与 x64 / ARM64 Linux 桌面）。构建脚本会同步模板与核心目录元数据、生成按需加载分块、构建 WASM 版本及 Worker、最后构建原生 `tilemcu.exe`。

```powershell
Set-Location <你的 TileMCU 源码目录>
.\build.ps1
```

可选参数：

```powershell
.\build.ps1 -SkipWeb            # 只构建桌面端 tilemcu.exe
.\build.ps1 -Run                # 构建后启动桌面端
.\build.ps1 -Headless -Port 8080 # 构建后启动浏览器版本地服务
```

产物：

- 桌面端：`tilemcu.exe`
- 浏览器版：`web/` 整目录（包含 `tilemcu.wasm.gz`、`chunks/`、SDK 支持包等，可直接部署到静态站点）

运行测试（部分模板真实编译测试耗时较长）：

```powershell
go test -vet=off -count=1 -timeout 600s .
```

### 发版

推送 `v1.2.3` 形式的标签即可触发 `.github/workflows/release.yml`：自动构建 Windows x64 / ARM64 NSIS 安装包、macOS Apple Silicon / Intel DMG、Linux x64 / ARM64 的 tar.gz 与 `.deb`，并发布 GitHub Release。也可以在 Actions 中手动运行 `Release` 工作流并填写已有标签。

本地可分别运行 `build-installer.ps1`（Windows，支持 `-Arch amd64|arm64`）、`installer/build-macos.sh`（macOS）和 `installer/build-linux.sh`（Linux）复现各平台安装包。

## 目录结构

| 路径 | 说明 |
|---|---|
| `app.go` / `ui*.go` | 桌面与网页共用的 mygo 原生界面、画布、对话框与设置页 |
| `model.go` / `project_model.go` | `.tilemcu` 工程模型、变量、子程序、画布与历史 |
| `blocks*.go` / `components*.go` | 积木、元器件、模组与型号专属积木定义 |
| `codegen*.go` | C 代码、驱动、SDK 与各目标工程生成 |
| `preset_*.go` / `a_templates_meta.go` | 内置模板定义与生成器 |
| `cli.go` / `agent_*.go` | 单二进制 CLI 与 Agent 无头编辑接口 |
| `assets/showcase/`、`assets/readme/` | 网站与 README 展示截图 |
| `installer/`、`.github/workflows/release.yml` | 多平台安装包脚本与标签触发的发版工作流 |
| `web/` | 浏览器版构建产物 |
| `docs/` | 教程、测试报告与上线记录 |

## 链接与许可

- 官方网站：[tilemcu.com](https://tilemcu.com)
- 在线编辑器：[go.tilemcu.com](https://go.tilemcu.com)
- 文档站：[docs.tilemcu.com](https://docs.tilemcu.com)
- 开源地址：[github.com/xdunli/tilemcu](https://github.com/xdunli/tilemcu)
- 问题反馈：[GitHub Issues](https://github.com/xdunli/tilemcu/issues)
- 许可证：GNU Affero General Public License v3.0（AGPL-3.0），完整条款见 [LICENSE](LICENSE)