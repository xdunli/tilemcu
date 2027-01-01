//go:build !js

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// FlashTool describes one real, externally installed flashing utility.
type FlashTool struct {
	ID   string // stm32cube, stlink, stflash, openocd, pyocd, esptool
	Name string
	Path string
}

type FlashRequest struct {
	Artifact FirmwareArtifact
	Chip     string
	ToolID   string
	Port     string
	Baud     string
}

type FlashResult struct {
	OK      bool
	ToolID  string
	Tool    string
	Command string
	Output  string
	Message string
}

func flashToolKind(path string) string {
	base := strings.ToLower(filepath.Base(path))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	switch {
	case strings.Contains(base, "stm32_programmer"), strings.Contains(base, "stm32programmer"):
		return "stm32cube"
	case strings.Contains(base, "st-link_cli"), strings.Contains(base, "stlink_cli"):
		return "stlink"
	case strings.Contains(base, "st-flash"):
		return "stflash"
	case strings.Contains(base, "openocd"):
		return "openocd"
	case strings.Contains(base, "pyocd"):
		return "pyocd"
	case strings.Contains(base, "esptool"):
		return "esptool"
	}
	return ""
}

func flashToolName(id string) string {
	switch id {
	case "stm32cube":
		return "STM32CubeProgrammer"
	case "stlink":
		return "ST-LINK Utility"
	case "stflash":
		return "st-flash (stlink-tools)"
	case "openocd":
		return "OpenOCD"
	case "pyocd":
		return "pyOCD"
	case "esptool":
		return "esptool"
	}
	return id
}

func flashCandidatePaths(id string) []string {
	switch id {
	case "stm32cube":
		return []string{
			os.Getenv("STM32_PROGRAMMER_CLI"),
			`C:\Program Files\STMicroelectronics\STM32Cube\STM32CubeProgrammer\bin\STM32_Programmer_CLI.exe`,
			`C:\Program Files (x86)\STMicroelectronics\STM32Cube\STM32CubeProgrammer\bin\STM32_Programmer_CLI.exe`,
			`D:\ST\STM32CubeProgrammer\bin\STM32_Programmer_CLI.exe`,
			`D:\Program Files\STMicroelectronics\STM32Cube\STM32CubeProgrammer\bin\STM32_Programmer_CLI.exe`,
		}
	case "stlink":
		return []string{
			os.Getenv("STLINK_CLI"),
			`C:\Program Files (x86)\STMicroelectronics\STM32 ST-LINK Utility\ST-LINK Utility\ST-LINK_CLI.exe`,
			`C:\Program Files\STMicroelectronics\STM32 ST-LINK Utility\ST-LINK Utility\ST-LINK_CLI.exe`,
			`D:\ST\STM32 ST-LINK Utility\ST-LINK Utility\ST-LINK_CLI.exe`,
		}
	}
	return nil
}

// DetectFlashTools returns all usable flashing CLIs found on this machine.
// Tools are listed in preference order (STM32CubeProgrammer, ST-LINK, st-flash,
// OpenOCD, pyOCD, esptool).
func DetectFlashTools() []FlashTool {
	out := []FlashTool{}
	seen := map[string]bool{}
	add := func(id, path string) {
		if id == "" || strings.TrimSpace(path) == "" || !fileExists(path) {
			return
		}
		key := strings.ToLower(filepath.Clean(path))
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, FlashTool{ID: id, Name: flashToolName(id), Path: path})
	}
	if override := strings.TrimSpace(os.Getenv("TILEMCU_FLASH_TOOL")); override != "" {
		id := strings.TrimSpace(os.Getenv("TILEMCU_FLASH_TOOL_KIND"))
		if id == "" {
			id = flashToolKind(override)
		}
		add(id, override)
	}
	order := []struct {
		id    string
		names []string
	}{
		{"stm32cube", []string{"STM32_Programmer_CLI", "STM32_Programmer_CLI.exe"}},
		{"stlink", []string{"ST-LINK_CLI", "ST-LINK_CLI.exe"}},
		{"stflash", []string{"st-flash", "st-flash.exe"}},
		{"openocd", []string{"openocd", "openocd.exe"}},
		{"pyocd", []string{"pyocd", "pyocd.exe"}},
		{"esptool", []string{"esptool", "esptool.exe", "esptool.py"}},
	}
	for _, item := range order {
		for _, cand := range flashCandidatePaths(item.id) {
			add(item.id, cand)
		}
		for _, name := range item.names {
			if p, err := exec.LookPath(name); err == nil {
				add(item.id, p)
			}
		}
	}
	return out
}

