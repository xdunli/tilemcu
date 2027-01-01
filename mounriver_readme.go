//go:build !js || codegen_worker

package main

import "strings"

func mounRiverReadme(p *Project, l platformLayout, march, abi string) string {
	var b strings.Builder
	b.WriteString("# " + p.Name + "\n\n")
	b.WriteString("由 TileMCU 导出的 MounRiver Studio（MRS2 / MRS3）RISC-V 工程。\n\n")
	b.WriteString("- 芯片：" + p.Chip + "\n")
	b.WriteString("- 工具链：MounRiver Studio GNU MCU RISC-V GCC（`riscv-none-embed-`，`-march=" + march + " -mabi=" + abi + "`）\n")
	b.WriteString("- 工程文件：`.project`、`.cproject`、`.template`、`.launch`、" + l.ProjectName + ".wvproj\n")
	b.WriteString("- 启动文件：`Core/Startup/gcc/startup_riscv.s`\n")
	b.WriteString("- 链接脚本：`Core/Linker/generated_flash.ld`\n")
	b.WriteString("- 外设访问层：`Core/Src/bsp_arch.c`（弱硬件钩子可覆盖）\n\n")
	b.WriteString("## 打开与编译\n\n")
	b.WriteString("1. MounRiver Studio 3：打开 MRS3，点击欢迎页或工具栏的 Open Project（打开工程），选择本目录下的 `" + l.ProjectName + ".wvproj`，等待 MRS3 在 `.mrs/` 生成工作区并加载工程树。\n")
	b.WriteString("2. MounRiver Studio 2：File → Import → Existing Projects into Workspace，选择本目录后导入。\n")
	b.WriteString("3. 点击 Build Project（F7）。`.cproject` 已配置 RISC-V 工具链、源目录、IncludePath、宏、优化等级与链接脚本，编译后在 `obj/` 生成 `.elf`、`.hex` 与 `.map`。\n")
	b.WriteString("4. `.template` 已配置目标文件 `obj/" + l.ProjectName + ".hex` 与 WCH-Link 下载参数；`.launch` 已配置 OpenOCD + WCH-Link 调试参数，连接开发板后可直接 Download / Debug。\n")
	return b.String()
}
