//go:build !js

package main

import (
	"fmt"
	"io"
	"strings"
)

func cliRunSize(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"elf": {name: "elf", value: true}, "e": {name: "elf", value: true},
		"file": {name: "elf", value: true}, "f": {name: "elf", value: true},
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu size [<工程.tilemcu>] [--elf 固件.elf] [--json]")
	}
	if cliMaybeHelp(parsed, "size", stdout) {
		return 0
	}
	if len(parsed.positionals) > 1 {
		return cliUsageError(stderr, "最多只能指定一个工程文件", "tilemcu size [<工程.tilemcu>] [--elf 固件.elf] [--json]")
	}
	elfPath := strings.TrimSpace(parsed.values["elf"])
	chipName := ""
	var proj *Project
	if len(parsed.positionals) == 1 {
		p, loadErr := cliLoadProject(parsed.positionals[0])
		if loadErr != nil {
			fmt.Fprintln(stderr, "错误："+loadErr.Error())
			return 1
		}
		proj = p
		chipName = p.Chip
	}
	if elfPath == "" {
		if proj == nil {
			return cliUsageError(stderr, "需要指定工程文件或 --elf 固件文件", "tilemcu size [<工程.tilemcu>] [--elf 固件.elf] [--json]")
		}
		elfPath = FindLatestFirmwareELF(firmwareOutputDir(proj))
		if elfPath == "" {
			fmt.Fprintf(stderr, "错误：在固件目录 %s 中没有找到 ELF；请先运行 tilemcu build %s，或直接用 --elf 指定固件文件\n", firmwareOutputDir(proj), parsed.positionals[0])
			return 1
		}
	}
	rep, err := AnalyzeFirmwareSizeFile(elfPath, chipName)
	if err != nil {
		fmt.Fprintln(stderr, "错误：无法分析固件体积："+err.Error())
		return 1
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, rep)
		return 0
	}
	fmt.Fprintln(stdout, FormatFirmwareSizeReport(rep))
	return 0
}