func flashAddress(chipName string) string {
	// All STM32 Cortex-M parts map internal flash at 0x08000000.
	upper := strings.ToUpper(strings.TrimSpace(chipName))
	if strings.HasPrefix(upper, "STM32") || strings.HasPrefix(upper, "GD32") || strings.HasPrefix(upper, "AT32") || strings.HasPrefix(upper, "APM32") || strings.HasPrefix(upper, "CH32") {
		return "0x08000000"
	}
	return "0x08000000"
}

func openOCDTargetConfig(chipName string) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	families := []struct {
		prefix string
		cfg    string
	}{
		{"STM32H7", "stm32h7x"},
		{"STM32H5", "stm32h5x"},
		{"STM32H4", "stm32h7x"},
		{"STM32F7", "stm32f7x"},
		{"STM32F4", "stm32f4x"},
		{"STM32F3", "stm32f3x"},
		{"STM32F2", "stm32f2x"},
		{"STM32F1", "stm32f1x"},
		{"STM32F0", "stm32f0x"},
		{"STM32L4", "stm32l4x"},
		{"STM32L1", "stm32l1x"},
		{"STM32L0", "stm32l0x"},
		{"STM32G4", "stm32g4x"},
		{"STM32G0", "stm32g0x"},
		{"STM32WB", "stm32wbx"},
		{"STM32WL", "stm32wlx"},
		{"STM32C0", "stm32c0x"},
		{"STM32U5", "stm32u5x"},
	}
	for _, f := range families {
		if strings.HasPrefix(up, f.prefix) {
			return f.cfg
		}
	}
	return "stm32f1x"
}

func espToolChip(chipName string) string {
	up := strings.ToUpper(strings.TrimSpace(chipName))
	switch {
	case strings.Contains(up, "ESP32-S3"):
		return "esp32s3"
	case strings.Contains(up, "ESP32-S2"):
		return "esp32s2"
	case strings.Contains(up, "ESP32-C6"):
		return "esp32c6"
	case strings.Contains(up, "ESP32-C3"):
		return "esp32c3"
	case strings.Contains(up, "ESP32-C2"):
		return "esp32c2"
	case strings.Contains(up, "ESP32"):
		return "esp32"
	case strings.Contains(up, "ESP8266"):
		return "esp8266"
	}
	return ""
}

