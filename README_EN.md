<div align="center">

<img src="assets/icon.png" width="170" alt="TileMCU logo">

# TileMCU

**Drag and drop, and microcontroller development becomes this simple.**

Drag blocks, inspect pins, write code, and run project checkups in the browser or on the desktop, and let AI edit the project with you when needed; when you are done, export a complete standard C project for Keil, CMake, Makefile, and more, and continue development in your familiar IDE.

![Website](https://img.shields.io/badge/website-tilemcu.com-1F8A70?style=for-the-badge&logo=googlechrome&logoColor=white&labelColor=000000) ![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=000000) ![WebAssembly](https://img.shields.io/badge/WebAssembly-browser%20IDE-654FF0?style=for-the-badge&logo=webassembly&logoColor=white&labelColor=000000) ![STM32](https://img.shields.io/badge/STM32-ARM%20Cortex--M-03234B?style=for-the-badge&logo=stmicroelectronics&logoColor=white&labelColor=000000) ![License](https://img.shields.io/badge/license-AGPL--3.0-3DA639?style=for-the-badge&labelColor=000000)

**[Website](https://tilemcu.com)** &nbsp;·&nbsp; **[Online Editor](https://go.tilemcu.com)** &nbsp;·&nbsp; **[Docs](https://docs.tilemcu.com)** &nbsp;·&nbsp; **[GitHub](https://github.com/xdunli/tilemcu)** &nbsp;·&nbsp; **[Features](#features)** &nbsp;·&nbsp; **[Quick Start](#quick-start)** &nbsp;·&nbsp; **[CLI & Agent Interface](#cli--agent-interface)** &nbsp;·&nbsp; **[简体中文](README.md)** &nbsp;·&nbsp; **English**

</div>

<br>

<div align="center">

![TileMCU desktop editor](assets/readme/editor.webp)

<sub>Desktop main interface: block library on the left, visual flow canvas in the center, and properties / project checkup / pin usage on the right</sub>

</div>

<br>

> #JLCEDA AI Ecosystem Warm-up Contest
## Features

TileMCU is a **graphical programming and project management tool** for embedded development. It turns microcontroller projects into a draggable, connectable block canvas, while also letting you view and edit standard C code directly in "Generated Code" and "Business Code". From creating a project from a template, AI generation, and importing an existing Keil project to pin checks, build and flash, serial debugging, and final export, everything happens in one workspace.

| Area | Built in today |
|---|---|
| Chip catalog | **10,412** MCUs, covering STM32, STC, CH32, ESP32, ESP8266, GD32, AT32, NXP, TI, and more |
| Project templates | **803** templates, covering basic examples, course projects, graduation projects, sensor acquisition, networking, motor control, and more |
| Communication modules | **224** modules, covering LoRa, 2.4G, RF433, UWB, Wi-Fi, Bluetooth, NB-IoT, and more |
| Block catalog | **49,317** block definitions (shared core blocks + vendor / model-specific blocks) |
| Export targets | **12** targets: Keil, CMake, Makefile, IAR, STM32CubeIDE, MounRiver, PlatformIO, VS Code, SES, Eclipse CDT, Microchip Studio, and source-only |
| Runtime forms | Windows desktop app (built-in build / flash / serial) + browser WASM version (installable as a PWA, mobile-friendly) |

The core idea is not "just generate a sketch-like snippet" but putting **block relationships, pin occupancy, chip resources, code generation, and project files** into one model. Operations on the canvas are reflected in real C code, and code checkups can also jump back to the specific block.

## Design Model

<p align="center"><img src="assets/readme/lora.png" alt="LoRa CAD low-power wakeup project in TileMCU" width="900"><br><sub>A real LoRa low-power CAD wake-up project: block chain, pin occupancy, and project checkup stay in sync</sub></p>

The TileMCU workspace is built around three layers:

| Layer | Where it lives | What it does |
|---|---|---|
| Canvas | Block library on the left + visual canvas in the center | Drag blocks, connect execution chains, express conditions / loops / subroutines |
| Code | Generated Code / Business Code tabs | Render standard C from blocks; also supports handwritten business logic and additional source files |
| Project | Properties panel and Project Settings on the right | Chip, pins, peripheral resources, target platform, build and linker settings |

Every view shares the same `.tilemcu` project data:

```text
Template / Import / AI / Canvas editing
          ↓
   .tilemcu project model   ←→   Validation / Project checkup / Pin occupancy
          ↓
 Standard C code + chip startup files + HAL / SDK drivers
          ↓
 Keil / CMake / Makefile / IAR / PlatformIO …
```

So opening the project in a different way still gives you the same project: the desktop app can build and flash locally, the browser can preview code, edit blocks, and export a project ZIP, and the CLI can batch-validate, fix, export, and build headlessly.

## Visual Canvas

![TileMCU block editor](assets/readme/editor.webp)

- **Drag and connect**: drag blocks from the left, then drag an output endpoint to an input endpoint to connect them; you can also click two endpoints in sequence. Endpoints snap automatically, and block relationships along connections are clearly visible.
- **Editing efficiency**: box selection, Ctrl multi-select, Shift to select a whole chain from head to tail, Delete / Backspace to delete, Ctrl+C / X / V to copy, cut, and paste, Ctrl+D to duplicate a block, Space to rotate, undo/redo, and a command palette.
- **Canvas navigation**: mouse wheel / two-finger zoom, drag to pan, minimap navigation in the lower-right corner (click to jump or drag); one-click auto layout expands loop bodies into rows and columns.
- **Smart wiring**: connect selected blocks in a chain with one click, automatically wire the blocks before and after a block inserted into a connection, and reconnect the surrounding links when a middle block is deleted; broken execution chains are reported in the project checkup and can be fixed in one click.
- **Subroutine canvases**: the main program and each subroutine have independent canvases; the left side provides "Blocks / Subroutines / Source" tabs; supports adding variables, reference counts, and project-wide renaming.
- **OLED / pixel-art creation**: built-in OLED image and pixel-art editor, with font data, multi-line paging, and I2C / SPI / software I2C display blocks; a simulated screen preview is shown on the right.
- **Dual-mode interface**: the default "Professional Mode" shows the full toolbar and three-column inspector; "Simple Mode" keeps only commonly used blocks (50+ by default, with the full block library expandable); on first use it opens an 8-step interactive onboarding (search for an MCU, configure the MCU, search for and drag in modules, wire them, edit parameters, view code, and generate a project), which can be skipped at any time from the top-right corner, and the interface mode can be switched in settings.
- **Resizable sidebars**: both left and right sidebars can collapse, expand, and be dragged wider, with the divider button vertically centered; the right inspector supports a vertically resizable split.

## Bidirectional Code Conversion

TileMCU can both generate code from blocks and reconstruct blocks from an existing C project.

- **Code generation**: generates the complete `Core/` directory, driver files, startup files, linker scripts, and IDE project files according to the chip, peripheral resources, pin mapping, and driver configuration. The generated code is standard C and has no runtime dependency on TileMCU.
- **Business code**: each canvas can carry business C code, stored separately from generated initialization / scheduling code; the "Source" tab on the right manages additional source files added by the user, and source ZIP export contains only user source files.
- **Project import**: supports importing Keil `.uvprojx` / C project folders or single source files, automatically identifying the chip, modules, macro definitions, include paths, optimization level, and linker configuration; UTF-8 / GBK compatible, preserves original files and directory structure, and never overwrites the original project.
- **Multi-EDA schematic import**: supports JLCEDA Pro `.eprj3`, JLCEDA Standard JSON schematics (single-sheet `head/shape` or project `docType=5` with `schematics[].dataStr`), and KiCad 6/7/8/9 `.kicad_sch` folders; automatically identifies the main controller, pins, nets, and I2C / SPI / UART buses (determining peripheral instances and TX/RX direction from net labels, component pins, and MCU alternate-function pins), and generates bus initialization, OLED (I2C / SPI), sensor, button, relay, and other initialization blocks plus a migration analysis report; supports multiple slaves on the same SPI bus while keeping each device's own CS (SPI device initialization writes the detected SCK/MOSI/MISO dynamically into the BSP, supporting non-default pins such as SPI2); automatically recognizes common parts including SHT3x/SHT2x, BMP280/BME280, MPU6050, BH1750, AT24Cxx, DS3231/PCF8563, W25Qxx, HC-SR04, DS18B20, MH-Z19/JW01 UART CO2 sensors, PMS5003/PMS7003 particulate sensors, INA219/INA226 current/voltage monitors, TCS34725 color sensors, MLX90614 infrared thermometers, HX711 load cells (GPIO bit-banged reads), ADC analog inputs such as rain, soil moisture, light sensor, NTC thermistor, pH, TDS, turbidity, and sound (automatically choosing valid ADC pins), MAX6675/MAX31855 thermocouples (SPI), SG90/MG90S/MG996R and other servos (PWM automatically mapped to TIM1–TIM4 channels), touch keys/hall sensors/infrared receivers/vibration sensors/water flow sensors, LCD1602/LCD2004 character displays (real PCF8574 I²C initialization and string writing), NEO-6M/ATGM336H and other GNSS modules, and AS608/R307 and other UART fingerprint modules, generating initialization blocks with real pins and default addresses; warns about I2C address conflicts on the same bus or shared UARTs; hardware resource planning and migration reports summarize I2C/SPI/UART/PWM/ADC pins, drivers, interrupts, and DMA allocation; legacy `.eprj/.eprj2/.sch` files receive guidance on save-as/conversion paths.
- **Reverse C recognition**: imported C functions are split into independent subroutine canvases, recognizing common GPIO, delay, UART, I2C, SPI, ADC, OLED, and other patterns; unrecognized statements are preserved in C code blocks so no code is lost.
- **Project-wide search and replace**: subroutines, block titles and parameters, variables, business code, and additional source files can all be searched and replaced independently; variable renaming matches complete C identifiers and will not accidentally change names containing the same substring.

## AI Project Assistant

<p align="center"><img src="assets/readme/ai.webp" alt="TileMCU AI assistant" width="820"><br><sub>Conversational AI project assistant: proposes solutions based on the current chip and project state, modifies blocks, or asks for confirmation before rebuilding</sub></p>

- **Edit projects by conversation**: describe requirements in natural language, for example "Use STM32 to show 123 on an OLED", "Use ESP to drive a display", or "I want a carousel, create array {123,456,789} and delay 5 seconds"; the AI combines the current chip, templates, and installed blocks to generate or modify the project.
- **Bounded automation**: destructive operations such as rebuilding a project or bulk deletion show a confirmation card first; edit history can be traced back, failures are retried and rolled back, and the current canvas is never destroyed directly.
- **Context awareness**: reads the current project chip, variables, pin occupancy, and selected blocks; when analyzing build failures, it can propose fixes based on diagnostics and block mappings.
- **Configurable compatible API**: enter the Endpoint, Model, and API Key of any OpenAI-compatible API in "AI Settings", or use the `TILEMCU_AI_ENDPOINT`, `TILEMCU_AI_KEY`, and `TILEMCU_AI_MODEL` environment variables; built-in configuration is isolated from user settings.
- **Rich Markdown rendering**: conversations support code blocks, lists, tables, and interactive cards; template cards in replies can be applied with one click.

## Pinout and Project Checkup

<p align="center"><img src="assets/readme/pinout.webp" alt="STM32 pinout dialog" width="820"><br><sub>Chip pinout diagram: free / occupied / conflicting / system pins are color-coded, and clicking a pin locates the block that uses it</sub></p>

- **Visual pinout diagram**: draws a logical pinout diagram by chip package, showing free, occupied, conflicting, and system / crystal pins; click a pin to see its function and the blocks using it, and jump via "Locate this block on the canvas".
- **Pin conflict checking**: validates pins, UART / I2C / SPI buses, timers, and ADC channels in real time when adding or editing blocks; conflicts are highlighted on the canvas, pinout diagram, and checkup panel at the same time.
- **Project Checkup 2.0**: in addition to syntax-level validation, checks OLED initialization / font data / display order, component and module initialization, disconnected or broken execution chains, pin conflicts, and other structural issues.
- **One-click fix**: supports fix errors only / fix all / safe preview; `audit --fix`, `tidy`, and `fix` can fill in missing initialization and font data, reconnect broken chains, migrate conflicting pins, and re-layout.
- **Wiring list**: export a pin connection table as Markdown / CSV / JSON in one click for documentation or wiring instructions.

## Chips, Modules, and Templates

TileMCU makes "chip resources" and "reusable peripheral blocks" part of the same searchable catalog:

- **10,412-chip catalog**: built-in pin, package, Flash / RAM, and UART / I2C / SPI / TIM / ADC resources; when choosing a chip you can search, filter by vendor / core, and keep a list of recently used chips.
- **224 communication modules**: covering Ai-Thinker LoRa (Ra-01 / Ra-01S / Ra-01SC / Ra-02 / Ra-08, etc.), 2.4G (nRF24 / Ci24R1), RF433, UWB, Wi-Fi, Bluetooth, NB-IoT, and more; supports multiple LoRa instances sharing SPI, independent IRQ / reset, CAD channel activity detection, low-power sleep/wake-up, and unified PingPong test projects.
- **On-board components**: in addition to plug-in modules, includes blocks for components soldered directly onto the board, such as DHT11 / DHT22 / DS18B20 / BH1750 / MQ series, SSD1306 OLED, buttons, LEDs, relays, buzzers, motor drivers, sensors, and more; generates initialization code for the board + pins directly.
- **803 project templates**: covering basic examples, course projects, graduation projects, comprehensive projects, open-source project recreations, competitions / IoT, communication modules, vision and serial displays, and more; the template library supports category selection, keyword search, column-based lazy loading, and debounced search.
- **My Templates and sharing**: save the current project as a reusable template; each template has a unique six-character share code; opening the shared link in a browser loads the template, and the "My Templates" link carries a project snapshot for cross-device import.
- **Common capabilities**: GPIO / interrupts / ADC / PWM / DMA, waveform generators, oscilloscope capture, power analyzer, fuzzy PID, motor and stepper control, UART / I2C / SPI, OLED, FreeRTOS, native C code, and more.

## Build, Flash, and Serial

- **Local compilation**: automatically detects local Keil, GCC, ARMCC, Clang, MounRiver, and other toolchains and builds firmware; compilation runs in a temporary build sandbox without polluting project source files or export directories.
- **Diagnostic mapping**: build errors map to the corresponding subroutine and block; copy all diagnostics with one click or hand them to AI to fix.
- **Firmware size**: after a successful build, displays **Flash / RAM usage bars, capacity percentages, remaining space, and major section details**, with warnings when approaching or exceeding chip capacity; the CLI `size` command analyzes ELF / BIN files.
- **Flashing**: automatically detects STM32CubeProgrammer, ST-LINK, st-flash, OpenOCD, pyOCD, esptool, and other flashing tools; F8 builds and flashes in one step.
- **Serial monitor**: desktop supports serial send/receive, AT commands, quick command macros, timestamps, and log saving, with automatic UTF-8 / GBK handling across fragments; the browser version supports Web Serial in Chrome / Edge (HTTPS or localhost, with browser authorization on first connection).
- **Usage records**: records real operations such as template use, export, and AI actions, and can export a Markdown report for demos, acceptance, and release records.

## Project Export

<p align="center"><img src="assets/readme/export.webp" alt="TileMCU export targets" width="820"><br><sub>Project export: choose a target IDE and generate a complete project directory; the browser version can download a ZIP</sub></p>

| Category | Export targets |
|---|---|
| Traditional MCU IDEs | Keil MDK-ARM (`.uvprojx`), IAR EWARM (`.ewp` + `.icf`), STM32CubeIDE, MounRiver Studio |
| Open-source / modern toolchains | CMake / CLion, Makefile / GCC, PlatformIO (VS Code), VS Code C/C++ (Cortex-Debug), SEGGER Embedded Studio |
| Other | Eclipse CDT (MCUXpresso / e² studio / RT-Thread Studio / CCS), Microchip Studio / Atmel Studio, source-only (HAL / LL + C/H) |

- Export automatically matches chip startup files, linker scripts, vendor HAL / SDK drivers, and board support packages (BSP).
- Original files of an imported project remain untouched, and newly generated code goes into the `TileMCU/` subdirectory; supports updating the last export directory in one click, packaging a project ZIP, and opening the export directory.
- The browser version supports downloading source ZIPs / project ZIPs, and re-importing restores the editing state; the desktop version can also invoke local IDEs and compilers directly.

## Browser and Mobile

<p align="center"><img src="assets/readme/mobile-editor.webp" width="235" alt="Mobile visual canvas"> <img src="assets/readme/mobile-components.webp" width="235" alt="Mobile blocks and component library"> <img src="assets/readme/mobile-ai.webp" width="235" alt="Mobile AI assistant"></p>

<p align="center"><sub>Mobile: visual canvas, common blocks / component library, and AI assistant; supports two-finger zoom, long-press menus, and PWA installation</sub></p>

- Open **[go.tilemcu.com](https://go.tilemcu.com)** to use the browser version with no installation; it can be installed as a PWA.
- **Mobile-specific adaptation**: the primary "Open" entry stays at the top, the bottom navigation uses icons + text, the canvas supports two-finger zoom, and long-pressing a block opens a menu (copy / delete / rotate, etc.) to avoid accidentally dragging endpoint connections; sidebars become single-column panels.
- **Consistent desktop and web operation**: shares the same blocks, templates, AI, and export logic; the web version can edit, preview code, export ZIPs, and use Web Serial, while operations requiring local compilation / flashing / local directories show clear prompts and guide users to download the desktop app.
- **Themes**: built-in dark / light themes, Professional Mode by default; all interface icons use Remix Icon, with Chinese/English UI switching.

## Quick Start

### Desktop App

Download the installer for your platform from the website or GitHub Releases:

| Platform | Architecture | Installer |
|---|---|---|
| Windows | x64 | `TileMCU-Setup-<version>-win-x64.exe` (NSIS installer) |
| Windows | ARM64 | `TileMCU-Setup-<version>-win-arm64.exe` (NSIS installer) |
| macOS | Apple Silicon | `TileMCU-<version>-macos-arm64.dmg` |
| macOS | Intel | `TileMCU-<version>-macos-x64.dmg` |
| Linux | x64 | `TileMCU-<version>-linux-x64.tar.gz`, `TileMCU_<version>_amd64.deb` |
| Linux | ARM64 | `TileMCU-<version>-linux-arm64.tar.gz`, `TileMCU_<version>_arm64.deb` |

Windows users can run the installer directly; macOS packages are ad-hoc signed, so if the system blocks the first launch, right-click and choose "Open"; on Linux, install the `.deb` with `sudo apt install ./TileMCU_<version>_amd64.deb`, or extract the tar.gz and run `TileMCU/tilemcu` (you can also run `install-desktop.sh` inside the package to add an application menu entry). You can also run the `tilemcu.exe` built from the repository directly.

1. The app starts in Professional Mode by default; on first launch it opens interactive onboarding, after which you can start building the project directly, or skip it in the top-right corner.
2. Choose a template in the template library to create a project, or use "Open / Import" for an existing `.tilemcu` / Keil / C project.
3. Confirm the target chip, toolchain, and build options in "Project Settings", then click "Build" to view diagnostics and firmware size.
4. To flash, connect the development board and run flashing, or use the serial monitor to view logs; to continue development in an IDE, click "Export Project".

You can also launch with a project directly:

```powershell
.\tilemcu.exe D:\MyProject.tilemcu
.\tilemcu.exe D:\MyKeilProject
```

### Run the Browser Version Locally

```powershell
.\tilemcu.exe --headless
.\tilemcu.exe serve --port 8080 --no-open
```

Headless mode uses port `8080` by default and automatically tries the next ports if it is occupied; the terminal prints the actual address.

## CLI & Agent Interface

TileMCU has only **one main executable, `tilemcu.exe`**: the graphical UI and CLI share the same binary; double-clicking opens the GUI, and passing command arguments runs the CLI and returns an exit code. All commands support `tilemcu help <command>` for full options, and most support `--json`.

```powershell
.\tilemcu.exe new blink .\BLINK.tilemcu      # Create a project from a template
.\tilemcu.exe info .\BLINK.tilemcu           # Show a project summary
.\tilemcu.exe validate .\BLINK.tilemcu       # Validate pins, platform, and code generation
.\tilemcu.exe fix .\BLINK.tilemcu --dry-run  # Preview automatic fixes
.\tilemcu.exe audit .\BLINK.tilemcu --fix    # Run project checkup and fix issues
.\tilemcu.exe code .\BLINK.tilemcu           # Preview generated code directly
.\tilemcu.exe pinout .\BLINK.tilemcu --format md
.\tilemcu.exe build .\BLINK.tilemcu          # Build firmware in a temporary sandbox
.\tilemcu.exe run .\BLINK.tilemcu --port COM3 --monitor
.\tilemcu.exe export .\BLINK.tilemcu D:\out --target keil
.\tilemcu.exe import D:\MyKeilProject -o .\MyProject.tilemcu
.\tilemcu.exe import D:\MyEDAProject -o .\MyEDAProject.tilemcu --json  # Auto-detect JLCEDA / KiCad and generate initialization blocks
.\tilemcu.exe eda analyze D:\MyEDAProject --out .\MyEDAProject-hardware-resources-and-migration-report.md
.\tilemcu.exe flash --list-tools
.\tilemcu.exe doctor
```

Common command groups:

| Group | Commands |
|---|---|
| Project and templates | `templates`, `new`, `import`, `info`, `diff`, `set-project`, `layout` |
| Validation and fixes | `validate`, `fix`, `audit`, `tidy`, `remap-pin`, `pinout`, `size` |
| Build and flash | `export`, `build`, `run`, `watch`, `flash`, `monitor`, `doctor` |
| Code and search | `code`, `search`, `replace`, `rename-var` |
| Batch processing | `batch validate / fix / export / build --jobs N --json` |
| Catalog queries | `chips` / `chip`, `components` / `component`, `modules` / `module`, `blocks` / `block`, `cards`, `targets`, `manifest` |

**Headless workflow for external Agents**: without opening the GUI, you can query blocks, components, modules, chips, and cards, inspect endpoints and connections, and generate or incrementally modify `.tilemcu` projects through JSON:

```powershell
.\tilemcu.exe init .\demo.tilemcu --name demo --chip STM32F103C8T6
.\tilemcu.exe add-block .\demo.tilemcu oled.init --id oled --param interface=I2C --param bus=I2C1 --json
.\tilemcu.exe add-block .\demo.tilemcu oled.show --id show --param text=Hello --param font=16x16 --json
.\tilemcu.exe connect .\demo.tilemcu oled:out show:in --json
.\tilemcu.exe inspect .\demo.tilemcu --json
.\tilemcu.exe compose .\spec.json .\demo.tilemcu --strict --json
.\tilemcu.exe apply .\demo.tilemcu .\actions.json --out .\demo2.tilemcu --strict --json
```

`compose` creates a project in one step from declarative JSON; `apply` supports batch operations such as `add_blocks`, `update_block`, `connect`, `disconnect`, `delete_blocks`, `add_routine`, `add_variables`, `switch_chip`, `auto_layout`, and `replace_project`, and saves nothing from the batch if any operation fails. See `tilemcu help compose` and `tilemcu help apply` for detailed fields.

## Build from Source

Requirements: **Go 1.27+**; local builds on Windows use PowerShell 7 (desktop release packages cover Windows 10 / 11, macOS 11+, and x64 / ARM64 Linux desktops). The build script syncs template and core catalog metadata, generates lazy-loading chunks, builds the WASM version and Workers, and finally builds the native `tilemcu.exe`.

```powershell
Set-Location <your TileMCU source directory>
.\build.ps1
```

Optional arguments:

```powershell
.\build.ps1 -SkipWeb            # Build only the desktop tilemcu.exe
.\build.ps1 -Run                # Launch the desktop app after building
.\build.ps1 -Headless -Port 8080 # Start the local browser version server after building
```

Outputs:

- Desktop: `tilemcu.exe`
- Browser: the whole `web/` directory (including `tilemcu.wasm.gz`, `chunks/`, SDK support packages, etc., deployable directly to a static site)

Run tests (some template real-compilation tests take a while):

```powershell
go test -vet=off -count=1 -timeout 600s .
```

### Release

Push a tag in the form `v1.2.3` to trigger `.github/workflows/release.yml`: it automatically builds Windows x64 / ARM64 NSIS installers, macOS Apple Silicon / Intel DMGs, Linux x64 / ARM64 tar.gz and `.deb` packages, and publishes a GitHub Release. You can also manually run the `Release` workflow in Actions and enter an existing tag.

Locally, run `build-installer.ps1` (Windows, supports `-Arch amd64|arm64`), `installer/build-macos.sh` (macOS), and `installer/build-linux.sh` (Linux) to reproduce each platform's installer.

## Repository Structure

| Path | Description |
|---|---|
| `app.go` / `ui*.go` | mygo native UI, canvas, dialogs, and settings shared by desktop and web |
| `model.go` / `project_model.go` | `.tilemcu` project model, variables, subroutines, canvas, and history |
| `blocks*.go` / `components*.go` | block, component, module, and model-specific block definitions |
| `codegen*.go` | C code, drivers, SDK, and target project generation |
| `preset_*.go` / `a_templates_meta.go` | built-in template definitions and generators |
| `cli.go` / `agent_*.go` | single-binary CLI and Agent headless editing interface |
| `assets/showcase/`, `assets/readme/` | showcase screenshots for the website and README |
| `installer/`, `.github/workflows/release.yml` | multi-platform installer scripts and tag-triggered release workflow |
| `web/` | browser build output |
| `docs/` | tutorials, test reports, and release records |

## Links & License

- Website: [tilemcu.com](https://tilemcu.com)
- Online Editor: [go.tilemcu.com](https://go.tilemcu.com)
- Docs: [docs.tilemcu.com](https://docs.tilemcu.com)
- Source: [github.com/xdunli/tilemcu](https://github.com/xdunli/tilemcu)
- Issues: [GitHub Issues](https://github.com/xdunli/tilemcu/issues)
- License: GNU Affero General Public License v3.0 (AGPL-3.0); see [LICENSE](LICENSE) for the full terms
