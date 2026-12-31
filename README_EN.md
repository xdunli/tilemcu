# TileMCU User Guide

[Simplified Chinese](README.md) | [English](README_EN.md)

TileMCU is a graphical programming and project management tool for embedded development. It can parse STM32 / Keil / C projects into a drag-and-drop, connectable block canvas, and also supports creating projects from scratch, AI-assisted code generation and editing, compilation checks, firmware flashing, serial debugging, and exporting complete buildable Keil / CMake / Makefile projects.

> #JLCEDA AI Ecosystem Warm-up Contest

## Key Features

- **Graphical programming canvas**: drag blocks, connect ports, zoom and pan, auto layout, box selection, copy/paste, undo/redo, rotation and arrangement, and encapsulating a group of blocks into a subroutine.
- **Bidirectional block/code conversion**: supports blocks for basic syntax, GPIO / UART / I2C / SPI / timers / ADC / DMA / external interrupts, delays and math, clock and pin configuration, custom C code, and more; imported C functions are split into separate subroutine canvases, and unrecognized statements are preserved as C code blocks.
- **Project import**: supports importing Keil / C project folders, automatically identifies the chip, modules, and project configuration, preserves the original project directory and all source files (UTF-8 / GBK compatible), and restores the chip, macro definitions, include paths, optimization level, and linker configuration from `.uvprojx` / `CMakeLists.txt`.
- **Project export**: outputs Keil MDK-ARM, CMake, or bare-metal Makefile projects according to project settings; automatically matches chip startup files, linker scripts, vendor HAL / CMSIS drivers, and board support packages. Existing files remain untouched during import, and newly generated projects are written to the `TileMCU/` subdirectory.
- **Chip and module library**: includes a catalog of over 10,000 MCU chips with search and filtering by vendor, core, and model; provides 23 wireless module drivers and dedicated blocks, including Ai-Thinker LoRa, 2.4G, RF433, and UWB modules.
- **AI chat assistant**: use natural language in the AI panel in the lower-right corner to generate projects, add or modify blocks, adjust parameters, and switch chips; destructive actions such as rebuilding a project or deleting code show a confirmation card first, and edit history can be traced back.
- **Compilation and diagnostics**: invokes the local compiler to check code, and error messages can be located to the corresponding subroutine and block.
- **Firmware flashing and serial monitor**: automatically detects local flashing tools to download firmware; the serial monitor supports sending and receiving logs and AT commands.
- **Project management**: single-file `.tilemcu` projects, built-in templates, local version history, autosave and unsaved-change prompts, recent projects, global search and replace, block clipboard, and command palette.

## Quick Start

1. Launch `tilemcu.exe`; you can also pass a project folder directly:
   ```powershell
   .\tilemcu.exe D:\Ai-Thinker-LoRa-Driver\Ra-01\STM32F103C8T6-PingPong
   ```
2. Choose "Project ▾ → Import Project Folder" to import an existing Keil / C project, or create a new project from a template.
3. Edit blocks and business code on the canvas, and confirm the chip, target platform, and build options in "Project Settings".
4. Click "Build" to check and generate firmware, or click "Export Project" to output a complete project.

To serve a browser-accessible link, run:

```powershell
.\tilemcu.exe --headless
.\tilemcu.exe --headless --port 17890 --no-open
```

## AI Settings

Open "AI Settings" from the top bar or the AI chat panel, and fill in an OpenAI-compatible Endpoint, Model, and API Key. You can also set the `TILEMCU_AI_ENDPOINT`, `TILEMCU_AI_KEY`, and `TILEMCU_AI_MODEL` environment variables.

## Import and Export Notes

- Importing a Keil / C project preserves original file names and directory structure; on export, original files are written back using their original encoding and are never overwritten, while newly generated code is placed under `TileMCU/`.
- Supported export targets include Keil MDK-ARM, CMake, and bare-metal Makefile. Keil projects can be opened in uVision and built directly from `MDK-ARM/<project>.uvprojx`; GNU GCC projects can be built with Makefile or CMake directly.
- Wireless module drivers are included with the software; for other models, add the corresponding vendor driver to the project source before building.
- The export directory and target platform are remembered in project settings; click "Export Project" to update the last directory in one click, or click the `▾` on the right to change the target or directory.