// BuildFlashArgs builds the argument vector for a real flashing CLI. It never
// fabricates an address for a binary artifact and reports a clear error when
// the selected artifact/tool combination is unsupported.
func BuildFlashArgs(tool FlashTool, art FirmwareArtifact, chipName, port, baud string) ([]string, error) {
	if strings.TrimSpace(tool.Path) == "" {
		return nil, fmt.Errorf("未选择烧录工具")
	}
	if strings.TrimSpace(art.Path) == "" {
		return nil, fmt.Errorf("未选择固件文件")
	}
	ext := strings.ToLower(filepath.Ext(art.Path))
	if ext == "" {
		ext = "." + strings.ToLower(strings.TrimPrefix(art.Kind, "."))
	}
	addr := flashAddress(chipName)
	isRawBin := ext == ".bin"
	switch tool.ID {
	case "stm32cube":
		args := []string{"-c", "port=SWD", "-w", art.Path}
		if isRawBin {
			args = append(args, addr)
		}
		args = append(args, "-v", "-rst")
		return args, nil
	case "stlink":
		args := []string{"-c", "SWD", "-P", art.Path}
		if isRawBin {
			args = append(args, addr)
		}
		args = append(args, "-V", "-Rst")
		return args, nil
	case "stflash":
		if !isRawBin {
			return nil, fmt.Errorf("st-flash 需要 .bin 固件（当前为 %s）", ext)
		}
		return []string{"--reset", "write", art.Path, addr}, nil
	case "openocd":
		cfg := openOCDTargetConfig(chipName)
		cmd := fmt.Sprintf("program %s", art.Path)
		if isRawBin {
			cmd += " " + addr
		}
		cmd += " verify reset exit"
		return []string{"-f", "interface/stlink.cfg", "-f", "target/" + cfg + ".cfg", "-c", cmd}, nil
	case "pyocd":
		target := strings.ToLower(strings.TrimSpace(chipName))
		if target == "" {
			target = "cortex_m"
		}
		return []string{"flash", "-t", target, art.Path}, nil
	case "esptool":
		chip := espToolChip(chipName)
		if chip == "" {
			return nil, fmt.Errorf("esptool 仅用于 ESP8266 / ESP32 系列（当前芯片 %s）", chipName)
		}
		if !isRawBin {
			return nil, fmt.Errorf("esptool 需要 .bin 固件（当前为 %s）", ext)
		}
		if strings.TrimSpace(port) == "" {
			return nil, fmt.Errorf("请填写串口（例如 COM3 或 /dev/ttyUSB0）")
		}
		if strings.TrimSpace(baud) == "" {
			baud = "460800"
		}
		return []string{"--chip", chip, "--port", strings.TrimSpace(port), "--baud", strings.TrimSpace(baud), "write_flash", "0x0", art.Path}, nil
	}
	return nil, fmt.Errorf("不支持的烧录工具：%s", tool.ID)
}

func findFlashTool(id string) (FlashTool, bool) {
	tools := DetectFlashTools()
	for _, t := range tools {
		if t.ID == id {
			return t, true
		}
	}
	return FlashTool{}, false
}

// FlashFirmware runs a real flashing CLI and returns its captured output. It
// never simulates success: a missing tool or non-zero exit is reported as an
// error with the exact command that was attempted.
func FlashFirmware(req FlashRequest) FlashResult {
	res := FlashResult{ToolID: req.ToolID}
	if strings.TrimSpace(req.Artifact.Path) == "" || !fileExists(req.Artifact.Path) {
		res.Message = "找不到固件文件，请先重新编译固件"
		return res
	}
	var tool FlashTool
	var ok bool
	if strings.TrimSpace(req.ToolID) != "" {
		tool, ok = findFlashTool(req.ToolID)
		if !ok {
			res.Message = "未检测到烧录工具：" + flashToolName(req.ToolID)
			return res
		}
	} else {
		tools := DetectFlashTools()
		if len(tools) == 0 {
			res.Message = "未检测到烧录工具。请安装 STM32CubeProgrammer、ST-LINK Utility、stlink-tools 或 OpenOCD 后重试"
			return res
		}
		tool = tools[0]
	}
	res.ToolID = tool.ID
	res.Tool = tool.Name
	args, err := BuildFlashArgs(tool, req.Artifact, req.Chip, req.Port, req.Baud)
	if err != nil {
		res.Message = err.Error()
		return res
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, tool.Path, args...)
	out, runErr := cmd.CombinedOutput()
	res.Output = string(out)
	res.Command = tool.Path + " " + strings.Join(args, " ")
	if ctx.Err() == context.DeadlineExceeded {
		res.Message = "烧录超时（3 分钟），请检查调试器连接与芯片供电"
		return res
	}
	if runErr != nil {
		res.Message = "烧录失败：" + runErr.Error()
		return res
	}
	res.OK = true
	res.Message = "烧录完成：" + tool.Name + " 已将 " + filepath.Base(req.Artifact.Path) + " 写入 " + req.Chip
	return res
}
