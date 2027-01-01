//go:build !js

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"text/tabwriter"
)

// The desktop build exposes a script-friendly CLI for the same project model,
// code generator, exporter and build sandbox that back the GUI. CLI commands
// never mutate the user's source files or export folders except for the
// explicit destination chosen by the caller.

type cliFlagSpec struct {
	name  string
	value bool
}

type cliCommandSpec struct {
	name     string
	aliases  []string
	usage    string
	summary  string
	details  []string
	examples []string
}

var cliCommandSpecs = []cliCommandSpec{
	{
		name: "templates", aliases: []string{"template", "list", "ls"},
		usage:   "tilemcu templates [关键词...] [--category 分类] [--chip 芯片] [--full] [--json]",
		summary: "列出或搜索内置工程模板。",
		details: []string{
			"--category, -c  按模板分类筛选（基础入门 / 传感器与显示 / 控制与执行 / 通信与无线 / 信号与测量 / 综合项目 / 示例库）",
			"--chip          按芯片型号筛选",
			"--full, -f      同时显示模板描述",
			"--json, -j      输出 JSON，便于脚本处理",
		},
		examples: []string{
			"tilemcu templates 充电区",
			"tilemcu templates --category 综合项目 --json",
		},
	},
	{
		name: "blocks", aliases: nil,
		usage:   "tilemcu blocks [关键词...] [--category 分类] [--component 组件] [--module 型号] [--iface 接口] [--all] [--json]",
		summary: "获取积木目录：类型、分类、说明、参数数量、端点数量与卡片信息。",
		details: []string{
			"默认返回通用积木；加 --all 连同型号专属积木（model.* / part.*）一起搜索",
			"--category, -c  按分类筛选，例如 外设驱动 / 控制流程 / 信号与测量",
			"--component     只看属于指定元器件家族的积木（ID 或名称）",
			"--module        只看属于指定通信模块的积木",
			"--iface         按接口筛选（GPIO / I2C / SPI / UART / PWM / ADC）",
			"--hidden        包含隐藏积木",
			"--limit / --offset  分页",
			"--json, -j      输出完整 JSON（含 inputs / outputs / params / card）",
		},
		examples: []string{
			"tilemcu blocks oled",
			"tilemcu blocks --category 外设驱动 --all --json",
		},
	},
	{
		name: "block", aliases: []string{"get-block"},
		usage:   "tilemcu block <积木类型> [--chip 芯片] [--component 组件] [--module 型号] [--param k=v ...] [--json]",
		summary: "读取单个积木的完整定义：参数、默认值、可选项、输入输出端点与卡片/编辑器。",
		details: []string{
			"--chip          按目标芯片解析引脚、UART/I2C/SPI/TIM/ADC 可选值",
			"--component     预览 component.init 指定元器件后的接口引脚参数",
			"--module        预览 module.init 指定模块后的 SPI/UART 参数",
			"--param, -p     重复传入 key=value，按这些参数值预览有效参数和端点",
			"--json, -j      输出 JSON（适合 agent 解析）",
		},
		examples: []string{
			"tilemcu block oled.show --chip STM32F103C8T6",
			"tilemcu block component.init --component esp8266 --chip STM32F103C8T6 --json",
		},
	},
	{
		name: "components", aliases: nil,
		usage:   "tilemcu components [关键词...] [--interface 接口] [--group 分组] [--json]",
		summary: "列出或搜索元器件家族（ID、名称、接口、默认引脚/总线、支持型号）。",
		details: []string{
			"--interface     按接口筛选（I2C / SPI / UART / GPIO / ADC / PWM）",
			"--group         按分组筛选（传感器 / 执行器 / 显示 / 通信模组 等）",
			"--full, -f      输出完整型号列表与通道示例",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu components esp8266 --json",
			"tilemcu components --group 传感器",
		},
	},
	{
		name: "component", aliases: nil,
		usage:   "tilemcu component <ID或名称> [--chip 芯片] [--json]",
		summary: "读取单个元器件的接口、默认总线/引脚、全部兼容型号与初始化参数。",
		details: []string{
			"--chip          按目标芯片解析初始化参数与可用引脚",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu component dht --json",
			"tilemcu component ESP8266 --chip STM32F103C8T6",
		},
	},
	{
		name: "modules", aliases: nil,
		usage:   "tilemcu modules [关键词...] [--category 分类] [--interface 接口] [--json]",
		summary: "列出或搜索无线通信模块（LoRa / WiFi / NB-IoT / 2.4G / UWB 等）。",
		details: []string{
			"--category      按模块分类筛选，例如 lora / wifi / nbiot / uwb",
			"--interface     按接口筛选（SPI / UART）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu modules Ra-01",
			"tilemcu modules --category lora --json",
		},
	},
	{
		name: "module", aliases: nil,
		usage:   "tilemcu module <模块名称> [--json]",
		summary: "读取单个通信模块的参数、接口和专属积木清单。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu module Ra-01 --json",
		},
	},
	{
		name: "parts", aliases: nil,
		usage:   "tilemcu parts [关键词...] [--domain 领域] [--category 分类] [--limit N] [--json]",
		summary: "列出或搜索 10,000 缺口目录中的芯片/元器件物料（parts 目录）。",
		details: []string{
			"--domain       按领域过滤：芯片 / 元器件",
			"--category     按一级或二级分类过滤",
			"--limit        最多显示条数（默认 30，0 表示全部）",
			"--json, -j     输出 JSON",
		},
		examples: []string{
			"tilemcu parts ATSHA204A --json",
			"tilemcu parts --domain 芯片 --category 电源管理 --limit 10 --json",
		},
	},
	{
		name: "chips", aliases: nil,
		usage:   "tilemcu chips [关键词...] [--curated] [--limit 30] [--page N] [--json]",
		summary: "搜索芯片型号并查看内核、存储与常用外设。",
		details: []string{
			"默认在全部芯片目录中搜索；无关键词时显示常用/精选芯片",
			"--curated       只列出内置精选芯片",
			"--limit         每页数量（默认 30）",
			"--page          页码（从 0 开始）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu chips STM32F103",
			"tilemcu chips --curated --json",
		},
	},
	{
		name: "chip", aliases: nil,
		usage:   "tilemcu chip <芯片型号> [--json]",
		summary: "读取芯片详情：引脚列表、UART/I2C/SPI/TIM/ADC 资源与默认引脚。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu chip STM32F103C8T6 --json",
		},
	},
	{
		name: "cards", aliases: nil,
		usage:   "tilemcu cards [--json]",
		summary: "列出积木卡片和特殊编辑器卡片（参数卡片 / OLED 图片 / 像素画板）。",
		details: []string{
			"--json, -j      输出 JSON，包含每种卡片对应的积木类型与无头配置方式",
		},
		examples: []string{
			"tilemcu cards --json",
		},
	},
	{
		name: "targets", aliases: nil,
		usage:   "tilemcu targets [--chip 芯片] [--json]",
		summary: "列出支持的导出目标；指定芯片时标注该芯片是否可导出到各目标。",
		details: []string{
			"--chip          评估该芯片在目标平台上的可用性",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu targets --chip STM32F103C8T6 --json",
		},
	},
	{
		name: "manifest", aliases: []string{"schema"},
		usage:   "tilemcu manifest [--chip 芯片] [--out 文件.json]",
		summary: "输出供外部 agent 使用的机器目录：通用积木、元器件、模块、卡片、导出目标。",
		details: []string{
			"--chip          按芯片解析全部积木的 Pin / 总线可选值",
			"--all-blocks    额外导出数万条型号专属积木（文件很大，约 200MB，按需使用）",
			"--out, -o       写入 JSON 文件而不是打印到终端",
		},
		examples: []string{
			"tilemcu manifest --out manifest.json",
		},
	},
	{
		name: "init", aliases: nil,
		usage:   "tilemcu init [输出.tilemcu] [--name 工程名] [--chip 芯片] [--target 平台] [--force] [--json]",
		summary: "创建一个空的 .tilemcu 工程，供后续无头增删积木、连线和导出。",
		details: []string{
			"--out, -o       输出工程文件路径（也可用位置参数）",
			"--name, -n      工程名称（默认 output 文件名）",
			"--chip          目标芯片（默认 STM32F103C8T6）",
			"--target, -t    默认导出目标（默认与该芯片工具链一致）",
			"--force, -f     覆盖已有工程（会保留旧版本快照）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu init blink.tilemcu --name blink --chip STM32F103C8T6",
		},
	},
	{
		name: "inspect", aliases: []string{"describe"},
		usage:   "tilemcu inspect <工程.tilemcu> [--json]",
		summary: "读取工程完整图结构：画布、积木当前参数、参数定义、端点连接状态、连线和校验。",
		details: []string{
			"--json, -j      输出完整 JSON（推荐 agent 使用）",
		},
		examples: []string{
			"tilemcu inspect blink.tilemcu --json",
		},
	},
	{
		name: "endpoints", aliases: nil,
		usage:   "tilemcu endpoints <工程.tilemcu> [--block 积木ID] [--free] [--json]",
		summary: "读取积木有几个端点、分别是什么，以及当前连着谁。",
		details: []string{
			"--block         只看指定积木的输入/输出端点",
			"--free          只看尚未连接的端点",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu endpoints blink.tilemcu --block b1 --json",
		},
	},
	{
		name: "edges", aliases: nil,
		usage:   "tilemcu edges <工程.tilemcu> [--routine 画布ID] [--json]",
		summary: "列出工程当前所有连线及其端点。",
		details: []string{
			"--routine       只查看指定画布（ID 或名称）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu edges blink.tilemcu --json",
		},
	},
	{
		name: "add-block", aliases: nil,
		usage:   "tilemcu add-block <工程.tilemcu> <积木类型> [--param k=v ...] [--label 名称] [--id ID] [--routine 画布] [--x X --y Y] [--json]",
		summary: "向工程添加一个积木并设置参数，返回积木 ID 与端点。",
		details: []string{
			"--param, -p     重复传入 key=value；默认值自动填充，非法的参数名/值会报错并列出可选值",
			"--label         自定义显示名称",
			"--id            自定义积木 ID（不能与已有 ID 重复；默认自动生成 b1/b2…）",
			"--routine       目标画布 ID 或名称（默认 main 主程序）",
			"--x / --y       积木画布坐标（默认自动排布）",
			"--json, -j      输出 JSON（含新积木的完整定义与端点）",
		},
		examples: []string{
			"tilemcu add-block blink.tilemcu oled.init --param interface=I2C --param bus=I2C1 --json",
			"tilemcu add-block blink.tilemcu flow.delay --param ms=500 --json",
		},
	},
	{
		name: "update-block", aliases: []string{"set-block"},
		usage:   "tilemcu update-block <工程.tilemcu> <积木ID> [--param k=v ...] [--unset k ...] [--label 名称] [--x X --y Y] [--rotation N] [--json]",
		summary: "修改已有积木的参数、名称、位置或旋转，并返回更新后的端点。",
		details: []string{
			"--param, -p     重复传入 key=value，按积木参数定义校验",
			"--unset         重复传入参数名，恢复为空或默认值",
			"--label         修改显示名称",
			"--x / --y / --rotation  修改画布布局",
			"--routine       积木所在画布（默认自动查找）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu update-block blink.tilemcu b1 --param width=128 --param height=64 --json",
		},
	},
	{
		name: "remove-block", aliases: []string{"delete-block"},
		usage:   "tilemcu remove-block <工程.tilemcu> <积木ID> [--json]",
		summary: "删除积木及与它相连的所有连线。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu remove-block blink.tilemcu b3",
		},
	},
	{
		name: "connect", aliases: nil,
		usage:   "tilemcu connect <工程.tilemcu> <源积木:源端点> <目标积木:目标端点> [--routine 画布] [--json]",
		summary: "连接两个积木的端点；目标输入端口已有连线时自动替换，并校验端点是否存在。",
		details: []string{
			"端点可省略（默认源 out、目标 in），例如 b1:b1:out b2 或 b1 b2:in",
			"--from / --to   也可用选项传 fromBlock:fromPort 与 toBlock:toPort",
			"--routine       画布 ID 或名称（默认 main；跨画布积木请指定）",
			"--json, -j      输出 JSON（含新连线 ID）",
		},
		examples: []string{
			"tilemcu connect blink.tilemcu b1:out b2:in --json",
			"tilemcu connect blink.tilemcu b2:true b3:in",
		},
	},
	{
		name: "disconnect", aliases: nil,
		usage:   "tilemcu disconnect <工程.tilemcu> [连线ID] [--from 积木:端点 --to 积木:端点] [--json]",
		summary: "删除指定连线（按连线 ID 或源/目标端点）。",
		details: []string{
			"--from / --to   按端点定位要删除的连线",
			"--routine       画布 ID 或名称",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu disconnect blink.tilemcu e1 --json",
		},
	},
	{
		name: "add-routine", aliases: nil,
		usage:   "tilemcu add-routine <工程.tilemcu> --name 名称 [--id ID] [--signature 签名] [--json]",
		summary: "新增子程序画布。",
		details: []string{
			"--name, -n      子程序显示名称",
			"--id            子程序 ID（默认由名称生成）",
			"--signature     可选 C 函数签名，例如 void blink_twice(void)",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu add-routine blink.tilemcu --name blink_twice --json",
		},
	},
	{
		name: "remove-routine", aliases: nil,
		usage:   "tilemcu remove-routine <工程.tilemcu> <画布ID或名称> [--json]",
		summary: "删除子程序画布（主程序不可删除）。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu remove-routine blink.tilemcu blink_twice",
		},
	},
	{
		name: "vars", aliases: nil,
		usage:   "tilemcu vars <工程.tilemcu> [--json]",
		summary: "列出工程变量。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu vars blink.tilemcu --json",
		},
	},
	{
		name: "add-var", aliases: nil,
		usage:   "tilemcu add-var <工程.tilemcu> <变量名> [--type int] [--init 0] [--comment 说明] [--json]",
		summary: "新增或更新工程变量。",
		details: []string{
			"--type          变量类型：int / uint32_t / int32_t / float / double / bool",
			"--init          初始值",
			"--comment       注释",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu add-var blink.tilemcu count --type int --init 0",
		},
	},
	{
		name: "remove-var", aliases: nil,
		usage:   "tilemcu remove-var <工程.tilemcu> <变量名> [--json]",
		summary: "删除工程变量。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu remove-var blink.tilemcu count",
		},
	},
	{
		name: "set-project", aliases: nil,
		usage:   "tilemcu set-project <工程.tilemcu> [--name 名称] [--description 描述] [--chip 芯片] [--target 平台] [--toolchain 工具链] [--json]",
		summary: "修改工程元信息、目标芯片或导出目标。",
		details: []string{
			"--name / --description  工程名称与描述",
			"--chip                  切换芯片型号",
			"--target                默认导出目标",
			"--toolchain / --c-standard / --opt-level  构建选项",
			"--json, -j              输出 JSON",
		},
		examples: []string{
			"tilemcu set-project blink.tilemcu --target cmake --json",
		},
	},
	{
		name: "layout", aliases: nil,
		usage:   "tilemcu layout <工程.tilemcu> [--routine 画布] [--json]",
		summary: "对工程画布执行自动布局并保存。",
		details: []string{
			"--routine       画布 ID 或名称；不指定时布局全部画布",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu layout blink.tilemcu --json",
		},
	},
	{
		name: "compose", aliases: []string{"from-json", "gen"},
		usage:   "tilemcu compose <工程规格.json> [输出.tilemcu] [--force] [--strict] [--json]",
		summary: "从声明式 JSON 一次性生成完整 .tilemcu 工程（适合外部 agent 无头生成）。",
		details: []string{
			"规格格式：name / description / chip / target / routines[{id,name,signature,blocks[],edges[]}] / variables[]",
			"blocks 元素：{id?, type, label?, params{}, x?, y?}；edges 元素：对象 {from,fromPort,to,toPort}、数组 [from,to,fromPort,toPort]、或字符串 \"a:out->b:in\"",
			"块可用 ID 或同一 blocks 数组中的 0 起始数字下标；flow.loop 的循环体从 body 输出接出，不要再回连 loop.in",
			"--out, -o       输出工程路径（也可用第二个位置参数）",
			"--force, -f     覆盖已有工程（会保留旧版本快照）",
			"--strict        校验有错误时不保存",
			"--json, -j      输出 JSON（含工程图与校验结果）",
		},
		examples: []string{
			"tilemcu compose app.json app.tilemcu --force --json",
		},
	},
	{
		name: "apply", aliases: nil,
		usage:   "tilemcu apply <工程.tilemcu> <操作.json> [--out 输出.tilemcu] [--strict] [--json]",
		summary: "批量执行 JSON 操作（add_blocks / update_block / connect / delete_blocks / add_routine / auto_layout 等）并保存。",
		details: []string{
			"操作 JSON 可为 {\"actions\":[...]} 或直接数组；任一操作失败整批不保存",
			"支持 add_block/add_blocks（可内嵌 edges）/update_block/replace_block_params/set_block_params/delete_blocks/connect/disconnect/add_routine/delete_routine/add_variable/add_variables/delete_variable/delete_variables/set_chip/switch_chip/set_project/update_project/auto_layout/layout/replace_project",
			"--out, -o       输出到新工程文件（原工程不变）",
			"--strict        项目校验有错误时不保存",
			"--json, -j      输出 JSON（含操作结果与校验结果）",
		},
		examples: []string{
			"tilemcu apply blink.tilemcu actions.json --strict --json",
		},
	},
	{
		name: "new", aliases: []string{"create"},
		usage:   "tilemcu new <模板ID或名称> [输出.tilemcu] [--name 工程名] [--target 平台] [--force] [--json]",
		summary: "从内置模板创建一份新的 .tilemcu 工程。",
		details: []string{
			"--out, -o       输出工程文件路径（也可用第二个位置参数指定）",
			"--name, -n      覆盖工程内部名称",
			"--target, -t    设置默认导出目标，例如 keil / cmake / makefile / platformio",
			"--force, -f     输出文件已存在时覆盖（覆盖前会自动保留旧版本快照）",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu new blink BLINK.tilemcu",
			"tilemcu new charging-zone-gas-warning D:\\充电区预警.tilemcu",
		},
	},
	{
		name: "info", aliases: []string{"show"},
		usage:   "tilemcu info <工程.tilemcu> [--json]",
		summary: "查看工程名称、芯片、目标平台、积木数量与校验摘要。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu info D:\\充电区预警.tilemcu",
		},
	},
	{
		name: "validate", aliases: []string{"check"},
		usage:   "tilemcu validate <工程.tilemcu> [--json]",
		summary: "校验引脚冲突、目标平台可用性并试生成代码（不写入磁盘）。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu validate BLINK.tilemcu",
		},
	},
	{
		name: "fix", aliases: []string{"autofix"},
		usage:   "tilemcu fix <工程.tilemcu> [--dry-run] [--errors-only] [--out 输出.tilemcu] [--json]",
		summary: "自动修复可处理的校验问题（引脚冲突、无效调用等），默认写回原工程并保留旧版本快照。",
		details: []string{
			"--dry-run       只模拟并列出将执行的修复，不保存工程",
			"--errors-only   只处理 error 级问题，跳过 warn / info",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--json, -j      输出 JSON（含修复列表和修复后校验结果）",
		},
		examples: []string{
			"tilemcu fix BLINK.tilemcu",
			"tilemcu fix BLINK.tilemcu --dry-run --json",
		},
	},
	{
		name: "remap-pin", aliases: []string{"move-pin"},
		usage:   "tilemcu remap-pin <工程.tilemcu> <旧引脚> <新引脚> [--dry-run] [--out 输出.tilemcu] [--force] [--strict] [--json]",
		summary: "全工程批量迁移引脚：把所有积木中的旧引脚统一替换为新引脚，默认拒绝产生新冲突的迁移。",
		details: []string{
			"--dry-run       只预览受影响的积木与字段，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--force         目标引脚已有占用时仍然保存（默认会阻止新增冲突）",
			"--strict        迁移后校验有 error 时不保存",
			"--json, -j      输出 JSON（含变更列表与迁移前后错误数）",
		},
		examples: []string{
			"tilemcu remap-pin BLINK.tilemcu PA0 PA4 --dry-run",
			"tilemcu remap-pin BLINK.tilemcu PA0 PA4 --out migrated.tilemcu",
		},
	},
	{
		name: "tidy", aliases: []string{"tidy-project"},
		usage:   "tilemcu tidy <工程.tilemcu> [--no-pins] [--no-layout] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]",
		summary: "一键整理工程：补齐初始化/字库、串联断链、迁移冲突引脚并重新布局全部画布。",
		details: []string{
			"--no-pins       跳过工程体检修复与引脚冲突自动修复",
			"--no-layout     跳过画布自动布局",
			"--dry-run       只预览结果，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        整理后校验仍有 error 时不保存",
			"--json, -j      输出 JSON（含修复的引脚与已整理画布）",
		},
		examples: []string{
			"tilemcu tidy BLINK.tilemcu --dry-run",
			"tilemcu tidy BLINK.tilemcu --out tidy.tilemcu",
		},
	},
	{
		name: "diff", aliases: []string{"compare"},
		usage:   "tilemcu diff <工程A.tilemcu> <工程B.tilemcu> [--exit-code] [--json]",
		summary: "比较两个工程的结构差异（设置、子程序、积木参数、连线、变量），忽略画布坐标。",
		details: []string{
			"--exit-code     有差异时返回退出码 1（适合 CI / 脚本）",
			"--json, -j      输出结构化 JSON 差异",
		},
		examples: []string{
			"tilemcu diff old.tilemcu new.tilemcu",
			"tilemcu diff old.tilemcu new.tilemcu --exit-code --json",
		},
	},
	{
		name: "pinout", aliases: []string{"wiring", "pinmap"},
		usage:   "tilemcu pinout <工程.tilemcu> [--format md|csv|json] [-o 输出文件]",
		summary: "按工程引脚占用生成接线清单（Markdown / CSV / JSON），可直接用于接线与文档。",
		details: []string{
			"--format, -f    输出格式：md（默认）/ csv / json",
			"--out, -o       写入文件（按扩展名自动识别 .csv / .json）；不指定则输出到标准输出",
			"--json, -j      等价于 --format json",
			"--csv           等价于 --format csv",
		},
		examples: []string{
			"tilemcu pinout 水质监测盒.tilemcu",
			"tilemcu pinout 水质监测盒.tilemcu -o 接线清单.md",
			"tilemcu pinout 水质监测盒.tilemcu --format csv -o 接线清单.csv",
		},
	},
	{
		name: "code", aliases: []string{"preview-code"},
		usage:   "tilemcu code <工程.tilemcu> [--file 文件] [--list] [--all] [--json]",
		summary: "直接查看工程生成的代码，不写磁盘：默认输出主程序，可按文件名提取或列出全部生成文件。",
		details: []string{
			"--file, -f      只输出指定生成文件（支持完整相对路径、路径后缀或文件名）",
			"--list, -l      列出全部生成文件及行数/字节数",
			"--all, -a       输出全部生成文件（文本模式带 ===== 路径 ===== 分隔）",
			"--json, -j      输出 JSON（包含选中文件内容与文件清单）",
		},
		examples: []string{
			"tilemcu code BLINK.tilemcu",
			"tilemcu code BLINK.tilemcu --list",
			"tilemcu code BLINK.tilemcu --file blocks.c",
			"tilemcu code BLINK.tilemcu --all --json",
		},
	},
	{
		name: "search", aliases: []string{"find"},
		usage:   "tilemcu search <工程.tilemcu> <关键词...> [--case] [--no-routines] [--no-blocks] [--no-code] [--no-sources] [--limit N] [--json]",
		summary: "在子程序（名称/函数名/C 签名/来源）、积木标题与参数、业务代码、源码文件名和源码内容中搜索文本，并输出可定位的位置。",
		details: []string{
			"--case, -c       区分大小写（默认忽略大小写）",
			"--no-routines    不搜索子程序名称、C 函数名、签名和来源",
			"--no-blocks      不搜索积木标题与积木参数",
			"--no-code        不搜索业务代码",
			"--no-sources     不搜索源码文件名与源码内容",
			"--limit N        最多输出 N 条结果",
			"--json, -j       输出结构化 JSON",
		},
		examples: []string{
			"tilemcu search BLINK.tilemcu oled",
			"tilemcu search BLINK.tilemcu \"GPIO\" --limit 20 --json",
		},
	},
	{
		name: "replace", aliases: nil,
		usage:   "tilemcu replace <工程.tilemcu> <查找文本> <替换文本> [--routines|--blocks|--code|--sources] [--case] [--dry-run] [--out 输出.tilemcu] [--json]",
		summary: "批量替换子程序名称、积木参数、积木标题、业务代码和源码中的文本；可用 --dry-run 先预览影响范围。",
		details: []string{
			"--routines / --blocks / --code / --sources  只替换指定范围（可组合；都不写时默认全部）",
			"--case, -c      区分大小写",
			"--dry-run       只统计替换数量，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        替换后校验有 error 时不保存",
			"--json, -j      输出替换统计与校验结果 JSON",
		},
		examples: []string{
			"tilemcu replace BLINK.tilemcu \"旧文本\" \"新文本\" --dry-run",
			"tilemcu replace BLINK.tilemcu \"PA0\" \"PA1\" --blocks --out fixed.tilemcu",
		},
	},
	{
		name: "rename-var", aliases: []string{"rename-variable"},
		usage:   "tilemcu rename-var <工程.tilemcu> <旧变量名> <新变量名> [--sources] [--out 输出.tilemcu] [--dry-run] [--json]",
		summary: "重命名工程变量并同步替换变量初值、积木参数、业务代码和附加源码中的标识符引用（不会误改包含相同子串的更长名称）。",
		details: []string{
			"--sources       同时修改导入源码文件（ImportedFiles）中的同名标识符（附加源码始终同步更新）",
			"--dry-run       只统计影响范围，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        重命名后校验有 error 时不保存",
			"--json, -j      输出重命名统计与校验结果 JSON",
		},
		examples: []string{
			"tilemcu rename-var BLINK.tilemcu temp_c temperature --dry-run",
			"tilemcu rename-var BLINK.tilemcu temp_c temperature --out renamed.tilemcu",
		},
	},
	{
		name: "audit", aliases: []string{"health"},
		usage:   "tilemcu audit <工程.tilemcu> [--fix] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]",
		summary: "工程体检：校验错误之外，还检查 OLED 初始化/字库/顺序、组件/模组初始化、断开的执行链，并可一键安全修复。",
		details: []string{
			"--fix, -f       自动补齐缺失初始化/字库块、调整 OLED 顺序、连接断链并修复引脚冲突",
			"--dry-run       与 --fix 配合，只模拟修复并展示剩余问题，不保存工程",
			"--out, -o       修复后保存到新工程文件（原工程不变）",
			"--strict        修复后校验仍有 error 时不保存",
			"--json, -j      输出结构化体检报告",
		},
		examples: []string{
			"tilemcu audit BLINK.tilemcu",
			"tilemcu audit BLINK.tilemcu --fix --json",
			"tilemcu audit OLED.tilemcu --fix --out OLED_fixed.tilemcu",
		},
	},
	{
		name: "export", aliases: nil,
		usage:   "tilemcu export <工程.tilemcu> [输出目录或.zip] [--target 平台] [--zip] [--json]",
		summary: "按目标 IDE 导出完整工程，支持 Keil / CMake / Makefile 等全部导出目标。",
		details: []string{
			"--target, -t    导出目标；不指定时沿用工程设置（可用 --list-targets 查看全部）",
			"--out, -o       导出目录或 ZIP 文件路径（也可用第二个位置参数指定）",
			"--zip           输出 ZIP 压缩包；输出路径以 .zip 结尾时自动启用",
			"--no-reports    不生成 pin-clock-report.txt / .pdf 报告",
			"--no-pin-txt    不生成引脚/时钟 TXT 报告",
			"--no-pin-pdf    不生成引脚/时钟 PDF 报告",
			"--with-devicetree  附带 STM32MP 设备树片段",
			"--with-wasm        附带 WASM 仿真工程",
			"--with-rtthread    附带 RT-Thread 适配包",
			"--list-targets  列出全部支持的导出目标",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu export BLINK.tilemcu D:\\out --target keil",
			"tilemcu export BLINK.tilemcu D:\\out.zip --target cmake",
			"tilemcu export --list-targets",
		},
	},
	{
		name: "build", aliases: []string{"compile"},
		usage:   "tilemcu build <工程.tilemcu> [--syntax-only] [--compiler 工具链] [--verbose] [--json]",
		summary: "在临时构建沙箱中编译工程并输出可烧录固件（不污染导出目录和源码）。",
		details: []string{
			"--syntax-only   仅做语法检查，不生成固件",
			"--compiler, -c  指定工具链：auto / arm-none-eabi-gcc / riscv64-unknown-elf-gcc / c51 / gcc / armclang",
			"--verbose, -v   显示编译命令和完整编译器输出",
			"--json, -j      输出 JSON（含诊断信息和固件路径）",
		},
		examples: []string{
			"tilemcu build BLINK.tilemcu",
			"tilemcu build BLINK.tilemcu --syntax-only",
		},
	},
	{
		name: "run", aliases: []string{"flash-run"},
		usage:   "tilemcu run <工程.tilemcu> [--no-flash] [--syntax-only] [--tool 工具] [--port 串口] [--baud 波特率] [--monitor] [--json]",
		summary: "一条命令完成 校验 → 构建固件 → 烧录，可选烧录后直接打开串口监视器。",
		details: []string{
			"校验存在 error 时中止并提示先运行 tilemcu fix；warn / info 不阻止构建",
			"--no-flash       只构建，不烧录",
			"--syntax-only    只做语法检查（自动跳过烧录）",
			"--compiler, -c   传给 build 的工具链；--verbose, -v 显示完整编译输出",
			"--tool           烧录工具 ID（stm32cube / stlink / stflash / openocd / pyocd / esptool）",
			"--port           烧录串口（esptool 等）；同时作为 --monitor 的默认串口",
			"--baud           烧录波特率",
			"--monitor        烧录成功后进入串口监视器（Ctrl+C 退出）",
			"--monitor-port   监视串口（默认沿用 --port；未指定且仅有一个串口时自动选择）",
			"--monitor-baud   监视波特率（默认 115200）",
			"--monitor-encoding  auto / gbk / utf-8",
			"--monitor-output 将监视文本同时写入日志文件",
			"--duration       监视持续时间（如 5s；不填持续监视）",
			"--json, -j       输出合并后的 JSON 报告（含 validation / build / flash / monitor）",
		},
		examples: []string{
			"tilemcu run BLINK.tilemcu",
			"tilemcu run BLINK.tilemcu --tool stlink",
			"tilemcu run BLINK.tilemcu --port COM3 --monitor --monitor-baud 115200",
		},
	},
	{
		name: "watch", aliases: nil,
		usage:   "tilemcu watch <工程.tilemcu> [--flash] [--syntax-only] [--interval 300ms] [--debounce 300ms] [--duration 10m] [--json]",
		summary: "监听工程文件，保存后自动校验并编译（加 --flash 连烧录一起自动执行）。",
		details: []string{
			"启动时先构建一次；之后每次检测到工程文件变化，自动重新执行 校验 → 构建",
			"构建失败不会退出监听，修改并保存后会继续自动重试",
			"默认只校验 + 构建；加 --flash 才会自动烧录",
			"--flash          构建通过后自动烧录（可配合 --tool / --port / --baud）",
			"--syntax-only    只做语法检查（不烧录）",
			"--compiler, -c   传给 build 的工具链；--verbose, -v 显示完整编译输出",
			"--interval       文件变化轮询间隔（默认 300ms）",
			"--debounce       保存后等待稳定再构建的防抖时间（默认 300ms）",
			"--duration       监听持续时间（如 10m；不填一直监听，Ctrl+C 退出）",
			"--json, -j       每个事件输出一行 JSON（watching / build / error / stopped）",
		},
		examples: []string{
			"tilemcu watch BLINK.tilemcu",
			"tilemcu watch BLINK.tilemcu --flash --port COM3",
			"tilemcu watch BLINK.tilemcu --syntax-only --json",
		},
	},
	{
		name: "import", aliases: nil,
		usage:   "tilemcu import <文件夹|源码文件> [-o 输出.tilemcu] [--name 工程名] [--force] [--json]",
		summary: "导入 Keil / C 工程文件夹或单个源码文件，保存为可编辑的 .tilemcu 工程。",
		details: []string{
			"--out, -o       输出工程路径，默认在当前目录以工程名保存",
			"--name, -n      覆盖导入后的工程名称",
			"--force, -f     输出文件已存在时覆盖",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu import D:\\MyKeilProject -o MyKeilProject.tilemcu",
			"tilemcu import D:\\demo\\main.c --json",
		},
	},
	{
		name: "flash", aliases: nil,
		usage:   "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片 [--tool 工具] [--port 串口] [--baud 波特率] [--json]",
		summary: "调用本机烧录工具将固件写入开发板；传入工程时自动查找最近一次构建的固件。",
		details: []string{
			"--chip          目标芯片型号（例如 STM32F103C8T6）；传入 .tilemcu 时可省略",
			"--tool          烧录工具 ID：stm32cube / stlink / stflash / openocd / pyocd / esptool",
			"--port          串口（esptool 等需要，例如 COM3）",
			"--baud          串口波特率（默认 460800）",
			"--list-tools    列出本机检测到的烧录工具",
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu flash --list-tools",
			"tilemcu flash BLINK.tilemcu",
			"tilemcu flash D:\\firmware\\blink.bin --chip STM32F103C8T6 --tool esptool --port COM3",
		},
	},
	{
		name: "monitor", aliases: []string{"serial"},
		usage:   "tilemcu monitor [串口] [--baud 115200] [--encoding auto|gbk|utf-8] [--duration 10s] [--send 文本] [--output 日志.txt] [--json]",
		summary: "命令行串口监视器：自动兼容 UTF-8/GBK 中文日志，支持发送指令、写日志、定时退出和列出串口。",
		details: []string{
			"串口可用位置参数、--port / -p 指定（如 COM3）；--list 列出本机串口；未指定且仅有一个串口时自动选择",
			"--baud, -b        波特率（默认 115200）",
			"--encoding, -e    auto（默认，自动识别 UTF-8 / GBK）/ gbk / utf-8",
			"--duration        到时自动退出（如 5s / 1m；不填持续监视，Ctrl+C 退出）",
			"--send            打开串口后发送一行文本，可重复；默认追加 CRLF，可用 --eol 调整",
			"--eol             发送行结尾：crlf（默认）/ lf / cr / none",
			"--interactive     从标准输入逐行读取并发送到串口",
			"--output, -o      将解码后的原文写入日志文件；--append 追加写入",
			"--timestamp       给终端输出每行加 [HH:MM:SS.mmm] 时间戳（日志文件仍保存纯文本）",
			"--quiet           不输出到终端（配合 --output 或 --json）",
			"--json, -j        结束时输出 JSON 摘要（含解码文本，最多保留 256 KB）",
			"--list            列出本机串口后退出",
		},
		examples: []string{
			"tilemcu monitor --list",
			"tilemcu monitor COM3 --baud 115200 --duration 10s",
			"tilemcu monitor COM3 --send AT+GMR --send AT+CIFSR --timestamp --output uart.log",
		},
	},
	{
		name: "size", aliases: []string{"firmware-size"},
		usage:   "tilemcu size [<工程.tilemcu>] [--elf 固件.elf] [--json]",
		summary: "分析固件 ELF 的 Flash / RAM 占用，并与芯片容量对比给出百分比和剩余空间。",
		details: []string{
			"不带 --elf 时自动读取该工程最近一次编译的固件 ELF",
			"--elf <文件>     指定要分析的 .elf / .axf / .bin 文件（.bin 仅估算 Flash）",
			"--json, -j       输出 JSON（含分段明细、百分比、容量告警）",
		},
		examples: []string{
			"tilemcu size .\\BLINK.tilemcu",
			"tilemcu size .\\BLINK.tilemcu --json",
			"tilemcu size --elf .\\firmware\\BLINK.elf",
		},
	},
	{
		name: "doctor", aliases: []string{"env"},
		usage:   "tilemcu doctor [--json]",
		summary: "检测本机编译器、make、烧录工具、Web 资源与配置目录。",
		details: []string{
			"--json, -j      输出 JSON",
		},
		examples: []string{
			"tilemcu doctor",
		},
	},
	{
		name: "serve", aliases: []string{"web"},
		usage:   "tilemcu serve [--port 8080] [--host 127.0.0.1] [--web-dir web] [--no-open]",
		summary: "启动浏览器 / WASM 版本地服务（与 --headless 相同）。",
		details: []string{
			"默认监听 8080；端口占用时自动尝试 8081、8082…",
			"--port / --host / --web-dir / --no-open / --open / --help 均由无头服务解析",
		},
		examples: []string{
			"tilemcu serve --port 8080 --no-open",
		},
	},
	{
		name: "version", aliases: []string{"--version", "-version"},
		usage:   "tilemcu version [--json]",
		summary: "显示 TileMCU 版本与运行环境。",
		details: []string{
			"--json, -j      输出 JSON",
		},
	},
}

