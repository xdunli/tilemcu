package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"
)

// CommandSpec describes one CLI command for help/usage output and agent
// discovery. The command implementations stay in the application package; the
// CLI package owns the command schema, help rendering and argument parsing.
type CommandSpec struct {
	Name     string
	Aliases  []string
	Usage    string
	Summary  string
	Details  []string
	Examples []string
}

// FlagSpec describes one accepted CLI flag.
type FlagSpec struct {
	Name  string
	Value bool
}

var commandSpecs = []CommandSpec{

	{
		Name: "templates", Aliases: []string{"template", "list", "ls"},
		Usage:   "tilemcu templates [关键词...] [--category 分类] [--chip 芯片] [--full] [--json]",
		Summary: "列出或搜索内置工程模板。",
		Details: []string{
			"--category, -c  按模板分类筛选（基础入门 / 传感器与显示 / 控制与执行 / 通信与无线 / 信号与测量 / 综合项目 / 示例库）",
			"--chip          按芯片型号筛选",
			"--full, -f      同时显示模板描述",
			"--json, -j      输出 JSON，便于脚本处理",
		},
		Examples: []string{
			"tilemcu templates 充电区",
			"tilemcu templates --category 综合项目 --json",
		},
	},
	{
		Name: "blocks", Aliases: nil,
		Usage:   "tilemcu blocks [关键词...] [--category 分类] [--component 组件] [--module 型号] [--iface 接口] [--all] [--json]",
		Summary: "获取积木目录：类型、分类、说明、参数数量、端点数量与卡片信息。",
		Details: []string{
			"默认返回通用积木；加 --all 连同型号专属积木（model.* / part.*）一起搜索",
			"--category, -c  按分类筛选，例如 外设驱动 / 控制流程 / 信号与测量",
			"--component     只看属于指定元器件家族的积木（ID 或名称）",
			"--module        只看属于指定通信模块的积木",
			"--iface         按接口筛选（GPIO / I2C / SPI / UART / PWM / ADC）",
			"--hidden        包含隐藏积木",
			"--limit / --offset  分页",
			"--json, -j      输出完整 JSON（含 inputs / outputs / params / card）",
		},
		Examples: []string{
			"tilemcu blocks oled",
			"tilemcu blocks --category 外设驱动 --all --json",
		},
	},
	{
		Name: "block", Aliases: []string{"get-block"},
		Usage:   "tilemcu block <积木类型> [--chip 芯片] [--component 组件] [--module 型号] [--param k=v ...] [--json]",
		Summary: "读取单个积木的完整定义：参数、默认值、可选项、输入输出端点与卡片/编辑器。",
		Details: []string{
			"--chip          按目标芯片解析引脚、UART/I2C/SPI/TIM/ADC 可选值",
			"--component     预览 component.init 指定元器件后的接口引脚参数",
			"--module        预览 module.init 指定模块后的 SPI/UART 参数",
			"--param, -p     重复传入 key=value，按这些参数值预览有效参数和端点",
			"--json, -j      输出 JSON（适合 agent 解析）",
		},
		Examples: []string{
			"tilemcu block oled.show --chip STM32F103C8T6",
			"tilemcu block component.init --component esp8266 --chip STM32F103C8T6 --json",
		},
	},
	{
		Name: "components", Aliases: nil,
		Usage:   "tilemcu components [关键词...] [--interface 接口] [--group 分组] [--json]",
		Summary: "列出或搜索元器件家族（ID、名称、接口、默认引脚/总线、支持型号）。",
		Details: []string{
			"--interface     按接口筛选（I2C / SPI / UART / GPIO / ADC / PWM）",
			"--group         按分组筛选（传感器 / 执行器 / 显示 / 通信模组 等）",
			"--full, -f      输出完整型号列表与通道示例",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu components esp8266 --json",
			"tilemcu components --group 传感器",
		},
	},
	{
		Name: "component", Aliases: nil,
		Usage:   "tilemcu component <ID或名称> [--chip 芯片] [--json]",
		Summary: "读取单个元器件的接口、默认总线/引脚、全部兼容型号与初始化参数。",
		Details: []string{
			"--chip          按目标芯片解析初始化参数与可用引脚",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu component dht --json",
			"tilemcu component ESP8266 --chip STM32F103C8T6",
		},
	},
	{
		Name: "modules", Aliases: nil,
		Usage:   "tilemcu modules [关键词...] [--category 分类] [--interface 接口] [--json]",
		Summary: "列出或搜索无线通信模块（LoRa / WiFi / NB-IoT / 2.4G / UWB 等）。",
		Details: []string{
			"--category      按模块分类筛选，例如 lora / wifi / nbiot / uwb",
			"--interface     按接口筛选（SPI / UART）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu modules Ra-01",
			"tilemcu modules --category lora --json",
		},
	},
	{
		Name: "module", Aliases: nil,
		Usage:   "tilemcu module <模块名称> [--json]",
		Summary: "读取单个通信模块的参数、接口和专属积木清单。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu module Ra-01 --json",
		},
	},
	{
		Name: "parts", Aliases: nil,
		Usage:   "tilemcu parts [关键词...] [--domain 领域] [--category 分类] [--limit N] [--json]",
		Summary: "列出或搜索 10,000 缺口目录中的芯片/元器件物料（parts 目录）。",
		Details: []string{
			"--domain       按领域过滤：芯片 / 元器件",
			"--category     按一级或二级分类过滤",
			"--limit        最多显示条数（默认 30，0 表示全部）",
			"--json, -j     输出 JSON",
		},
		Examples: []string{
			"tilemcu parts ATSHA204A --json",
			"tilemcu parts --domain 芯片 --category 电源管理 --limit 10 --json",
		},
	},
	{
		Name: "chips", Aliases: nil,
		Usage:   "tilemcu chips [关键词...] [--curated] [--limit 30] [--page N] [--json]",
		Summary: "搜索芯片型号并查看内核、存储与常用外设。",
		Details: []string{
			"默认在全部芯片目录中搜索；无关键词时显示常用/精选芯片",
			"--curated       只列出内置精选芯片",
			"--limit         每页数量（默认 30）",
			"--page          页码（从 0 开始）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu chips STM32F103",
			"tilemcu chips --curated --json",
		},
	},
	{
		Name: "chip", Aliases: nil,
		Usage:   "tilemcu chip <芯片型号> [--json]",
		Summary: "读取芯片详情：引脚列表、UART/I2C/SPI/TIM/ADC 资源与默认引脚。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu chip STM32F103C8T6 --json",
		},
	},
	{
		Name: "cards", Aliases: nil,
		Usage:   "tilemcu cards [--json]",
		Summary: "列出积木卡片和特殊编辑器卡片（参数卡片 / OLED 图片 / 像素画板）。",
		Details: []string{
			"--json, -j      输出 JSON，包含每种卡片对应的积木类型与无头配置方式",
		},
		Examples: []string{
			"tilemcu cards --json",
		},
	},
	{
		Name: "targets", Aliases: nil,
		Usage:   "tilemcu targets [--chip 芯片] [--json]",
		Summary: "列出支持的导出目标；指定芯片时标注该芯片是否可导出到各目标。",
		Details: []string{
			"--chip          评估该芯片在目标平台上的可用性",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu targets --chip STM32F103C8T6 --json",
		},
	},
	{
		Name: "manifest", Aliases: []string{"schema"},
		Usage:   "tilemcu manifest [--chip 芯片] [--out 文件.json]",
		Summary: "输出供外部 agent 使用的机器目录：通用积木、元器件、模块、卡片、导出目标。",
		Details: []string{
			"--chip          按芯片解析全部积木的 Pin / 总线可选值",
			"--all-blocks    额外导出数万条型号专属积木（文件很大，约 200MB，按需使用）",
			"--out, -o       写入 JSON 文件而不是打印到终端",
		},
		Examples: []string{
			"tilemcu manifest --out manifest.json",
		},
	},
	{
		Name: "init", Aliases: nil,
		Usage:   "tilemcu init [输出.tilemcu] [--name 工程名] [--chip 芯片] [--target 平台] [--force] [--json]",
		Summary: "创建一个空的 .tilemcu 工程，供后续无头增删积木、连线和导出。",
		Details: []string{
			"--out, -o       输出工程文件路径（也可用位置参数）",
			"--name, -n      工程名称（默认 output 文件名）",
			"--chip          目标芯片（默认 STM32F103C8T6）",
			"--target, -t    默认导出目标（默认与该芯片工具链一致）",
			"--force, -f     覆盖已有工程（会保留旧版本快照）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu init blink.tilemcu --name blink --chip STM32F103C8T6",
		},
	},
	{
		Name: "inspect", Aliases: []string{"describe"},
		Usage:   "tilemcu inspect <工程.tilemcu> [--json]",
		Summary: "读取工程完整图结构：画布、积木当前参数、参数定义、端点连接状态、连线和校验。",
		Details: []string{
			"--json, -j      输出完整 JSON（推荐 agent 使用）",
		},
		Examples: []string{
			"tilemcu inspect blink.tilemcu --json",
		},
	},
	{
		Name: "endpoints", Aliases: nil,
		Usage:   "tilemcu endpoints <工程.tilemcu> [--block 积木ID] [--free] [--json]",
		Summary: "读取积木有几个端点、分别是什么，以及当前连着谁。",
		Details: []string{
			"--block         只看指定积木的输入/输出端点",
			"--free          只看尚未连接的端点",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu endpoints blink.tilemcu --block b1 --json",
		},
	},
	{
		Name: "edges", Aliases: nil,
		Usage:   "tilemcu edges <工程.tilemcu> [--routine 画布ID] [--json]",
		Summary: "列出工程当前所有连线及其端点。",
		Details: []string{
			"--routine       只查看指定画布（ID 或名称）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu edges blink.tilemcu --json",
		},
	},
	{
		Name: "add-block", Aliases: nil,
		Usage:   "tilemcu add-block <工程.tilemcu> <积木类型> [--param k=v ...] [--label 名称] [--id ID] [--routine 画布] [--x X --y Y] [--json]",
		Summary: "向工程添加一个积木并设置参数，返回积木 ID 与端点。",
		Details: []string{
			"--param, -p     重复传入 key=value；默认值自动填充，非法的参数名/值会报错并列出可选值",
			"--label         自定义显示名称",
			"--id            自定义积木 ID（不能与已有 ID 重复；默认自动生成 b1/b2…）",
			"--routine       目标画布 ID 或名称（默认 main 主程序）",
			"--x / --y       积木画布坐标（默认自动排布）",
			"--json, -j      输出 JSON（含新积木的完整定义与端点）",
		},
		Examples: []string{
			"tilemcu add-block blink.tilemcu oled.init --param interface=I2C --param bus=I2C1 --json",
			"tilemcu add-block blink.tilemcu flow.delay --param ms=500 --json",
		},
	},
	{
		Name: "update-block", Aliases: []string{"set-block"},
		Usage:   "tilemcu update-block <工程.tilemcu> <积木ID> [--param k=v ...] [--unset k ...] [--label 名称] [--x X --y Y] [--rotation N] [--json]",
		Summary: "修改已有积木的参数、名称、位置或旋转，并返回更新后的端点。",
		Details: []string{
			"--param, -p     重复传入 key=value，按积木参数定义校验",
			"--unset         重复传入参数名，恢复为空或默认值",
			"--label         修改显示名称",
			"--x / --y / --rotation  修改画布布局",
			"--routine       积木所在画布（默认自动查找）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu update-block blink.tilemcu b1 --param width=128 --param height=64 --json",
		},
	},
	{
		Name: "remove-block", Aliases: []string{"delete-block"},
		Usage:   "tilemcu remove-block <工程.tilemcu> <积木ID> [--json]",
		Summary: "删除积木及与它相连的所有连线。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu remove-block blink.tilemcu b3",
		},
	},
	{
		Name: "connect", Aliases: nil,
		Usage:   "tilemcu connect <工程.tilemcu> <源积木:源端点> <目标积木:目标端点> [--routine 画布] [--json]",
		Summary: "连接两个积木的端点；目标输入端口已有连线时自动替换，并校验端点是否存在。",
		Details: []string{
			"端点可省略（默认源 out、目标 in），例如 b1:b1:out b2 或 b1 b2:in",
			"--from / --to   也可用选项传 fromBlock:fromPort 与 toBlock:toPort",
			"--routine       画布 ID 或名称（默认 main；跨画布积木请指定）",
			"--json, -j      输出 JSON（含新连线 ID）",
		},
		Examples: []string{
			"tilemcu connect blink.tilemcu b1:out b2:in --json",
			"tilemcu connect blink.tilemcu b2:true b3:in",
		},
	},
	{
		Name: "disconnect", Aliases: nil,
		Usage:   "tilemcu disconnect <工程.tilemcu> [连线ID] [--from 积木:端点 --to 积木:端点] [--json]",
		Summary: "删除指定连线（按连线 ID 或源/目标端点）。",
		Details: []string{
			"--from / --to   按端点定位要删除的连线",
			"--routine       画布 ID 或名称",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu disconnect blink.tilemcu e1 --json",
		},
	},
	{
		Name: "add-routine", Aliases: nil,
		Usage:   "tilemcu add-routine <工程.tilemcu> --name 名称 [--id ID] [--signature 签名] [--json]",
		Summary: "新增子程序画布。",
		Details: []string{
			"--name, -n      子程序显示名称",
			"--id            子程序 ID（默认由名称生成）",
			"--signature     可选 C 函数签名，例如 void blink_twice(void)",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu add-routine blink.tilemcu --name blink_twice --json",
		},
	},
	{
		Name: "remove-routine", Aliases: nil,
		Usage:   "tilemcu remove-routine <工程.tilemcu> <画布ID或名称> [--json]",
		Summary: "删除子程序画布（主程序不可删除）。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu remove-routine blink.tilemcu blink_twice",
		},
	},
	{
		Name: "vars", Aliases: nil,
		Usage:   "tilemcu vars <工程.tilemcu> [--json]",
		Summary: "列出工程变量。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu vars blink.tilemcu --json",
		},
	},
	{
		Name: "add-var", Aliases: nil,
		Usage:   "tilemcu add-var <工程.tilemcu> <变量名> [--type int] [--init 0] [--comment 说明] [--json]",
		Summary: "新增或更新工程变量。",
		Details: []string{
			"--type          变量类型：int / uint32_t / int32_t / float / double / bool",
			"--init          初始值",
			"--comment       注释",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu add-var blink.tilemcu count --type int --init 0",
		},
	},
	{
		Name: "remove-var", Aliases: nil,
		Usage:   "tilemcu remove-var <工程.tilemcu> <变量名> [--json]",
		Summary: "删除工程变量。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu remove-var blink.tilemcu count",
		},
	},
	{
		Name: "set-project", Aliases: nil,
		Usage:   "tilemcu set-project <工程.tilemcu> [--name 名称] [--description 描述] [--chip 芯片] [--target 平台] [--toolchain 工具链] [--json]",
		Summary: "修改工程元信息、目标芯片或导出目标。",
		Details: []string{
			"--name / --description  工程名称与描述",
			"--chip                  切换芯片型号",
			"--target                默认导出目标",
			"--toolchain / --c-standard / --opt-level  构建选项",
			"--json, -j              输出 JSON",
		},
		Examples: []string{
			"tilemcu set-project blink.tilemcu --target cmake --json",
		},
	},
	{
		Name: "layout", Aliases: nil,
		Usage:   "tilemcu layout <工程.tilemcu> [--routine 画布] [--json]",
		Summary: "对工程画布执行自动布局并保存。",
		Details: []string{
			"--routine       画布 ID 或名称；不指定时布局全部画布",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu layout blink.tilemcu --json",
		},
	},
	{
		Name: "compose", Aliases: []string{"from-json", "gen"},
		Usage:   "tilemcu compose <工程规格.json> [输出.tilemcu] [--force] [--strict] [--json]",
		Summary: "从声明式 JSON 一次性生成完整 .tilemcu 工程（适合外部 agent 无头生成）。",
		Details: []string{
			"规格格式：name / description / chip / target / routines[{id,name,signature,blocks[],edges[]}] / variables[]",
			"blocks 元素：{id?, type, label?, params{}, x?, y?}；edges 元素：对象 {from,fromPort,to,toPort}、数组 [from,to,fromPort,toPort]、或字符串 \"a:out->b:in\"",
			"块可用 ID 或同一 blocks 数组中的 0 起始数字下标；flow.loop 的循环体从 body 输出接出，不要再回连 loop.in",
			"--out, -o       输出工程路径（也可用第二个位置参数）",
			"--force, -f     覆盖已有工程（会保留旧版本快照）",
			"--strict        校验有错误时不保存",
			"--json, -j      输出 JSON（含工程图与校验结果）",
		},
		Examples: []string{
			"tilemcu compose app.json app.tilemcu --force --json",
		},
	},
	{
		Name: "apply", Aliases: nil,
		Usage:   "tilemcu apply <工程.tilemcu> <操作.json> [--out 输出.tilemcu] [--strict] [--json]",
		Summary: "批量执行 JSON 操作（add_blocks / update_block / connect / delete_blocks / add_routine / auto_layout 等）并保存。",
		Details: []string{
			"操作 JSON 可为 {\"actions\":[...]} 或直接数组；任一操作失败整批不保存",
			"支持 add_block/add_blocks（可内嵌 edges）/update_block/replace_block_params/set_block_params/delete_blocks/connect/disconnect/add_routine/delete_routine/add_variable/add_variables/delete_variable/delete_variables/set_chip/switch_chip/set_project/update_project/auto_layout/layout/replace_project",
			"--out, -o       输出到新工程文件（原工程不变）",
			"--strict        项目校验有错误时不保存",
			"--json, -j      输出 JSON（含操作结果与校验结果）",
		},
		Examples: []string{
			"tilemcu apply blink.tilemcu actions.json --strict --json",
		},
	},
	{
		Name: "new", Aliases: []string{"create"},
		Usage:   "tilemcu new <模板ID或名称> [输出.tilemcu] [--name 工程名] [--target 平台] [--force] [--json]",
		Summary: "从内置模板创建一份新的 .tilemcu 工程。",
		Details: []string{
			"--out, -o       输出工程文件路径（也可用第二个位置参数指定）",
			"--name, -n      覆盖工程内部名称",
			"--target, -t    设置默认导出目标，例如 keil / cmake / makefile / platformio",
			"--force, -f     输出文件已存在时覆盖（覆盖前会自动保留旧版本快照）",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu new blink BLINK.tilemcu",
			"tilemcu new charging-zone-gas-warning D:\\充电区预警.tilemcu",
		},
	},
	{
		Name: "info", Aliases: []string{"show"},
		Usage:   "tilemcu info <工程.tilemcu> [--json]",
		Summary: "查看工程名称、芯片、目标平台、积木数量与校验摘要。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu info D:\\充电区预警.tilemcu",
		},
	},
	{
		Name: "validate", Aliases: []string{"check"},
		Usage:   "tilemcu validate <工程.tilemcu> [--json]",
		Summary: "校验引脚冲突、目标平台可用性并试生成代码（不写入磁盘）。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu validate BLINK.tilemcu",
		},
	},
	{
		Name: "fix", Aliases: []string{"autofix"},
		Usage:   "tilemcu fix <工程.tilemcu> [--dry-run] [--errors-only] [--out 输出.tilemcu] [--json]",
		Summary: "自动修复可处理的校验问题（引脚冲突、无效调用等），默认写回原工程并保留旧版本快照。",
		Details: []string{
			"--dry-run       只模拟并列出将执行的修复，不保存工程",
			"--errors-only   只处理 error 级问题，跳过 warn / info",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--json, -j      输出 JSON（含修复列表和修复后校验结果）",
		},
		Examples: []string{
			"tilemcu fix BLINK.tilemcu",
			"tilemcu fix BLINK.tilemcu --dry-run --json",
		},
	},
	{
		Name: "remap-pin", Aliases: []string{"move-pin"},
		Usage:   "tilemcu remap-pin <工程.tilemcu> <旧引脚> <新引脚> [--dry-run] [--out 输出.tilemcu] [--force] [--strict] [--json]",
		Summary: "全工程批量迁移引脚：把所有积木中的旧引脚统一替换为新引脚，默认拒绝产生新冲突的迁移。",
		Details: []string{
			"--dry-run       只预览受影响的积木与字段，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--force         目标引脚已有占用时仍然保存（默认会阻止新增冲突）",
			"--strict        迁移后校验有 error 时不保存",
			"--json, -j      输出 JSON（含变更列表与迁移前后错误数）",
		},
		Examples: []string{
			"tilemcu remap-pin BLINK.tilemcu PA0 PA4 --dry-run",
			"tilemcu remap-pin BLINK.tilemcu PA0 PA4 --out migrated.tilemcu",
		},
	},
	{
		Name: "tidy", Aliases: []string{"tidy-project"},
		Usage:   "tilemcu tidy <工程.tilemcu> [--no-pins] [--no-layout] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]",
		Summary: "一键整理工程：补齐初始化/字库、串联断链、迁移冲突引脚并重新布局全部画布。",
		Details: []string{
			"--no-pins       跳过工程体检修复与引脚冲突自动修复",
			"--no-layout     跳过画布自动布局",
			"--dry-run       只预览结果，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        整理后校验仍有 error 时不保存",
			"--json, -j      输出 JSON（含修复的引脚与已整理画布）",
		},
		Examples: []string{
			"tilemcu tidy BLINK.tilemcu --dry-run",
			"tilemcu tidy BLINK.tilemcu --out tidy.tilemcu",
		},
	},
	{
		Name: "diff", Aliases: []string{"compare"},
		Usage:   "tilemcu diff <工程A.tilemcu> <工程B.tilemcu> [--exit-code] [--json]",
		Summary: "比较两个工程的结构差异（设置、子程序、积木参数、连线、变量），忽略画布坐标。",
		Details: []string{
			"--exit-code     有差异时返回退出码 1（适合 CI / 脚本）",
			"--json, -j      输出结构化 JSON 差异",
		},
		Examples: []string{
			"tilemcu diff old.tilemcu new.tilemcu",
			"tilemcu diff old.tilemcu new.tilemcu --exit-code --json",
		},
	},
	{
		Name: "pinout", Aliases: []string{"wiring", "pinmap"},
		Usage:   "tilemcu pinout <工程.tilemcu> [--format md|csv|json] [-o 输出文件]",
		Summary: "按工程引脚占用生成接线清单（Markdown / CSV / JSON），可直接用于接线与文档。",
		Details: []string{
			"--format, -f    输出格式：md（默认）/ csv / json",
			"--out, -o       写入文件（按扩展名自动识别 .csv / .json）；不指定则输出到标准输出",
			"--json, -j      等价于 --format json",
			"--csv           等价于 --format csv",
		},
		Examples: []string{
			"tilemcu pinout 水质监测盒.tilemcu",
			"tilemcu pinout 水质监测盒.tilemcu -o 接线清单.md",
			"tilemcu pinout 水质监测盒.tilemcu --format csv -o 接线清单.csv",
		},
	},
	{
		Name: "code", Aliases: []string{"preview-code"},
		Usage:   "tilemcu code <工程.tilemcu> [--file 文件] [--list] [--all] [--json]",
		Summary: "直接查看工程生成的代码，不写磁盘：默认输出主程序，可按文件名提取或列出全部生成文件。",
		Details: []string{
			"--file, -f      只输出指定生成文件（支持完整相对路径、路径后缀或文件名）",
			"--list, -l      列出全部生成文件及行数/字节数",
			"--all, -a       输出全部生成文件（文本模式带 ===== 路径 ===== 分隔）",
			"--json, -j      输出 JSON（包含选中文件内容与文件清单）",
		},
		Examples: []string{
			"tilemcu code BLINK.tilemcu",
			"tilemcu code BLINK.tilemcu --list",
			"tilemcu code BLINK.tilemcu --file blocks.c",
			"tilemcu code BLINK.tilemcu --all --json",
		},
	},
	{
		Name: "search", Aliases: []string{"find"},
		Usage:   "tilemcu search <工程.tilemcu> <关键词...> [--case] [--no-routines] [--no-blocks] [--no-code] [--no-sources] [--limit N] [--json]",
		Summary: "在子程序（名称/函数名/C 签名/来源）、积木标题与参数、业务代码、源码文件名和源码内容中搜索文本，并输出可定位的位置。",
		Details: []string{
			"--case, -c       区分大小写（默认忽略大小写）",
			"--no-routines    不搜索子程序名称、C 函数名、签名和来源",
			"--no-blocks      不搜索积木标题与积木参数",
			"--no-code        不搜索业务代码",
			"--no-sources     不搜索源码文件名与源码内容",
			"--limit N        最多输出 N 条结果",
			"--json, -j       输出结构化 JSON",
		},
		Examples: []string{
			"tilemcu search BLINK.tilemcu oled",
			"tilemcu search BLINK.tilemcu \"GPIO\" --limit 20 --json",
		},
	},
	{
		Name: "replace", Aliases: nil,
		Usage:   "tilemcu replace <工程.tilemcu> <查找文本> <替换文本> [--routines|--blocks|--code|--sources] [--case] [--dry-run] [--out 输出.tilemcu] [--json]",
		Summary: "批量替换子程序名称、积木参数、积木标题、业务代码和源码中的文本；可用 --dry-run 先预览影响范围。",
		Details: []string{
			"--routines / --blocks / --code / --sources  只替换指定范围（可组合；都不写时默认全部）",
			"--case, -c      区分大小写",
			"--dry-run       只统计替换数量，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        替换后校验有 error 时不保存",
			"--json, -j      输出替换统计与校验结果 JSON",
		},
		Examples: []string{
			"tilemcu replace BLINK.tilemcu \"旧文本\" \"新文本\" --dry-run",
			"tilemcu replace BLINK.tilemcu \"PA0\" \"PA1\" --blocks --out fixed.tilemcu",
		},
	},
	{
		Name: "rename-var", Aliases: []string{"rename-variable"},
		Usage:   "tilemcu rename-var <工程.tilemcu> <旧变量名> <新变量名> [--sources] [--out 输出.tilemcu] [--dry-run] [--json]",
		Summary: "重命名工程变量并同步替换变量初值、积木参数、业务代码和附加源码中的标识符引用（不会误改包含相同子串的更长名称）。",
		Details: []string{
			"--sources       同时修改导入源码文件（ImportedFiles）中的同名标识符（附加源码始终同步更新）",
			"--dry-run       只统计影响范围，不保存工程",
			"--out, -o       保存到新工程文件（原工程不变）",
			"--strict        重命名后校验有 error 时不保存",
			"--json, -j      输出重命名统计与校验结果 JSON",
		},
		Examples: []string{
			"tilemcu rename-var BLINK.tilemcu temp_c temperature --dry-run",
			"tilemcu rename-var BLINK.tilemcu temp_c temperature --out renamed.tilemcu",
		},
	},
	{
		Name: "audit", Aliases: []string{"health"},
		Usage:   "tilemcu audit <工程.tilemcu> [--fix] [--dry-run] [--out 输出.tilemcu] [--strict] [--json]",
		Summary: "工程体检：校验错误之外，还检查 OLED 初始化/字库/顺序、组件/模组初始化、断开的执行链，并可一键安全修复。",
		Details: []string{
			"--fix, -f       自动补齐缺失初始化/字库块、调整 OLED 顺序、连接断链并修复引脚冲突",
			"--dry-run       与 --fix 配合，只模拟修复并展示剩余问题，不保存工程",
			"--out, -o       修复后保存到新工程文件（原工程不变）",
			"--strict        修复后校验仍有 error 时不保存",
			"--json, -j      输出结构化体检报告",
		},
		Examples: []string{
			"tilemcu audit BLINK.tilemcu",
			"tilemcu audit BLINK.tilemcu --fix --json",
			"tilemcu audit OLED.tilemcu --fix --out OLED_fixed.tilemcu",
		},
	},
	{
		Name: "review", Aliases: []string{"hardware-review"},
		Usage:   "tilemcu review <工程.tilemcu> [--fix] [--out 输出.tilemcu] [--strict] [--json]",
		Summary: "AI 硬件安全审查：跨芯片引脚约束/外设复用、5V 电平与 ADC 裕量、I2C 地址与 SPI 片选冲突、功率驱动及供电预算扫描，可自动修复安全项并复验。",
		Details: []string{
			"--fix, -f       自动修复冲突引脚、系统/JTAG/ESP32 绑定等安全可迁移项，并在修改后二次复核",
			"--out, -o       修复后保存到新工程文件（原工程不变）",
			"--strict        修复后校验仍有 error 时不保存",
			"--json, -j      输出结构化审查报告 JSON",
		},
		Examples: []string{
			"tilemcu review BLINK.tilemcu",
			"tilemcu review sensor.tilemcu --fix --out sensor_safe.tilemcu",
			"tilemcu review board.tilemcu --json",
		},
	},
	{
		Name: "eco", Aliases: []string{"hardware-eco"},
		Usage:   "tilemcu eco <工程.tilemcu> --to <目标芯片> [--apply] [--out 输出.tilemcu] [--strict] [--json]",
		Summary: "AI 辅助工程改版：换型预检（目标芯片/引脚重映射/外设实例映射/资源差异/前后校验与安全评分），可应用改版并生成完整 ECO 变更记录。",
		Details: []string{
			"--to, -t        目标芯片型号（如 ESP32 / STM32F030F4P6）",
			"--apply         应用可迁移的改版方案并保存（预检不通过时拒绝写入）",
			"--out, -o       改版后保存到新工程文件（原工程不变）",
			"--strict        改版后校验仍有 error 时不保存",
			"--json, -j      输出结构化 ECO 预检 JSON",
		},
		Examples: []string{
			"tilemcu eco BLINK.tilemcu --to ESP32",
			"tilemcu eco BLINK.tilemcu --to STM32F030F4P6 --apply --out BLINK_f030.tilemcu",
		},
	},
	{
		Name: "export", Aliases: nil,
		Usage:   "tilemcu export <工程.tilemcu> [输出目录或.zip] [--target 平台] [--zip] [--json]",
		Summary: "按目标 IDE 导出完整工程，支持 Keil / CMake / Makefile 等全部导出目标。",
		Details: []string{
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
		Examples: []string{
			"tilemcu export BLINK.tilemcu D:\\out --target keil",
			"tilemcu export BLINK.tilemcu D:\\out.zip --target cmake",
			"tilemcu export --list-targets",
		},
	},
	{
		Name: "build", Aliases: []string{"compile"},
		Usage:   "tilemcu build <工程.tilemcu> [--syntax-only] [--compiler 工具链] [--verbose] [--json]",
		Summary: "在临时构建沙箱中编译工程并输出可烧录固件（不污染导出目录和源码）。",
		Details: []string{
			"--syntax-only   仅做语法检查，不生成固件",
			"--compiler, -c  指定工具链：auto / arm-none-eabi-gcc / riscv64-unknown-elf-gcc / c51 / gcc / armclang",
			"--verbose, -v   显示编译命令和完整编译器输出",
			"--json, -j      输出 JSON（含诊断信息和固件路径）",
		},
		Examples: []string{
			"tilemcu build BLINK.tilemcu",
			"tilemcu build BLINK.tilemcu --syntax-only",
		},
	},
	{
		Name: "run", Aliases: []string{"flash-run"},
		Usage:   "tilemcu run <工程.tilemcu> [--no-flash] [--syntax-only] [--tool 工具] [--port 串口] [--baud 波特率] [--monitor] [--json]",
		Summary: "一条命令完成 校验 → 构建固件 → 烧录，可选烧录后直接打开串口监视器。",
		Details: []string{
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
		Examples: []string{
			"tilemcu run BLINK.tilemcu",
			"tilemcu run BLINK.tilemcu --tool stlink",
			"tilemcu run BLINK.tilemcu --port COM3 --monitor --monitor-baud 115200",
		},
	},
	{
		Name: "watch", Aliases: nil,
		Usage:   "tilemcu watch <工程.tilemcu> [--flash] [--syntax-only] [--interval 300ms] [--debounce 300ms] [--duration 10m] [--json]",
		Summary: "监听工程文件，保存后自动校验并编译（加 --flash 连烧录一起自动执行）。",
		Details: []string{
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
		Examples: []string{
			"tilemcu watch BLINK.tilemcu",
			"tilemcu watch BLINK.tilemcu --flash --port COM3",
			"tilemcu watch BLINK.tilemcu --syntax-only --json",
		},
	},
	{
		Name: "import", Aliases: nil,
		Usage:   "tilemcu import <文件夹|源码文件|EDA原理图文件> [-o 输出.tilemcu] [--name 工程名] [--force] [--json]",
		Summary: "自动导入 Keil / C / 嘉立创EDA / KiCad 工程文件夹、单个源码或 EDA 原理图文件，保存为可编辑的 .tilemcu 工程。",
		Details: []string{
			"文件夹同时兼容 Keil/C 工程与嘉立创EDA .eprj3 / 标准版 JSON / KiCad .kicad_sch，自动识别并生成初始化积木",
			"也可以直接传入单个 .eprj3 / .kicad_sch / 嘉立创EDA 标准版 .json 原理图文件",
			"--out, -o       输出工程路径（自动创建父目录），默认在当前目录以工程名保存",
			"--name, -n      覆盖导入后的工程名称",
			"--force, -f     输出文件已存在时覆盖",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu import D:\\MyKeilProject -o MyKeilProject.tilemcu",
			"tilemcu import D:\\MyEDAProject -o MyEDAProject.tilemcu --json",
			"tilemcu import D:\\KiCadProject\\demo.kicad_sch -o out\\KiCadProject.tilemcu",
			"tilemcu import D:\\demo\\main.c --json",
		},
	},
	{
		Name: "eda", Aliases: []string{"jlc"},
		Usage:   "tilemcu eda analyze <EDA工程文件夹> [--target 目标芯片] [--out 报告.md] [--json]",
		Summary: "离线分析嘉立创EDA .eprj3 / 标准版 JSON / KiCad .kicad_sch 工程：汇总引脚复用、时钟树、DMA/中断、RTOS 任务，并生成跨平台换型迁移补丁、冲突报告与回归清单（不调用外部 EDA 命令行工具）。",
		Details: []string{
			"自动识别工程格式：嘉立创EDA专业版 .eprj3、标准版 JSON 原理图与 KiCad 6/7/8/9 .kicad_sch",
			"--target, --chip 目标芯片型号，例如 GD32F103C8T6 或 CH32V303CBT6；省略时按源主控生成基线报告",
			"--out, -o        把报告写入文件（默认输出 Markdown；配合 --json 输出 JSON）",
			"--json, -j       输出 JSON（含 plan、migration 与 Markdown 报告）",
			"内置档案：STM32F103C8T6、GD32F103C8T6、CH32V303CBT6、STM32F407VET6；未知目标会标记为 blocked",
		},
		Examples: []string{
			"tilemcu eda analyze D:\\MyEDAProject --out MyEDAProject-硬件资源与迁移报告.md",
			"tilemcu eda analyze D:\\KiCadProject --target GD32F103C8T6 --json",
			"tilemcu jlc analyze D:\\MyEDAProject --target CH32V303CBT6（jlc 为兼容别名）",
		},
	},
	{
		Name: "flash", Aliases: nil,
		Usage:   "tilemcu flash <固件文件|工程.tilemcu> --chip 芯片 [--tool 工具] [--port 串口] [--baud 波特率] [--json]",
		Summary: "调用本机烧录工具将固件写入开发板；传入工程时自动查找最近一次构建的固件。",
		Details: []string{
			"--chip          目标芯片型号（例如 STM32F103C8T6）；传入 .tilemcu 时可省略",
			"--tool          烧录工具 ID：stm32cube / stlink / stflash / openocd / pyocd / esptool",
			"--port          串口（esptool 等需要，例如 COM3）",
			"--baud          串口波特率（默认 460800）",
			"--list-tools    列出本机检测到的烧录工具",
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu flash --list-tools",
			"tilemcu flash BLINK.tilemcu",
			"tilemcu flash D:\\firmware\\blink.bin --chip STM32F103C8T6 --tool esptool --port COM3",
		},
	},
	{
		Name: "monitor", Aliases: []string{"serial"},
		Usage:   "tilemcu monitor [串口] [--baud 115200] [--encoding auto|gbk|utf-8] [--duration 10s] [--send 文本] [--output 日志.txt] [--json]",
		Summary: "命令行串口监视器：自动兼容 UTF-8/GBK 中文日志，支持发送指令、写日志、定时退出和列出串口。",
		Details: []string{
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
		Examples: []string{
			"tilemcu monitor --list",
			"tilemcu monitor COM3 --baud 115200 --duration 10s",
			"tilemcu monitor COM3 --send AT+GMR --send AT+CIFSR --timestamp --output uart.log",
		},
	},
	{
		Name: "size", Aliases: []string{"firmware-size"},
		Usage:   "tilemcu size [<工程.tilemcu>] [--elf 固件.elf] [--json]",
		Summary: "分析固件 ELF 的 Flash / RAM 占用，并与芯片容量对比给出百分比和剩余空间。",
		Details: []string{
			"不带 --elf 时自动读取该工程最近一次编译的固件 ELF",
			"--elf <文件>     指定要分析的 .elf / .axf / .bin 文件（.bin 仅估算 Flash）",
			"--json, -j       输出 JSON（含分段明细、百分比、容量告警）",
		},
		Examples: []string{
			"tilemcu size .\\BLINK.tilemcu",
			"tilemcu size .\\BLINK.tilemcu --json",
			"tilemcu size --elf .\\firmware\\BLINK.elf",
		},
	},
	{
		Name: "doctor", Aliases: []string{"env"},
		Usage:   "tilemcu doctor [--json]",
		Summary: "检测本机编译器、make、烧录工具、Web 资源与配置目录。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
		Examples: []string{
			"tilemcu doctor",
		},
	},
	{
		Name: "device-coverage", Aliases: nil,
		Usage:   "tilemcu device-coverage [--out docs] [--json]",
		Summary: "生成外部器件数据库覆盖率看板（HTML + JSON），区分 verified/ported/selection_only/unsupported。",
		Details: []string{
			"--out <目录>     看板输出目录（默认 docs）",
			"--json           在 stdout 输出 JSON 摘要",
		},
		Examples: []string{
			"tilemcu device-coverage",
			"tilemcu device-coverage --out docs --json",
		},
	},
	{
		Name: "device-import", Aliases: nil,
		Usage:   "tilemcu device-import --type cmsis-pdsc|arduino-boards|lcsc-csv --file <文件> [--out assets/device_db.json] [--json]",
		Summary: "导入 CMSIS-Pack / Arduino boards.txt / 立创EDA BOM 到版本化外部器件数据库（导入项默认 selection_only）。",
		Details: []string{
			"--type <格式>    cmsis-pdsc / arduino-boards / lcsc-csv",
			"--file <文件>    输入文件",
			"--out <文件>     合并写入现有 device_db.json；不指定则仅预览",
			"--vendor <厂商>  Arduino/LCSC 未带厂商时覆盖",
			"--json           输出 JSON",
		},
		Examples: []string{
			"tilemcu device-import --type cmsis-pdsc --file Vendor.pdsc --out assets/device_db.json",
			"tilemcu device-import --type arduino-boards --file boards.txt --out assets/device_db.json",
		},
	},
	{
		Name: "serve", Aliases: []string{"web"},
		Usage:   "tilemcu serve [--port 8080] [--host 127.0.0.1] [--web-dir web] [--no-open]",
		Summary: "启动浏览器 / WASM 版本地服务（与 --headless 相同）。",
		Details: []string{
			"默认监听 8080；端口占用时自动尝试 8081、8082…",
			"--port / --host / --web-dir / --no-open / --open / --help 均由无头服务解析",
		},
		Examples: []string{
			"tilemcu serve --port 8080 --no-open",
		},
	},
	{
		Name: "version", Aliases: []string{"--version", "-version"},
		Usage:   "tilemcu version [--json]",
		Summary: "显示 TileMCU 版本与运行环境。",
		Details: []string{
			"--json, -j      输出 JSON",
		},
	},
	{
		Name: "batch", Aliases: []string{"bulk"},
		Usage:   "tilemcu batch <validate|fix|export|build> [目录或工程...] [--jobs N] [--fail-fast] [--out 目录] [--json]",
		Summary: "批量校验、一键修复、导出或编译整个目录中的全部 .tilemcu 工程。",
		Details: []string{
			"动作：validate 校验 / fix 自动修复 / export 导出工程 / build 编译固件",
			"目录会递归扫描（跳过 .git、node_modules 等目录）；不传路径时默认扫描当前目录",
			"多个路径可用空格或通配符传入；结果按工程路径稳定排序",
			"--jobs, -J       并发任务数（validate/fix/export 默认 4，build 默认 2，均不超过 CPU 核数）",
			"--fail-fast      遇到第一个失败后不再派发剩余工程（退出码仍为 1）",
			"--out, -o        输出根目录：export 必填；fix 指定时把修复后的工程复制到该目录，不覆盖原工程",
			"export 还支持 --target / --zip / --no-reports / --no-pin-txt / --no-pin-pdf / --with-devicetree / --with-wasm / --with-rtthread",
			"fix 还支持 --dry-run / --errors-only",
			"build 还支持 --syntax-only / --compiler / --verbose",
			"--json, -j       输出结构化 JSON（含每个工程的路径、状态、错误/警告、输出位置与耗时）",
		},
		Examples: []string{
			"tilemcu batch validate D:\\examples",
			"tilemcu batch validate . --jobs 8 --json",
			"tilemcu batch export D:\\examples --out D:\\exports --target keil",
			"tilemcu batch build D:\\examples --syntax-only --jobs 4",
		},
	},
}

// Commands returns all registered command specs in help order.
func Commands() []CommandSpec { return commandSpecs }

// RegisterCommand appends a command spec (used by extensions).
func RegisterCommand(spec CommandSpec) { commandSpecs = append(commandSpecs, spec) }

// FindCommand looks up a command by name or alias.
func FindCommand(name string) *CommandSpec {
	low := strings.ToLower(strings.TrimSpace(name))
	for i := range commandSpecs {
		spec := &commandSpecs[i]
		if low == spec.Name {
			return spec
		}
		for _, alias := range spec.Aliases {
			if low == alias {
				return spec
			}
		}
	}
	return nil
}

// RootHelpText renders top-level `tilemcu help` output.
func RootHelpText() string {
	var b strings.Builder
	b.WriteString("TileMCU 命令行工具\n\n")
	b.WriteString("用法：\n")
	b.WriteString("  tilemcu <命令> [选项]\n")
	b.WriteString("  tilemcu <工程.tilemcu>        在图形界面中打开工程\n")
	b.WriteString("  tilemcu                       启动图形界面\n\n")
	b.WriteString("命令：\n")
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	for _, spec := range commandSpecs {
		fmt.Fprintf(tw, "  %s\t%s\n", spec.Name, spec.Summary)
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

// CommandHelpText renders help for one command.
func CommandHelpText(spec *CommandSpec) string {
	var b strings.Builder
	fmt.Fprintf(&b, "用法：%s\n\n%s\n", spec.Usage, spec.Summary)
	if len(spec.Details) > 0 {
		b.WriteString("\n选项与说明：\n")
		for _, line := range spec.Details {
			b.WriteString("  " + line + "\n")
		}
	}
	if len(spec.Examples) > 0 {
		b.WriteString("\n示例：\n")
		for _, line := range spec.Examples {
			b.WriteString("  " + line + "\n")
		}
	}
	return b.String()
}