// needsCLIConsole reports whether args are a CLI/headless invocation that needs
// stdio attached to the parent terminal on Windows (as opposed to a GUI launch
// or opening a project/file from Explorer). Keep this in sync with the dispatch
// in runCLIWithIO.
func needsCLIConsole(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "-gen-lora-pingpong", "-gen-radio-pingpong":
		return true
	}
	if hasHeadlessFlag(args) {
		return true
	}
	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	if cmd == "serve" || cmd == "web" {
		return true
	}
	if st, err := os.Stat(args[0]); err == nil && st != nil {
		return false
	}
	pathLike := strings.ContainsAny(args[0], `/\`) || isTileProjectFile(args[0]) ||
		isImportableSourceFile(args[0]) || strings.HasSuffix(strings.ToLower(args[0]), ".json")
	if pathLike && !strings.HasPrefix(args[0], "-") {
		return false
	}
	return true
}

func runCLI(args []string) int {
	return runCLIWithIO(args, os.Stdout, os.Stderr)
}

// runCLIWithIO returns -1 when args should be handled by the GUI or the
// legacy headless flag parser, otherwise it returns the process exit code.
func runCLIWithIO(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return -1
	}
	// Keep `--headless` / `--web` / `--serve` handled by runHeadless so all
	// existing launch scripts keep working exactly as before.
	if hasHeadlessFlag(args) {
		return -1
	}
	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch cmd {
	case "help", "--help", "-help", "-h", "/?":
		return cliRunHelp(rest, stdout, stderr)
	case "version", "--version", "-version":
		return cliRunVersion(rest, stdout, stderr)
	case "templates", "template", "list", "ls":
		return cliRunTemplates(rest, stdout, stderr)
	case "blocks":
		return cliRunBlocks(rest, stdout, stderr)
	case "block", "get-block":
		return cliRunBlock(rest, stdout, stderr)
	case "components":
		return cliRunComponents(rest, stdout, stderr)
	case "component":
		return cliRunComponent(rest, stdout, stderr)
	case "modules":
		return cliRunModules(rest, stdout, stderr)
	case "module":
		return cliRunModule(rest, stdout, stderr)
	case "parts":
		return cliRunParts(rest, stdout, stderr)
	case "chips":
		return cliRunChips(rest, stdout, stderr)
	case "chip":
		return cliRunChip(rest, stdout, stderr)
	case "cards":
		return cliRunCards(rest, stdout, stderr)
	case "targets":
		return cliRunTargets(rest, stdout, stderr)
	case "manifest", "schema":
		return cliRunManifest(rest, stdout, stderr)
	case "init":
		return cliRunInit(rest, stdout, stderr)
	case "inspect", "describe":
		return cliRunInspect(rest, stdout, stderr)
	case "endpoints":
		return cliRunEndpoints(rest, stdout, stderr)
	case "edges":
		return cliRunEdges(rest, stdout, stderr)
	case "add-block":
		return cliRunAddBlock(rest, stdout, stderr)
	case "update-block", "set-block":
		return cliRunUpdateBlock(rest, stdout, stderr)
	case "remove-block", "delete-block":
		return cliRunRemoveBlock(rest, stdout, stderr)
	case "connect":
		return cliRunConnect(rest, stdout, stderr)
	case "disconnect":
		return cliRunDisconnect(rest, stdout, stderr)
	case "add-routine":
		return cliRunAddRoutine(rest, stdout, stderr)
	case "remove-routine":
		return cliRunRemoveRoutine(rest, stdout, stderr)
	case "vars":
		return cliRunVars(rest, stdout, stderr)
	case "add-var":
		return cliRunAddVar(rest, stdout, stderr)
	case "remove-var":
		return cliRunRemoveVar(rest, stdout, stderr)
	case "set-project":
		return cliRunSetProject(rest, stdout, stderr)
	case "layout":
		return cliRunLayout(rest, stdout, stderr)
	case "compose", "from-json", "gen":
		return cliRunCompose(rest, stdout, stderr)
	case "apply":
		return cliRunApply(rest, stdout, stderr)
	case "new", "create":
		return cliRunNew(rest, stdout, stderr)
	case "info", "show":
		return cliRunInfo(rest, stdout, stderr)
	case "validate", "check":
		return cliRunValidate(rest, stdout, stderr)
	case "fix", "autofix":
		return cliRunFix(rest, stdout, stderr)
	case "remap-pin", "move-pin":
		return cliRunRemapPin(rest, stdout, stderr)
	case "tidy", "tidy-project":
		return cliRunTidy(rest, stdout, stderr)
	case "diff", "compare":
		return cliRunDiff(rest, stdout, stderr)
	case "code", "preview-code":
		return cliRunCode(rest, stdout, stderr)
	case "search", "find":
		return cliRunSearch(rest, stdout, stderr)
	case "replace":
		return cliRunReplace(rest, stdout, stderr)
	case "rename-var", "rename-variable":
		return cliRunRenameVar(rest, stdout, stderr)
	case "audit", "health":
		return cliRunAudit(rest, stdout, stderr)
	case "batch", "bulk":
		return cliRunBatch(rest, stdout, stderr)
	case "pinout", "wiring", "pinmap":
		return cliRunPinout(rest, stdout, stderr)
	case "size", "firmware-size":
		return cliRunSize(rest, stdout, stderr)
	case "export":
		return cliRunExport(rest, stdout, stderr)
	case "build", "compile":
		return cliRunBuild(rest, stdout, stderr)
	case "run", "flash-run":
		return cliRunRun(rest, stdout, stderr)
	case "watch":
		return cliRunWatch(rest, stdout, stderr)
	case "import":
		return cliRunImport(rest, stdout, stderr)
	case "flash":
		return cliRunFlash(rest, stdout, stderr)
	case "monitor", "serial":
		return cliRunMonitor(rest, stdout, stderr)
	case "doctor", "env":
		return cliRunDoctor(rest, stdout, stderr)
	case "serve", "web":
		return runHeadless(append([]string{"--headless"}, rest...))
	}
	// An existing file/folder argument keeps the old "open in GUI" behavior.
	if st, err := os.Stat(args[0]); err == nil && st != nil {
		return -1
	}
	pathLike := strings.ContainsAny(args[0], `/\`) || isTileProjectFile(args[0]) ||
		isImportableSourceFile(args[0]) || strings.HasSuffix(strings.ToLower(args[0]), ".json")
	if pathLike && !strings.HasPrefix(args[0], "-") {
		return -1
	}
	fmt.Fprintf(stderr, "未知命令或选项：%s\n\n%s", args[0], cliRootHelpText())
	return 2
}

func cliRootHelpText() string {
	var b strings.Builder
	b.WriteString("TileMCU 命令行工具\n\n")
	b.WriteString("用法：\n")
	b.WriteString("  tilemcu <命令> [选项]\n")
	b.WriteString("  tilemcu <工程.tilemcu>        在图形界面中打开工程\n")
	b.WriteString("  tilemcu                       启动图形界面\n\n")
	b.WriteString("命令：\n")
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	for _, spec := range cliCommandSpecs {
		fmt.Fprintf(tw, "  %s\t%s\n", spec.name, spec.summary)
	}
	_ = tw.Flush()
	b.WriteString("\n常用示例：\n")
	b.WriteString("  tilemcu templates 充电区\n")
	b.WriteString("  tilemcu new blink BLINK.tilemcu\n")
	b.WriteString("  tilemcu info BLINK.tilemcu\n")
	b.WriteString("  tilemcu validate BLINK.tilemcu\n")
	b.WriteString("  tilemcu export BLINK.tilemcu D:\\out --target keil\n")
	b.WriteString("  tilemcu build BLINK.tilemcu\n")
	b.WriteString("  tilemcu watch BLINK.tilemcu\n")
	b.WriteString("  tilemcu import D:\\MyKeilProject -o MyProject.tilemcu\n")
	b.WriteString("  tilemcu flash --list-tools\n")
	b.WriteString("  tilemcu doctor\n\n")
	b.WriteString("运行 `tilemcu help <命令>` 查看详细选项；大多数命令支持 --json 输出。\n")
	return b.String()
}

func cliFindCommand(name string) *cliCommandSpec {
	low := strings.ToLower(strings.TrimSpace(name))
	for i := range cliCommandSpecs {
		spec := &cliCommandSpecs[i]
		if low == spec.name {
			return spec
		}
		for _, alias := range spec.aliases {
			if low == alias {
				return spec
			}
		}
	}
	return nil
}

func cliCommandHelpText(spec *cliCommandSpec) string {
	var b strings.Builder
	fmt.Fprintf(&b, "用法：%s\n\n%s\n", spec.usage, spec.summary)
	if len(spec.details) > 0 {
		b.WriteString("\n选项与说明：\n")
		for _, line := range spec.details {
			b.WriteString("  " + line + "\n")
		}
	}
	if len(spec.examples) > 0 {
		b.WriteString("\n示例：\n")
		for _, line := range spec.examples {
			b.WriteString("  " + line + "\n")
		}
	}
	return b.String()
}

func cliRunHelp(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"help": {name: "help"}, "h": {name: "help"},
	})
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu help [命令]")
	}
	if parsed.set["help"] {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	if len(parsed.positionals) == 0 {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	name := parsed.positionals[0]
	if name == "help" {
		fmt.Fprint(stdout, cliRootHelpText())
		return 0
	}
	spec := cliFindCommand(name)
	if spec == nil {
		fmt.Fprintf(stderr, "未知命令：%s\n\n%s", name, cliRootHelpText())
		return 2
	}
	fmt.Fprint(stdout, cliCommandHelpText(spec))
	return 0
}

// appVersion is the current TileMCU project version. Packaging scripts may
// override it at link time with -ldflags "-X main.appVersion=<version>".
var appVersion = "0.0.3"

func cliVersionInfo() map[string]string {
	version := appVersion
	revision := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := strings.TrimSpace(bi.Main.Version); v != "" && v != "(devel)" && !strings.HasPrefix(v, "v0.0.0-") {
			version = v
		}
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && s.Value != "" {
				revision = s.Value
				if len(revision) > 7 {
					revision = revision[:7]
				}
			}
		}
	}
	return map[string]string{
		"version":  version,
		"revision": revision,
		"go":       runtime.Version(),
		"os":       runtime.GOOS,
		"arch":     runtime.GOARCH,
	}
}

func cliRunVersion(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"help": {name: "help"}, "h": {name: "help"},
	})
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu version [--json]")
	}
	if parsed.set["help"] {
		fmt.Fprint(stdout, cliCommandHelpText(cliFindCommand("version")))
		return 0
	}
	info := cliVersionInfo()
	if parsed.set["json"] {
		cliWriteJSON(stdout, info)
		return 0
	}
	ver := info["version"]
	if info["revision"] != "" {
		ver += " (" + info["revision"] + ")"
	}
	fmt.Fprintf(stdout, "TileMCU %s\nGo: %s\n平台: %s/%s\n", ver, info["go"], info["os"], info["arch"])
	return 0
}

func cliUsageError(stderr io.Writer, message, usage string) int {
	fmt.Fprintf(stderr, "参数错误：%s\n用法：%s\n", message, usage)
	return 2
}

func cliWriteJSON(w io.Writer, v interface{}) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

type cliParsedArgs struct {
	positionals []string
	values      map[string]string
	multi       map[string][]string
	set         map[string]bool
}

// parseCLIArgs accepts options before, between, or after positional arguments,
// which makes `tilemcu export app.tilemcu out --target keil` and
// `tilemcu export --target keil app.tilemcu out` behave the same.
func parseCLIArgs(args []string, specs map[string]cliFlagSpec) (*cliParsedArgs, error) {
	out := &cliParsedArgs{values: map[string]string{}, multi: map[string][]string{}, set: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out.positionals = append(out.positionals, args[i+1:]...)
			break
		}
		if a == "" || a == "-" || !strings.HasPrefix(a, "-") {
			out.positionals = append(out.positionals, a)
			continue
		}
		raw := strings.TrimLeft(a, "-")
		name, inline, hasInline := strings.Cut(raw, "=")
		name = strings.ToLower(name)
		spec, ok := specs[name]
		if !ok {
			return nil, fmt.Errorf("未知选项 -%s", name)
		}
		if spec.value {
			if hasInline {
				if inline == "" {
					return nil, fmt.Errorf("选项 --%s 缺少参数值", spec.name)
				}
				out.values[spec.name] = inline
				out.multi[spec.name] = append(out.multi[spec.name], inline)
				out.set[spec.name] = true
				continue
			}
			if i+1 >= len(args) {
				return nil, fmt.Errorf("选项 --%s 缺少参数值", spec.name)
			}
			i++
			out.values[spec.name] = args[i]
			out.multi[spec.name] = append(out.multi[spec.name], args[i])
			out.set[spec.name] = true
			continue
		}
		if hasInline {
			switch strings.ToLower(inline) {
			case "1", "true", "yes", "on":
				out.set[spec.name] = true
			case "0", "false", "no", "off":
				out.set[spec.name] = false
			default:
				return nil, fmt.Errorf("选项 --%s 的布尔值无效：%s", spec.name, inline)
			}
			continue
		}
		out.set[spec.name] = true
	}
	return out, nil
}

func cliHelpFlagSpecs() map[string]cliFlagSpec {
	return map[string]cliFlagSpec{
		"help": {name: "help"}, "h": {name: "help"},
	}
}

func cliWithHelp(specs map[string]cliFlagSpec) map[string]cliFlagSpec {
	out := map[string]cliFlagSpec{}
	for k, v := range cliHelpFlagSpecs() {
		out[k] = v
	}
	for k, v := range specs {
		out[k] = v
	}
	return out
}

func cliMaybeHelp(parsed *cliParsedArgs, command string, stdout io.Writer) bool {
	if !parsed.set["help"] {
		return false
	}
	if spec := cliFindCommand(command); spec != nil {
		fmt.Fprint(stdout, cliCommandHelpText(spec))
	} else {
		fmt.Fprint(stdout, cliRootHelpText())
	}
	return true
}

type cliTemplateInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Badge       string `json:"badge,omitempty"`
	Chip        string `json:"chip"`
	Description string `json:"description,omitempty"`
}

func cliTemplateToInfo(t ProjectTemplate) cliTemplateInfo {
	return cliTemplateInfo{
		ID:          t.ID,
		Name:        t.Name,
		Category:    TemplateCategoryOf(t),
		Badge:       t.Badge,
		Chip:        t.Chip,
		Description: t.Description,
	}
}

func cliTemplateMatches(t ProjectTemplate, terms []string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		t.ID, t.Name, t.Badge, t.Chip, t.Description, TemplateCategoryOf(t),
	}, "\n"))
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" && !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func cliRunTemplates(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"full": {name: "full"}, "f": {name: "full"},
		"category": {name: "category", value: true}, "c": {name: "category", value: true},
		"chip": {name: "chip", value: true},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu templates [关键词...] [--category 分类] [--chip 芯片]")
	}
	if cliMaybeHelp(parsed, "templates", stdout) {
		return 0
	}
	terms := append([]string{}, parsed.positionals...)
	category := strings.TrimSpace(parsed.values["category"])
	chipFilter := strings.ToLower(strings.TrimSpace(parsed.values["chip"]))
	all := ListProjectTemplates()
	filtered := make([]ProjectTemplate, 0, len(all))
	for _, t := range all {
		if category != "" && category != TemplateCategoryAll && !strings.EqualFold(category, "all") {
			if TemplateCategoryOf(t) != category {
				continue
			}
		}
		if chipFilter != "" && !strings.Contains(strings.ToLower(t.Chip), chipFilter) {
			continue
		}
		if len(terms) > 0 && !cliTemplateMatches(t, terms) {
			continue
		}
		filtered = append(filtered, t)
	}
	if parsed.set["json"] {
		items := make([]cliTemplateInfo, 0, len(filtered))
		for _, t := range filtered {
			items = append(items, cliTemplateToInfo(t))
		}
		cliWriteJSON(stdout, items)
		return 0
	}
	if len(filtered) == 0 {
		fmt.Fprintln(stdout, "没有匹配的模板。")
		return 0
	}
	fmt.Fprintf(stdout, "共 %d 个模板：\n", len(filtered))
	groups := map[string][]ProjectTemplate{}
	for _, t := range filtered {
		cat := TemplateCategoryOf(t)
		groups[cat] = append(groups[cat], t)
	}
	order := append([]string{}, TemplateCategoryOrder...)
	seen := map[string]bool{}
	for _, cat := range order {
		seen[cat] = true
	}
	for cat := range groups {
		if !seen[cat] {
			order = append(order, cat)
		}
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	for _, cat := range order {
		items := groups[cat]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(tw, "\n[%s]（%d 个）\n", cat, len(items))
		fmt.Fprintln(tw, "  ID\t芯片\t名称")
		for _, t := range items {
			fmt.Fprintf(tw, "  %s\t%s\t%s\n", t.ID, t.Chip, t.Name)
			if parsed.set["full"] && strings.TrimSpace(t.Description) != "" {
				fmt.Fprintf(tw, "  \t\t%s\n", t.Description)
			}
		}
	}
	_ = tw.Flush()
	return 0
}

func cliFindTemplate(query string) (*ProjectTemplate, []ProjectTemplate, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil, nil, fmt.Errorf("缺少模板 ID 或名称")
	}
	all := ListProjectTemplates()
	for i := range all {
		if strings.EqualFold(all[i].ID, q) || strings.EqualFold(all[i].Name, q) {
			t := all[i]
			return &t, nil, nil
		}
	}
	matches := make([]ProjectTemplate, 0, 4)
	for _, t := range all {
		if strings.Contains(strings.ToLower(t.ID), q) ||
			strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(t.Badge), q) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		t := matches[0]
		return &t, nil, nil
	}
	if len(matches) > 1 {
		limit := len(matches)
		if limit > 10 {
			limit = 10
		}
		ids := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			ids = append(ids, matches[i].ID)
		}
		return nil, matches, fmt.Errorf("模板名称不唯一，请使用完整模板 ID：%s", strings.Join(ids, "、"))
	}
	return nil, nil, fmt.Errorf("未找到模板 %q；运行 `tilemcu templates %s` 查看可用模板", query, query)
}

type cliProjectSummary struct {
	Path         string     `json:"path,omitempty"`
	Name         string     `json:"name"`
	Description  string     `json:"description,omitempty"`
	Chip         string     `json:"chip"`
	Core         string     `json:"core,omitempty"`
	Target       string     `json:"target"`
	TargetLabel  string     `json:"targetLabel"`
	Toolchain    string     `json:"toolchain,omitempty"`
	CStandard    string     `json:"cStandard,omitempty"`
	OptLevel     string     `json:"optLevel,omitempty"`
	Routines     int        `json:"routines"`
	Subroutines  int        `json:"subroutines"`
	Blocks       int        `json:"blocks"`
	Variables    int        `json:"variables"`
	Imported     bool       `json:"imported"`
	ErrorCount   int        `json:"errorCount"`
	WarningCount int        `json:"warningCount"`
	Issues       []cliIssue `json:"issues,omitempty"`
}

type cliIssue struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

func cliSummarizeProject(p *Project, path string) cliProjectSummary {
	p.EnsureSettings()
	target := EffectiveExportTarget(p)
	core := ""
	if chip := ChipByName(p.Chip); chip != nil {
		core = chip.Core
	}
	routines := len(p.Routines)
	blocks := 0
	for _, r := range p.Routines {
		if r != nil {
			blocks += len(r.Blocks)
		}
	}
	rawIssues := ValidateProject(p)
	issues := make([]cliIssue, 0, len(rawIssues))
	errCount, warnCount := 0, 0
	for _, is := range rawIssues {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		if sev == "error" {
			errCount++
		} else if sev == "warn" || sev == "warning" {
			warnCount++
		}
		issues = append(issues, cliIssue{Severity: sev, Message: is.Message})
	}
	absPath := path
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			absPath = abs
		}
	}
	return cliProjectSummary{
		Path:         absPath,
		Name:         p.Name,
		Description:  p.Description,
		Chip:         p.Chip,
		Core:         core,
		Target:       target,
		TargetLabel:  ExportTargetLabel(target),
		Toolchain:    p.Settings.Toolchain,
		CStandard:    p.Settings.CStandard,
		OptLevel:     p.Settings.OptLevel,
		Routines:     routines,
		Subroutines:  maxInt(routines-1, 0),
		Blocks:       blocks,
		Variables:    len(p.Variables),
		Imported:     p.ImportedFrom != "" || len(p.ImportedFiles) > 0 || len(p.ExtraSources) > 0,
		ErrorCount:   errCount,
		WarningCount: warnCount,
		Issues:       issues,
	}
}

func cliLoadProject(path string) (*Project, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("缺少工程文件路径")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取工程文件 %s：%w", path, err)
	}
	if st.IsDir() {
		return nil, fmt.Errorf("%s 是文件夹；请指定 .tilemcu 工程文件", path)
	}
	p, err := OpenProjectFile(path)
	if err != nil {
		return nil, fmt.Errorf("打开工程失败：%w", err)
	}
	return p, nil
}

func cliRunNew(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"force": {name: "force"}, "f": {name: "force"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	if cliMaybeHelp(parsed, "new", stdout) {
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少模板 ID 或名称", "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	if len(parsed.positionals) > 2 {
		return cliUsageError(stderr, "位置参数过多", "tilemcu new <模板ID或名称> [输出.tilemcu]")
	}
	tpl, matches, err := cliFindTemplate(parsed.positionals[0])
	if err != nil {
		if len(matches) > 0 {
			fmt.Fprintf(stderr, "找到 %d 个匹配模板：\n", len(matches))
			for _, t := range matches {
				fmt.Fprintf(stderr, "  %s\t%s\t%s\n", t.ID, t.Chip, t.Name)
			}
			fmt.Fprintf(stderr, "\n错误：%s\n", err.Error())
			return 2
		}
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	build := tpl.Build
	if build == nil {
		build = func() *Project { return buildPresetTemplateProject(tpl.ID) }
	}
	p := build()
	if p == nil {
		fmt.Fprintf(stderr, "错误：模板 %s 构建失败（模板资源缺失或尚未加载）\n", tpl.ID)
		return 1
	}
	p.EnsureSettings()
	if name := strings.TrimSpace(parsed.values["name"]); name != "" {
		p.Name = name
	}
	if targetArg := strings.TrimSpace(parsed.values["target"]); targetArg != "" {
		target := canonicalExportTarget(targetArg)
		if target == "" {
			fmt.Fprintf(stderr, "错误：不支持的导出目标 %q；运行 `tilemcu export --list-targets` 查看支持列表\n", targetArg)
			return 2
		}
		p.Settings.TargetPlatform = target
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if len(parsed.positionals) == 2 {
		if outPath != "" {
			return cliUsageError(stderr, "输出路径重复指定（位置参数与 --out）", "tilemcu new <模板ID或名称> [输出.tilemcu]")
		}
		outPath = parsed.positionals[1]
	}
	if outPath == "" {
		outPath = safeFileName(p.Name) + TileMCUFileExtension
	}
	outPath = EnsureTileMCUExtension(outPath)
	if abs, err := filepath.Abs(outPath); err == nil {
		outPath = abs
	}
	if _, err := os.Stat(outPath); err == nil && !parsed.set["force"] {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 可覆盖，旧版本会保留快照）\n", outPath)
		return 1
	}
	snapshot, _, err := SaveProjectFile(outPath, p)
	if err != nil {
		fmt.Fprintln(stderr, "错误：保存工程失败："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, outPath)
	if parsed.set["json"] {
		out := struct {
			cliProjectSummary
			TemplateID   string `json:"templateId"`
			TemplateName string `json:"templateName"`
			Snapshot     string `json:"snapshot,omitempty"`
		}{
			cliProjectSummary: summary,
			TemplateID:        tpl.ID,
			TemplateName:      tpl.Name,
			Snapshot:          snapshot,
		}
		cliWriteJSON(stdout, out)
		return 0
	}
	fmt.Fprintf(stdout, "已创建工程：%s\n", outPath)
	fmt.Fprintf(stdout, "模板：%s（%s）\n", tpl.Name, tpl.ID)
	fmt.Fprintf(stdout, "工程名：%s\n芯片：%s\n目标平台：%s\n", p.Name, p.Chip, ExportTargetLabel(summary.Target))
	fmt.Fprintf(stdout, "画布：%d 个（%d 个子程序），积木：%d 个\n", summary.Routines, summary.Subroutines, summary.Blocks)
	if snapshot != "" {
		fmt.Fprintf(stdout, "旧版本快照：%s\n", snapshot)
	}
	return 0
}

func cliRunInfo(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu info <工程.tilemcu>")
	}
	if cliMaybeHelp(parsed, "info", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu info <工程.tilemcu>")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, parsed.positionals[0])
	if parsed.set["json"] {
		cliWriteJSON(stdout, summary)
		return 0
	}
	fmt.Fprintf(stdout, "工程：%s\n", summary.Name)
	fmt.Fprintf(stdout, "文件：%s\n", summary.Path)
	if summary.Core != "" {
		fmt.Fprintf(stdout, "芯片：%s（%s）\n", summary.Chip, summary.Core)
	} else {
		fmt.Fprintf(stdout, "芯片：%s\n", summary.Chip)
	}
	fmt.Fprintf(stdout, "目标平台：%s（%s）\n", summary.TargetLabel, summary.Target)
	fmt.Fprintf(stdout, "构建设置：%s / %s / %s\n", summary.Toolchain, summary.CStandard, summary.OptLevel)
	fmt.Fprintf(stdout, "画布：%d 个（%d 个子程序），积木：%d 个，变量：%d 个\n",
		summary.Routines, summary.Subroutines, summary.Blocks, summary.Variables)
	if summary.Imported {
		fmt.Fprintln(stdout, "来源：导入工程（保留原始源码树）")
	}
	if summary.ErrorCount > 0 {
		fmt.Fprintf(stdout, "校验：%d 个错误，%d 个警告\n", summary.ErrorCount, summary.WarningCount)
		for _, issue := range summary.Issues {
			if issue.Severity == "error" {
				fmt.Fprintf(stdout, "  [ERROR] %s\n", issue.Message)
			}
		}
	} else if summary.WarningCount > 0 {
		fmt.Fprintf(stdout, "校验：通过（%d 个警告）\n", summary.WarningCount)
	} else {
		fmt.Fprintln(stdout, "校验：通过")
	}
	if summary.Description != "" {
		fmt.Fprintf(stdout, "描述：%s\n", summary.Description)
	}
	return 0
}

type cliValidateReport struct {
	Path         string     `json:"path"`
	Name         string     `json:"name"`
	Chip         string     `json:"chip"`
	Target       string     `json:"target"`
	TargetLabel  string     `json:"targetLabel"`
	OK           bool       `json:"ok"`
	ErrorCount   int        `json:"errorCount"`
	WarningCount int        `json:"warningCount"`
	Issues       []cliIssue `json:"issues"`
	Warnings     []string   `json:"warnings,omitempty"`
	Generated    int        `json:"generatedFiles"`
	Routines     int        `json:"routines"`
	Blocks       int        `json:"blocks"`
}

func cliRunValidate(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu validate <工程.tilemcu>")
	}
	if cliMaybeHelp(parsed, "validate", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu validate <工程.tilemcu>")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	report := cliValidateReport{
		Path:        parsed.positionals[0],
		Name:        work.Name,
		Chip:        work.Chip,
		Target:      target,
		TargetLabel: ExportTargetLabel(target),
		Issues:      []cliIssue{},
		Routines:    len(work.Routines),
		Blocks:      cliCountBlocks(work),
	}
	if abs, err := filepath.Abs(report.Path); err == nil {
		report.Path = abs
	}
	if rawTarget := strings.TrimSpace(work.Settings.TargetPlatform); rawTarget != "" && canonicalExportTarget(rawTarget) == "" {
		report.ErrorCount++
		report.Issues = append(report.Issues, cliIssue{Severity: "error", Message: "目标平台无效：" + rawTarget})
	}
	for _, is := range ValidateProject(work) {
		sev := strings.ToLower(strings.TrimSpace(is.Severity))
		if sev == "" {
			sev = "warn"
		}
		if sev == "error" {
			report.ErrorCount++
		} else if sev == "warn" || sev == "warning" {
			sev = "warn"
			report.WarningCount++
		}
		report.Issues = append(report.Issues, cliIssue{Severity: sev, Message: is.Message})
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		report.ErrorCount++
		report.Issues = append(report.Issues, cliIssue{Severity: "error", Message: reason})
	}
	if report.ErrorCount == 0 {
		gen := GenerateProjectForTarget(work)
		if gen != nil {
			report.Generated = len(gen.Files)
			report.Warnings = append(report.Warnings, gen.Warnings...)
		}
	}
	report.WarningCount += len(report.Warnings)
	report.OK = report.ErrorCount == 0
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
	} else {
		fmt.Fprintf(stdout, "校验工程：%s\n", report.Path)
		fmt.Fprintf(stdout, "工程：%s（%s）\n目标平台：%s\n", report.Name, report.Chip, report.TargetLabel)
		for _, issue := range report.Issues {
			fmt.Fprintf(stdout, "  [%s] %s\n", strings.ToUpper(issue.Severity), issue.Message)
		}
		for _, warning := range report.Warnings {
			fmt.Fprintf(stdout, "  [WARN] %s\n", warning)
		}
		if report.OK {
			fmt.Fprintf(stdout, "通过：未发现错误（生成文件 %d 个，%d 条警告）\n", report.Generated, report.WarningCount)
		} else {
			fmt.Fprintf(stdout, "失败：发现 %d 个错误，%d 条警告\n", report.ErrorCount, report.WarningCount)
		}
	}
	if !report.OK {
		return 1
	}
	return 0
}

func cliCountBlocks(p *Project) int {
	total := 0
	if p == nil {
		return 0
	}
	for _, r := range p.Routines {
		if r != nil {
			total += len(r.Blocks)
		}
	}
	return total
}

type cliExportTargetInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func cliSupportedTargets() []cliExportTargetInfo {
	out := make([]cliExportTargetInfo, 0, len(validTargetPlatforms))
	for _, key := range validTargetPlatforms {
		out = append(out, cliExportTargetInfo{Key: key, Label: ExportTargetLabel(key)})
	}
	return out
}

type cliExportReport struct {
	OK          bool     `json:"ok"`
	Dest        string   `json:"dest"`
	Archive     bool     `json:"archive"`
	Target      string   `json:"target"`
	TargetLabel string   `json:"targetLabel"`
	Prefix      string   `json:"prefix,omitempty"`
	FileCount   int      `json:"fileCount"`
	Files       []string `json:"files,omitempty"`
	Bytes       int      `json:"bytes"`
	Routines    int      `json:"routines"`
	Blocks      int      `json:"blocks"`
	Preserved   int      `json:"preserved,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

func cliRunExport(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"target": {name: "target", value: true}, "t": {name: "target", value: true},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"zip":          {name: "zip"},
		"list-targets": {name: "list-targets"}, "list": {name: "list-targets"},
		"no-reports":      {name: "no-reports"},
		"no-pin-txt":      {name: "no-pin-txt"},
		"no-pin-pdf":      {name: "no-pin-pdf"},
		"with-devicetree": {name: "with-devicetree"},
		"with-wasm":       {name: "with-wasm"},
		"with-rtthread":   {name: "with-rtthread"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	if cliMaybeHelp(parsed, "export", stdout) {
		return 0
	}
	if parsed.set["list-targets"] {
		targets := cliSupportedTargets()
		if parsed.set["json"] {
			cliWriteJSON(stdout, targets)
			return 0
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "目标标识\t说明")
		for _, t := range targets {
			fmt.Fprintf(tw, "%s\t%s\n", t.Key, t.Label)
		}
		_ = tw.Flush()
		return 0
	}
	if len(parsed.positionals) == 0 {
		return cliUsageError(stderr, "缺少工程文件", "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	if len(parsed.positionals) > 2 {
		return cliUsageError(stderr, "位置参数过多", "tilemcu export <工程.tilemcu> [输出目录] [--target 平台]")
	}
	projectPath := parsed.positionals[0]
	p, err := cliLoadProject(projectPath)
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	absProject := projectPath
	if abs, err := filepath.Abs(projectPath); err == nil {
		absProject = abs
	}
	work := p.DeepCopy()
	work.EnsureSettings()
	target := EffectiveExportTarget(work)
	if targetArg := strings.TrimSpace(parsed.values["target"]); targetArg != "" {
		target = canonicalExportTarget(targetArg)
		if target == "" {
			fmt.Fprintf(stderr, "错误：不支持的导出目标 %q；运行 `tilemcu export --list-targets` 查看支持列表\n", targetArg)
			return 2
		}
	}
	if reason := exportTargetUnavailableReason(work, target); reason != "" {
		fmt.Fprintln(stderr, "错误："+reason)
		return 1
	}
	work.Settings.TargetPlatform = target
	opts := ExportOptionsForProject(work)
	if parsed.set["no-reports"] {
		opts.PinClockTXT = false
		opts.PinClockPDF = false
	}
	if parsed.set["no-pin-txt"] {
		opts.PinClockTXT = false
	}
	if parsed.set["no-pin-pdf"] {
		opts.PinClockPDF = false
	}
	if parsed.set["with-devicetree"] {
		opts.DeviceTree = true
	}
	if parsed.set["with-wasm"] {
		opts.WasmSim = true
	}
	if parsed.set["with-rtthread"] {
		opts.RTThread = true
	}

	destArg := strings.TrimSpace(parsed.values["out"])
	if len(parsed.positionals) == 2 {
		if destArg != "" {
			return cliUsageError(stderr, "输出路径重复指定（位置参数与 --out）", "tilemcu export <工程.tilemcu> [输出目录]")
		}
		destArg = parsed.positionals[1]
	}
	zipMode := parsed.set["zip"] || strings.EqualFold(filepath.Ext(destArg), ".zip")

	if zipMode {
		arc, err := BuildExportArchiveWithOptions(work, opts)
		if err != nil {
			fmt.Fprintln(stderr, "错误：导出失败："+err.Error())
			return 1
		}
		dest := destArg
		if dest == "" {
			dest = arc.Filename
		} else if !strings.EqualFold(filepath.Ext(dest), ".zip") {
			dest = filepath.Join(dest, arc.Filename)
		}
		if abs, err := filepath.Abs(dest); err == nil {
			dest = abs
		}
		if err := cliWriteFileAtomic(dest, arc.Data); err != nil {
			fmt.Fprintln(stderr, "错误：写入 ZIP 失败："+err.Error())
			return 1
		}
		res := arc.Result
		report := cliExportReport{
			OK:          true,
			Dest:        dest,
			Archive:     true,
			Target:      target,
			TargetLabel: ExportTargetLabel(target),
			Files:       res.Files,
			FileCount:   len(res.Files),
			Bytes:       len(arc.Data),
			Routines:    res.Routines,
			Blocks:      res.Blocks,
			Preserved:   res.Preserved,
			Warnings:    res.Warnings,
		}
		if parsed.set["json"] {
			cliWriteJSON(stdout, report)
			return 0
		}
		fmt.Fprintf(stdout, "导出完成（ZIP）：%s\n", report.Dest)
		fmt.Fprintf(stdout, "目标平台：%s（%s）\n", report.TargetLabel, report.Target)
		fmt.Fprintf(stdout, "文件：%d 个，大小：%d 字节\n", report.FileCount, report.Bytes)
		for _, wmsg := range report.Warnings {
			fmt.Fprintln(stdout, "警告："+wmsg)
		}
		return 0
	}

	dest := destArg
	if dest == "" {
		if remembered := LoadRememberedExportDir(absProject, p.Name); strings.TrimSpace(remembered) != "" {
			dest = remembered
		} else if strings.TrimSpace(p.ExportDir) != "" {
			dest = p.ExportDir
		} else {
			dest = filepath.Join(filepath.Dir(absProject), safeFileName(p.Name)+"_export")
			fmt.Fprintf(stdout, "未指定输出目录，使用默认目录：%s\n", dest)
		}
	}
	res, err := ExportProjectWithOptions(work, dest, opts)
	if err != nil {
		fmt.Fprintln(stderr, "错误：导出失败："+err.Error())
		return 1
	}
	report := cliExportReport{
		OK:          true,
		Dest:        res.Dest,
		Target:      target,
		TargetLabel: ExportTargetLabel(target),
		Prefix:      res.Prefix,
		Files:       res.Files,
		FileCount:   len(res.Files),
		Bytes:       res.Bytes,
		Routines:    res.Routines,
		Blocks:      res.Blocks,
		Preserved:   res.Preserved,
		Warnings:    res.Warnings,
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	fmt.Fprintf(stdout, "导出完成：%s\n", report.Dest)
	fmt.Fprintf(stdout, "目标平台：%s（%s）\n", report.TargetLabel, report.Target)
	fmt.Fprintf(stdout, "文件：%d 个，大小：%d 字节，积木：%d 个\n", report.FileCount, report.Bytes, report.Blocks)
	for _, wmsg := range report.Warnings {
		fmt.Fprintln(stdout, "警告："+wmsg)
	}
	return 0
}

func cliWriteFileAtomic(path string, data []byte) error {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type cliBuildReport struct {
	OK          bool                `json:"ok"`
	Message     string              `json:"message"`
	Toolchain   string              `json:"toolchain,omitempty"`
	Compiler    string              `json:"compiler,omitempty"`
	TargetChip  string              `json:"targetChip,omitempty"`
	ProjectTool string              `json:"projectToolchain,omitempty"`
	Command     string              `json:"command,omitempty"`
	Output      string              `json:"output,omitempty"`
	Diagnostics []CompileDiagnostic `json:"diagnostics,omitempty"`
	Errors      int                 `json:"errors"`
	Warnings    int                 `json:"warnings"`
	DurationMS  int64               `json:"durationMs"`
	Checked     int                 `json:"checkedFiles"`
	OutputDir   string              `json:"outputDir,omitempty"`
	Skipped     []string            `json:"skipped,omitempty"`
	Firmware    []FirmwareArtifact  `json:"firmware,omitempty"`
	Size        *FirmwareSizeReport `json:"size,omitempty"`
}

func cliValidCompiler(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return "", true
	case "arm-none-eabi-gcc", "arm-gcc", "armgcc":
		return "arm-none-eabi-gcc", true
	case "riscv64-unknown-elf-gcc", "riscv", "riscv-gcc":
		return "riscv64-unknown-elf-gcc", true
	case "c51", "keil-c51":
		return "c51", true
	case "gcc", "host-gcc":
		return "gcc", true
	case "armclang", "armcc6":
		return "armclang", true
	}
	return "", false
}

func cliRunBuild(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"syntax-only": {name: "syntax-only"},
		"compiler":    {name: "compiler", value: true}, "c": {name: "compiler", value: true},
		"verbose": {name: "verbose"}, "v": {name: "verbose"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu build <工程.tilemcu> [--syntax-only] [--compiler 工具链]")
	}
	if cliMaybeHelp(parsed, "build", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要且只能指定一个工程文件", "tilemcu build <工程.tilemcu> [--syntax-only]")
	}
	p, err := cliLoadProject(parsed.positionals[0])
	if err != nil {
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	preferred, ok := cliValidCompiler(parsed.values["compiler"])
	if !ok {
		fmt.Fprintf(stderr, "错误：不支持的编译器 %q\n", parsed.values["compiler"])
		return 2
	}
	if parsed.set["syntax-only"] && preferred == "" {
		preferred = "gcc"
	}
	if !parsed.set["json"] {
		mode := "构建固件"
		if parsed.set["syntax-only"] || preferred == "gcc" || preferred == "armclang" {
			mode = "语法检查"
		}
		fmt.Fprintf(stdout, "开始%s：%s（%s）\n", mode, p.Name, p.Chip)
	}
	res := CompileProject(p, preferred)
	if res == nil {
		fmt.Fprintln(stderr, "错误：编译没有返回结果")
		return 1
	}
	report := cliBuildReport{
		OK:          res.OK,
		Message:     res.Message,
		Toolchain:   res.Toolchain,
		Compiler:    res.Compiler,
		TargetChip:  res.TargetChip,
		ProjectTool: res.ProjectTool,
		Command:     res.Command,
		Output:      res.Output,
		Diagnostics: res.Diagnostics,
		Errors:      res.Errors,
		Warnings:    res.Warnings,
		DurationMS:  res.DurationMS,
		Checked:     res.CheckedFiles,
		OutputDir:   res.OutputDir,
		Skipped:     res.Skipped,
		Firmware:    res.Firmware,
		Size:        res.Size,
	}
	if parsed.set["json"] {
		if !parsed.set["verbose"] && report.OK {
			report.Output = ""
		}
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	fmt.Fprintf(stdout, "结果：%s\n", report.Message)
	if report.Toolchain != "" {
		fmt.Fprintf(stdout, "工具链：%s", report.Toolchain)
		if report.Compiler != "" {
			fmt.Fprintf(stdout, "（%s）", report.Compiler)
		}
		fmt.Fprintln(stdout)
	}
	fmt.Fprintf(stdout, "检查文件：%d 个，错误：%d，警告：%d，耗时：%d ms\n",
		report.Checked, report.Errors, report.Warnings, report.DurationMS)
	for _, d := range report.Diagnostics {
		loc := d.File
		if d.Line > 0 {
			loc += fmt.Sprintf(":%d", d.Line)
			if d.Column > 0 {
				loc += fmt.Sprintf(":%d", d.Column)
			}
		}
		if loc == "" {
			loc = "<build>"
		}
		fmt.Fprintf(stdout, "  [%s] %s %s\n", strings.ToUpper(d.Severity), loc, d.Message)
		if d.RoutineName != "" || d.BlockLabel != "" {
			fmt.Fprintf(stdout, "      子程序：%s  积木：%s\n", d.RoutineName, d.BlockLabel)
		}
	}
	for _, art := range report.Firmware {
		fmt.Fprintf(stdout, "固件：%s（%s，%d 字节）\n", art.Path, art.Kind, art.Bytes)
	}
	if report.OutputDir != "" && len(report.Firmware) > 0 {
		fmt.Fprintf(stdout, "固件目录：%s\n", report.OutputDir)
	}
	if report.Size != nil && report.Size.HasUsage() {
		fmt.Fprintln(stdout, FormatFirmwareSizeReport(report.Size))
	}
	if parsed.set["verbose"] || (!report.OK && len(report.Diagnostics) == 0) {
		if strings.TrimSpace(report.Output) != "" {
			fmt.Fprintln(stdout, "编译输出：")
			fmt.Fprintln(stdout, report.Output)
		}
	}
	if report.OK {
		return 0
	}
	return 1
}

type cliImportReport struct {
	Path     string            `json:"path"`
	Mode     string            `json:"mode,omitempty"`
	Chip     string            `json:"chip"`
	Kept     int               `json:"filesKept"`
	Funcs    int               `json:"functions"`
	Routines int               `json:"routines"`
	Blocks   int               `json:"blocks"`
	Modules  []string          `json:"modules,omitempty"`
	Notes    []string          `json:"notes,omitempty"`
	Summary  cliProjectSummary `json:"project"`
}

func cliRunImport(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"out": {name: "out", value: true}, "o": {name: "out", value: true}, "output": {name: "out", value: true},
		"name": {name: "name", value: true}, "n": {name: "name", value: true},
		"force": {name: "force"}, "f": {name: "force"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu import <文件夹|源码文件> [-o 输出.tilemcu]")
	}
	if cliMaybeHelp(parsed, "import", stdout) {
		return 0
	}
	if len(parsed.positionals) != 1 {
		return cliUsageError(stderr, "需要指定一个工程文件夹或源码文件", "tilemcu import <文件夹|源码文件> [-o 输出.tilemcu]")
	}
	input := parsed.positionals[0]
	st, err := os.Stat(input)
	if err != nil {
		fmt.Fprintln(stderr, "错误：无法读取输入路径："+err.Error())
		return 1
	}
	var p *Project
	var report *ImportReport
	if st.IsDir() {
		p, report, err = ImportProjectFromFolder(input)
	} else if isTileProjectFile(input) || strings.HasSuffix(strings.ToLower(input), ".json") {
		p, err = OpenProjectFile(input)
		if err == nil {
			report = &ImportReport{Mode: "TileMCU 工程文件", Chip: p.Chip, FilesKept: len(p.ImportedFiles) + len(p.ImportedBin)}
		}
	} else if isImportableSourceFile(input) {
		p, report, err = ImportSourceFile(input)
	} else {
		fmt.Fprintln(stderr, "错误：不支持的导入文件类型；请拖入工程文件夹或 .c/.h/.cpp/.ino 等源码文件")
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "错误：导入失败："+err.Error())
		return 1
	}
	if p == nil {
		fmt.Fprintln(stderr, "错误：导入没有生成工程")
		return 1
	}
	p.EnsureSettings()
	if name := strings.TrimSpace(parsed.values["name"]); name != "" {
		p.Name = name
	}
	outPath := strings.TrimSpace(parsed.values["out"])
	if outPath == "" {
		outPath = safeFileName(p.Name) + TileMCUFileExtension
	}
	outPath = EnsureTileMCUExtension(outPath)
	if abs, err := filepath.Abs(outPath); err == nil {
		outPath = abs
	}
	if _, err := os.Stat(outPath); err == nil && !parsed.set["force"] {
		fmt.Fprintf(stderr, "错误：文件已存在：%s（加 --force 可覆盖）\n", outPath)
		return 1
	}
	if _, _, err := SaveProjectFile(outPath, p); err != nil {
		fmt.Fprintln(stderr, "错误：保存工程失败："+err.Error())
		return 1
	}
	summary := cliSummarizeProject(p, outPath)
	mode := ""
	kept, funcs, routines := 0, 0, len(p.Routines)
	modules := []string{}
	notes := []string{}
	if report != nil {
		mode = report.Mode
		kept = report.FilesKept
		funcs = report.Functions
		if report.Routines > 0 {
			routines = report.Routines
		}
		modules = append(modules, report.Modules...)
		notes = append(notes, report.Notes...)
	}
	if parsed.set["json"] {
		out := cliImportReport{
			Path:     outPath,
			Mode:     mode,
			Chip:     p.Chip,
			Kept:     kept,
			Funcs:    funcs,
			Routines: routines,
			Blocks:   summary.Blocks,
			Modules:  modules,
			Notes:    notes,
			Summary:  summary,
		}
		cliWriteJSON(stdout, out)
		return 0
	}
	fmt.Fprintf(stdout, "已导入并保存：%s\n", outPath)
	fmt.Fprintf(stdout, "工程：%s（%s）\n", p.Name, p.Chip)
	if mode != "" {
		fmt.Fprintf(stdout, "导入模式：%s\n", mode)
	}
	fmt.Fprintf(stdout, "保留文件：%d 个，识别函数：%d 个，子程序：%d 个，积木：%d 个\n",
		kept, funcs, routines, summary.Blocks)
	if len(modules) > 0 {
		fmt.Fprintf(stdout, "识别模块：%s\n", strings.Join(modules, "、"))
	}
	for _, note := range notes {
		fmt.Fprintln(stdout, "说明："+note)
	}
	return 0
}

type cliFlashReport struct {
	OK       bool   `json:"ok"`
	Message  string `json:"message"`
	Tool     string `json:"tool,omitempty"`
	ToolID   string `json:"toolId,omitempty"`
	Chip     string `json:"chip,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	Command  string `json:"command,omitempty"`
	Output   string `json:"output,omitempty"`
}

func cliRunFlash(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
		"chip":       {name: "chip", value: true},
		"tool":       {name: "tool", value: true},
		"port":       {name: "port", value: true},
		"baud":       {name: "baud", value: true},
		"firmware":   {name: "firmware", value: true},
		"list-tools": {name: "list-tools"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	if cliMaybeHelp(parsed, "flash", stdout) {
		return 0
	}
	if parsed.set["list-tools"] {
		tools := DetectFlashTools()
		if parsed.set["json"] {
			cliWriteJSON(stdout, tools)
			return 0
		}
		if len(tools) == 0 {
			fmt.Fprintln(stdout, "未检测到烧录工具。支持 STM32CubeProgrammer、ST-LINK Utility、st-flash、OpenOCD、pyOCD、esptool；也可用环境变量 TILEMCU_FLASH_TOOL 指定工具路径。")
			return 0
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\t名称\t路径")
		for _, t := range tools {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", t.ID, t.Name, t.Path)
		}
		_ = tw.Flush()
		return 0
	}
	artArg := strings.TrimSpace(parsed.values["firmware"])
	if artArg == "" && len(parsed.positionals) == 1 {
		artArg = parsed.positionals[0]
	} else if len(parsed.positionals) > 1 || (len(parsed.positionals) == 1 && artArg != "") {
		return cliUsageError(stderr, "需要且只能指定一个固件文件或工程文件", "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	if artArg == "" {
		return cliUsageError(stderr, "缺少固件文件或工程文件", "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片")
	}
	chipName := strings.TrimSpace(parsed.values["chip"])
	var art FirmwareArtifact
	if isTileProjectFile(artArg) {
		p, err := cliLoadProject(artArg)
		if err != nil {
			fmt.Fprintln(stderr, "错误："+err.Error())
			return 1
		}
		if chipName == "" {
			chipName = p.Chip
		}
		base := sanitizeFileBase(p.Name)
		dir := firmwareOutputDir(p)
		for _, ext := range []string{".bin", ".hex", ".elf"} {
			cand := filepath.Join(dir, base+ext)
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				art = FirmwareArtifact{Name: filepath.Base(cand), Path: cand, Kind: strings.TrimPrefix(ext, "."), Bytes: st.Size()}
				break
			}
		}
		if art.Path == "" {
			fmt.Fprintf(stderr, "错误：在 %s 找不到 %s 的已编译固件，请先运行 `tilemcu build %s`\n", dir, p.Name, artArg)
			return 1
		}
	} else {
		st, err := os.Stat(artArg)
		if err != nil {
			fmt.Fprintf(stderr, "错误：无法读取固件文件 %s：%v\n", artArg, err)
			return 1
		}
		if st.IsDir() {
			fmt.Fprintf(stderr, "错误：%s 是文件夹，请指定具体固件文件\n", artArg)
			return 1
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(artArg)), ".")
		art = FirmwareArtifact{Name: filepath.Base(artArg), Path: artArg, Kind: ext, Bytes: st.Size()}
	}
	if chipName == "" {
		fmt.Fprintln(stderr, "错误：请用 --chip 指定目标芯片（例如 --chip STM32F103C8T6）")
		return 2
	}
	req := FlashRequest{
		Artifact: art,
		Chip:     chipName,
		ToolID:   strings.TrimSpace(parsed.values["tool"]),
		Port:     strings.TrimSpace(parsed.values["port"]),
		Baud:     strings.TrimSpace(parsed.values["baud"]),
	}
	res := FlashFirmware(req)
	report := cliFlashReport{
		OK:       res.OK,
		Message:  res.Message,
		Tool:     res.Tool,
		ToolID:   res.ToolID,
		Chip:     chipName,
		Firmware: art.Path,
		Command:  res.Command,
		Output:   res.Output,
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		if report.OK {
			return 0
		}
		return 1
	}
	fmt.Fprintf(stdout, "固件：%s\n芯片：%s\n", art.Path, chipName)
	if report.Tool != "" {
		fmt.Fprintf(stdout, "烧录工具：%s（%s）\n", report.Tool, report.ToolID)
	}
	if report.Command != "" {
		fmt.Fprintf(stdout, "命令：%s\n", report.Command)
	}
	fmt.Fprintf(stdout, "结果：%s\n", report.Message)
	if strings.TrimSpace(report.Output) != "" {
		fmt.Fprintln(stdout, "输出：")
		fmt.Fprintln(stdout, strings.TrimSpace(report.Output))
	}
	if report.OK {
		return 0
	}
	return 1
}

type cliDoctorCompiler struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Family string `json:"family"`
	Path   string `json:"path"`
	BinDir string `json:"binDir,omitempty"`
	UV4    string `json:"uv4,omitempty"`
}

type cliDoctorReport struct {
	Version     string              `json:"version"`
	Revision    string              `json:"revision,omitempty"`
	Go          string              `json:"go"`
	OS          string              `json:"os"`
	Arch        string              `json:"arch"`
	ConfigDir   string              `json:"configDir,omitempty"`
	Compilers   []cliDoctorCompiler `json:"compilers"`
	Make        string              `json:"make,omitempty"`
	FlashTools  []FlashTool         `json:"flashTools"`
	WebDir      string              `json:"webDir,omitempty"`
	WebDirError string              `json:"webDirError,omitempty"`
}

func cliRunDoctor(args []string, stdout, stderr io.Writer) int {
	parsed, err := parseCLIArgs(args, cliWithHelp(map[string]cliFlagSpec{
		"json": {name: "json"}, "j": {name: "json"},
	}))
	if err != nil {
		return cliUsageError(stderr, err.Error(), "tilemcu doctor [--json]")
	}
	if cliMaybeHelp(parsed, "doctor", stdout) {
		return 0
	}
	ver := cliVersionInfo()
	report := cliDoctorReport{
		Version:    ver["version"],
		Revision:   ver["revision"],
		Go:         ver["go"],
		OS:         ver["os"],
		Arch:       ver["arch"],
		ConfigDir:  tileMCUConfigDir(),
		Compilers:  []cliDoctorCompiler{},
		FlashTools: DetectFlashTools(),
	}
	for _, c := range DetectCompilers() {
		if c == nil {
			continue
		}
		report.Compilers = append(report.Compilers, cliDoctorCompiler{
			Key: c.Key, Label: c.Label, Family: c.Family, Path: c.Path, BinDir: c.BinDir, UV4: c.UV4,
		})
	}
	report.Make = findMakeTool()
	if dir, err := resolveWebDir(""); err != nil {
		report.WebDirError = err.Error()
	} else {
		report.WebDir = dir
	}
	if parsed.set["json"] {
		cliWriteJSON(stdout, report)
		return 0
	}
	verLine := report.Version
	if report.Revision != "" {
		verLine += " (" + report.Revision + ")"
	}
	fmt.Fprintf(stdout, "TileMCU 环境检测\n")
	fmt.Fprintf(stdout, "版本：%s  Go：%s  平台：%s/%s\n", verLine, report.Go, report.OS, report.Arch)
	fmt.Fprintf(stdout, "配置目录：%s\n", report.ConfigDir)
	fmt.Fprintln(stdout, "\n编译器：")
	if len(report.Compilers) == 0 {
		fmt.Fprintln(stdout, "  未检测到可用编译器（可设置 TILEMCU_ARM_GCC 等环境变量或把编译器加入 PATH）")
	} else {
		for _, c := range report.Compilers {
			fmt.Fprintf(stdout, "  ✓ %-24s %s\n", c.Key, c.Path)
		}
	}
	fmt.Fprintln(stdout, "\n构建辅助：")
	if report.Make != "" {
		fmt.Fprintf(stdout, "  make: %s\n", report.Make)
	} else {
		fmt.Fprintln(stdout, "  make: 未检测到（固件构建需要 mingw32-make / make）")
	}
	fmt.Fprintln(stdout, "\n烧录工具：")
	if len(report.FlashTools) == 0 {
		fmt.Fprintln(stdout, "  未检测到（支持 STM32CubeProgrammer / ST-LINK / st-flash / OpenOCD / pyOCD / esptool）")
	} else {
		for _, t := range report.FlashTools {
			fmt.Fprintf(stdout, "  ✓ %-12s %s（%s）\n", t.ID, t.Name, t.Path)
		}
	}
	fmt.Fprintln(stdout, "\nWeb / WASM 资源：")
	if report.WebDir != "" {
		fmt.Fprintf(stdout, "  %s\n", report.WebDir)
	} else {
		fmt.Fprintf(stdout, "  未找到：%s\n", report.WebDirError)
	}
	return 0
}
