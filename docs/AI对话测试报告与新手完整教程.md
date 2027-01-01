# TileMCU AI 对话 / 版图测试报告 · 新手完整教程

- 版本：TileMCU v1.3.0
- 测试日期：2026-12-23
- 测试环境：Windows 10/11（本机）；Go 1.x；Node.js（无头 Edge CDP 浏览器实测）；主机 GCC（模板编译测试）；网页版 `D:\tilemcu\web`；桌面版 `D:\tilemcu\tilemcu.exe`
- 配套材料：`evidence/` 目录下为真实运行截图、浏览器真实使用记录 JSON 与导出的 Markdown 报告；`附件4填写与上线记录指南.md` 说明如何把这些证据填进《附件4_交付物登记提交表》。

---

## 一、本次问题根因与修复结论

### 1. 为什么之前点击 AI 卡片只回“好的。”

真实复现（当前模型 `Xing4.1-Preview`）发现：模型在用户点击卡片后，有时直接返回纯文本 `好的。`，既不是 JSON，也没有下一张 card 或 proposal。旧逻辑只有在“JSON 解析失败”时才重试；解析成功但没有 card/action 的裸确认文本被当成正常回复直接显示，于是页面就只剩一句“好的。”，看起来像“啥也不显示”。

**不是卡片存储格式从 JSON 变成 XML 导致的。** 当前提示词和解析链路都是 JSON-first：系统提示明确要求返回单个合法 JSON 对象，卡片、选项、proposal 全部用 JSON 字段保存和解析；XML / `<tool_call>` 只是历史兼容与异常恢复分支，不是主路径。真正的根因是：

1. 模型输出不稳定，偶发违反 JSON 约束返回裸文本或裸确认；
2. 旧重试逻辑没有把“纯确认 / 死路回复”当成需要重试的情况；
3. 重试仍失败时没有本地确定性兜底，导致流程停在“好的。”；
4. 网页版（wasm）在点击确认重建工程时，曾同步触发完整 SDK 下载（`parseAILayout → GenerateProjectForTarget → browserFetchSDKPack → awaitBrowserPromise`），在主事件回调里阻塞 JS 事件循环，Go runtime 报 `all goroutines are asleep - deadlock!` 直接退出——这就是“点击重建工程闪退”的真实原因。

### 2. 已落地的修复

| 文件 | 修复内容 |
|---|---|
| `ai_chat_recover.go` | 新增裸确认识别（“好的/收到/明白/了解/可以/ok”等）；`aiChatNeedsJSONRetry` 在 JSON 解析成功后也检查是否无 card/proposal/action 的裸确认；重试循环最多 2 次，纠正提示明确要求“点击：”后必须推进下一张 card 或 proposal，禁止只回“好的”。 |
| `ai_chat_fallback.go`（新增） | `aiChatCompletionIsDeadEnd` 识别死路；`aiChatPickFallbackTemplate` 按关键词匹配真实模板（防火/烟雾→fire-alarm、温湿度/DHT→dht11-oled、超声波→ultrasonic-oled、舵机→servo-sweep、继电器→relay-timer、MPU6050→imu-monitor、ESP8266/WiFi/AT→esp8266-at-wifi、PWM/呼吸灯→pwm-breathing、土壤/灌溉→smart-irrigation、多实例→multi-sensor-spi、LoRa→lora-cad-wakeup、OLED/显示→oled-counter 等）；命中后直接生成 `replace_project` 提案并展示确认卡；无匹配时给出“选择要生成的预设工程”卡片（`__template__:<id>`）。 |
| `ai_chat_llm.go` | 系统提示补充“点击：”语义与 JSON-first / 禁止 `<tool_call>`；`AIChatApplyCompletion` 入口检测死路并调用本地兜底；`aiChatHandleSpecialChoice` 新增 `__template__:` 分支；确认替换后写入真实使用记录。 |
| `app.go` | AI 发送/点击卡片时写入使用记录；`aiChatChooseInner` 忙检查提前，避免重复追加用户消息。 |
| `ai.go` | **浏览器 wasm 关键修复**：`parseAILayout` 在浏览器运行时改用 `GenerateProjectForTargetPreview`（不阻塞下载 SDK 包），彻底消除点击“确认替换/重建工程”时 wasm 死锁闪退。 |
| `templates.go` | 预设模板从 12 个扩充到 **22 个**，新增 10 个真实可编译模板（详见下文）。 |
| `usage_log.go` / `usage_ui.go`（新增） | 本机持久化真实使用记录（启动、应用模板、AI 对话、点击卡片、AI 确认替换、导入、导出、编译）；顶部新增“使用记录”入口，可查看统计、复制报告、导出 `TileMCU-使用记录.md`。 |
| `ai_chat_flow_test.go` / `usage_log_test.go`（新增） | 覆盖裸确认重试、点击卡片死路兜底、JSON-first 解析、`__template__` 特殊选项、使用记录与报告导出。 |

### 3. 预设模板库（共 22 个，全部通过主机 GCC 编译测试）

原有 12 个：空白、LED 闪烁、UART 串口输出、I2C 读取传感器、SPI 字节收发、ADC 周期采样、LoRa Ra-01 点对点、LoRa CAD 低功耗唤醒、UWB BU03 测距、多 LoRa 轮询、协作式时间片、多传感器共享 SPI。

新增 10 个：

| 模板 ID | 名称 | 说明 |
|---|---|---|
| `fire-alarm` | 智能防火报警系统（烟雾 + 温度 + OLED + 蜂鸣器） | MQ-2 烟雾 + DHT11 温湿度 + SSD1306 OLED 实时显示 + 有源蜂鸣器越限报警，16 个积木 |
| `dht11-oled` | DHT11 温湿度 OLED 显示 | DHT11 单总线读取温度/湿度，OLED 分行显示 |
| `oled-counter` | OLED 计数器显示 | 变量计数器每秒刷新 OLED 动态数字 |
| `ultrasonic-oled` | HC-SR04 超声波测距 OLED 显示 | HC-SR04 测距并显示厘米距离 |
| `servo-sweep` | SG90 舵机往返扫描 | SG90 接 PA6（TIM3），0~180° 每步 10° 循环 |
| `relay-timer` | 继电器定时开关（2 秒通断） | PB0 继电器 2 秒吸合/断开循环 |
| `pwm-breathing` | PWM 呼吸灯调光 | PWM LED 占空比 0→100% 循环 |
| `imu-monitor` | MPU6050 姿态监测 OLED 显示 | I2C1 0x68 读取 Pitch/Roll 并在 OLED 显示 |
| `smart-irrigation` | 智能土壤湿度灌溉 | FC-28 土壤湿度 + 继电器水泵 + OLED，低于 35% 自动打开 |
| `esp8266-at-wifi` | ESP8266 AT 联网与 TCP 上报 | USART2 连接 ESP-01S，AT→WiFi→TCP→循环发送心跳（9 个积木） |

---

## 二、自动化测试报告

执行命令：

```powershell
Set-Location D:\tilemcu
$env:Path="$env:LOCALAPPDATA\Programs\go\bin;$env:Path"
go vet .
go test -count=1 -timeout 600s .
```

执行结果（2026-12-23）：

- `go vet .`：通过，无告警。
- `go test -count=1 -timeout 600s .`：**通过**（最终全量回归输出 `ok tilemcu 168.703s`）；全仓共 177 个测试函数。
- `TestTemplatesGenerateAndCompile`（单独重跑）：**通过**，22 个模板全部生成工程并由主机 GCC 编译成功，耗时 24.6s。

关键新增/相关测试用例：

| 测试用例 | 输入 / 场景 | 预期结果 | 实际结果 |
|---|---|---|---|
| `TestAIChatBareAckRetriesAndRecoversJSON` | 模型第 1 次返回纯文本“好的。”，第 2 次返回合法 JSON 卡片 | 自动触发 JSON 重试，最终返回卡片而非“好的。” | 通过；调用次数 ≥2，最终 card 含 2 个选项 |
| `TestAIChatCardClickDeadEndFallsBackToFireAlarmProposal` | 首轮“基于stm32智能防火报警设计”返回选项卡；点击“烟雾 + 温度 + OLED 显示”后模型持续返回“好的。” | 不返回裸确认；生成 fire-alarm 待确认提案与确认卡；确认后工程含 OLED/MQ-2/蜂鸣器积木 | 通过；确认后 `ProjectChanged=true`，主画布 ≥6 个积木并含预期三类块 |
| `TestAIChatJSONFirstCardParseAndTemplateChoice` | 带 ```json 围栏的卡片 JSON；点击 `__template__:blink` | 正确解析 2 个选项；特殊选项直接创建待确认提案与确认卡 | 通过 |
| `TestAIChatPreventsBareAckAfterXMLToolCallIsDeadEnd` | 用户发出“做一个智能防火报警系统”后模型只回“好的。” | 不显示“好的。”，直接兜底为防火报警提案 | 通过 |
| `TestTemplatesGenerateAndCompile` | 遍历 `ListProjectTemplates()` 全部模板 | 22 个模板无未知块/非法参数，生成后用 gcc 全部编译成功 | 通过 |
| `TestUsageLogRecordsRealEventsAndExportsReport` | 记录启动×2、模板、AI 对话/点击/确认、导出、编译 | 启动次数 2、事件总数 8、报告含统计与附件4提示，导出文件可读 | 通过 |
| `TestUsageLogEmptyStateIsExplicit` | 清空记录后生成报告 | 明确显示“暂无真实使用记录”，不伪造数据 | 通过 |
| `TestAIChatHighRiskActionsRequireManualConfirm` 等既有 AI 测试 | 既有对话/确认/恢复用例 | 全部保持通过 | 通过（全量回归） |

---

## 三、网页版真实浏览器实测（无头 Edge + CDP，1440×900）

测试方法：把 `D:\tilemcu\web` 用本地 HTTP 服务发布（启用 wasm MIME、加载 `sdk/`），用无头 Edge 打开并模拟真实鼠标/键盘操作；`/api/ai/chat` 用本地 mock 精确复现生产故障：第 1 次返回带选项的 JSON 卡片，点击卡片后第 2~4 次均返回纯文本 `好的。`。所有测试同时监听 `Runtime.exceptionThrown` 与浏览器 console，所有用例最终 **`ERRORS []`**。

### 测试 1：启动与首屏加载

- 步骤：打开网页版地址，等待 wasm 加载完成（`#boot` 隐藏）。
- 预期：显示主界面、默认 `blink-demo` 工程、顶部含“使用记录”等按钮。
- 实际：加载成功，无控制台异常。

![启动主界面](evidence/01-启动主界面.png)

### 测试 2：模板库入口与 22 个模板

- 步骤：点击顶部“工程 ▾”→“新建 / 模板…”。
- 预期：弹出“新建工程 · 选择模板”，底部显示“共 22 个模板”。
- 实际：弹窗正常，首屏可见空白、LED 闪烁、UART、I2C、SPI、ADC、LoRa、LoRa CAD、UWB 等；向下滚动可见新增的 OLED 计数器、HC-SR04 超声波、SG90 舵机、继电器定时、PWM 呼吸灯、MPU6050、智能土壤灌溉、ESP8266 AT 联网等模板。

| 工程菜单入口 | 模板弹窗（22 个） |
|---|---|
| ![工程菜单](evidence/02-新建模板入口.png) | ![模板库](evidence/03-模板库22个.png) |

![新增模板列表](evidence/04-新增模板列表.png)

### 测试 3：应用新模板并打开生成代码

- 步骤：在模板弹窗中点击“ESP8266 AT 联网与 TCP 上报”的“使用此模板”；随后切到“生成代码”页签。
- 预期：画布替换为 9 个积木 8 条连线；生成代码列出 194 个文件（含 SDK 文件），主程序包含 `bsp_at_command`、`bsp_at_wifi_join`、`bsp_at_tcp_connect`、`bsp_at_tcp_send`。
- 实际：模板应用成功，状态栏显示已创建模板；生成代码页正确显示 `main.c` 与 194 个文件；使用记录写入 `template_apply`。

| 应用 ESP8266 模板 | 生成代码页面 |
|---|---|
| ![应用模板](evidence/05-应用ESP8266模板.png) | ![生成代码](evidence/06-模板生成代码194文件.png) |

### 测试 4：AI 首轮卡片

- 步骤：Ctrl+B 打开 AI 助手，输入“基于stm32智能防火报警设计”并发送。
- 预期：显示 AI 回复与“智能防火报警系统设计”选项卡（“烟雾 + 温度 + OLED 显示”）。
- 实际：正常显示卡片；状态栏与对话气泡均正常渲染。

![AI 首轮卡片](evidence/07-AI首轮卡片.png)

### 测试 5：点击卡片后模型只回“好的。”（故障复现与兜底）

- 步骤：点击“烟雾 + 温度 + OLED 显示”。
- 预期（修复后）：不能停在“好的。”；应自动 JSON 重试；重试仍失败时进入本地确定性兜底，匹配 `fire-alarm` 模板并生成“确认重建工程（需要手动点击）”确认卡，含“确认替换 / 立即保存当前工程 / 取消”按钮。
- 实际：点击后共发出 4 次 AI 请求（初始 1 次 + 重试 3 次，均返回“好的。”）；页面未停在裸确认，而是显示：“已根据你的选择生成「智能防火报警系统（烟雾 + 温度 + OLED + 蜂鸣器）」完整积木方案（STM32F103C8T6，16 个积木）…”，并展示待确认卡片与模板说明（MQ-2 采集烟雾浓度、DHT11 采集温度、SSD1306 OLED 实时显示、越限蜂鸣器报警）。

![点击卡片死路兜底确认卡](evidence/08-点击卡片返回好的触发兜底确认卡.png)

### 测试 6：点击确认替换工程（曾闪退点）

- 步骤：点击确认卡中的“确认替换”。
- 预期：工程被替换为 `fire_alarm`（16 个积木 / 15 条连线），画布与右侧属性刷新，不闪退、不出现 `Go program has already exited`；自动保存草稿并记录 `ai_chat_confirm`。
- 实际：重建成功——工程名 `fire_alarm`，主程序 16 个积木 15 条连线（可在右侧和画布看到 DHT11、MQ-2、OLED、蜂鸣器等块），用户变量 0，无引脚冲突；控制台 `ERRORS []`，浏览器使用记录 JSON 中出现 `ai_chat_confirm: 1` 与 `project: fire_alarm / blocks: 16`。

> 说明：修复前该步骤在无头浏览器中触发 `fatal error: all goroutines are asleep - deadlock!`（栈：`aiExecuteReplaceProject → parseAILayout → GenerateProjectForTarget → applyRealSDKProjectOpts → sdkCopyFilesOpts → ensureVirtualSDKPack → browserFetchSDKPack → awaitBrowserPromise`）。已通过 `ai.go` 在浏览器改用非阻塞的 `GenerateProjectForTargetPreview` 修复，重测后控制台无异常。

![确认后重建工程成功](evidence/09-确认后重建工程成功.png)

### 测试 7：使用记录与上线证据弹窗

- 步骤：点击顶部“使用记录”。
- 预期：显示首次真实使用时间、累计启动次数、功能事件数、记录存储位置；正文显示完整 Markdown 报告与最近使用明细；底部有“复制报告 / 导出报告 / 关闭”。
- 实际：弹窗正常显示“累计启动 1 次、功能事件 5 次、首次真实使用 2026-12-23 04:03:16”；事件明细包含启动、AI 对话发起、点击卡片、AI 替换工程确认（fire_alarm，16 个积木）。同时浏览器 `localStorage` 保存 `usage-log.json`，导出报告接口可用。

![使用记录与上线证据弹窗](evidence/10-使用记录与上线证据弹窗.png)

### 测试 8：网页版导出工程 ZIP

- 步骤：应用“ESP8266 AT 联网与 TCP 上报”模板后，按 Ctrl+E 触发“导出”。
- 预期：下载 Keil MDK-ARM 工程压缩包，应用中显示导出完成状态，记录 `code_export`。
- 实际：下载目录生成 `esp8266-at-wifi-keil.zip`（195 个文件），使用记录出现“导出完整工程 · Keil MDK-ARM · 195 个文件”；无控制台异常。

![浏览器导出完成](evidence/11-导出源码ZIP完成.png)

### 浏览器实测最终产物（证据文件）

| 文件 | 说明 |
|---|---|
| `evidence/01-启动主界面.png` ~ `evidence/11-导出源码ZIP完成.png` | 上述真实操作截图，均来自最终构建版本 |
| `evidence/usage-log-browser-ai-flow.json` | AI 对话 + 兜底确认 + 重建工程的浏览器真实使用记录原始 JSON |
| `evidence/usage-log-browser-template-export.json` | 模板应用 + 导出 ZIP 的浏览器真实使用记录原始 JSON |
| `evidence/TileMCU-使用记录-浏览器AI实测.md` | 由软件 `FormatUsageReport()` 基于上一条真实 JSON 生成的 Markdown 报告 |
| `evidence/TileMCU-使用记录-浏览器模板与导出实测.md` | 模板/导出场景对应的 Markdown 报告 |

---

## 四、最终构建产物

- 桌面版可执行文件：`D:\tilemcu\tilemcu.exe`
- 网页版发布目录：`D:\tilemcu\web\`（`index.html`、`tilemcu.wasm`、`tilemcu.wasm.gz`、`wasm_exec.js`、`chunks/`、`sdk/`、`ai-proxy.php`、图标；其中 `sdk/` 约 1.1 GB、`chunks/` 含全部按需加载分块，请整目录上传到站点根目录）
- 测试报告与教程：本文件
- 附件4填写指南：`docs/附件4填写与上线记录指南.md`
- 真实测试证据目录：`docs/evidence/`

构建命令：`.\build.ps1`（生成浏览器版 wasm 与桌面版 exe，2026-12-23 已成功执行）。

---

## 五、新手完整教程（从零到上线与提交）

### 第 1 步：启动软件

- **桌面版**：双击 `tilemcu.exe`。首次打开会显示示例工程 `blink-demo`（LED 闪烁）。
- **网页版**：把 `D:\tilemcu\web` 整个目录发布到任意 HTTP/HTTPS 静态站点（如宝塔 Nginx 静态站点），访问站点即可；也可以本地安装的版本通过 `web_server` 启动。
  - 宝塔部署要点：必须完整上传 `web` 目录内的 `index.html`、`wasm_exec.js`、`tilemcu.wasm`、`tilemcu.wasm.gz`、`chunks/`（整个文件夹，含 `chip_catalog.json.gz`、`templates.json.gz`、`drivers.json.gz` 等 9 个分块）、`icon.*`、`sdk/` 文件夹；`.wasm` 的 MIME 需设置为 `application/wasm`；不要直接双击 `web/index.html` 用 `file://` 打开（浏览器会拦截 `fetch`，导致资源分块加载失败）。若要用网页端内置 AI，需要同时上传 `web/ai-proxy.php` 并确保站点支持 PHP，或由后端提供 `/api/ai/chat` 同源代理（不要在纯静态无 PHP 的站点上期待内置 AI 直接请求外部接口，浏览器跨域会报 `Failed to fetch`；可在 AI 设置里填自己的同源可用接口）。
  - 网页版首次加载后浏览器会缓存 wasm；刷新不需要重新“进一次”解锁，若更新了版本请强制刷新。

### 第 2 步：新建工程与选择模板

1. 点击顶部“工程 ▾”→“新建 / 模板…”，弹窗共 22 个模板。
2. 选一个模板（例如“智能防火报警系统”或“ESP8266 AT 联网与 TCP 上报”），点击“使用此模板”。画布会立即生成真实积木，可 Ctrl+Z 撤销。
3. 顶部工程名输入框可改名；Ctrl+S 保存为 `.tilemcu` 文件（未保存时顶部会显示“● 未保存”并自动保存恢复草稿）。

### 第 3 步：编辑积木、连线与变量

- 左侧“积木”按类筛选或搜索；单击添加，拖入画布也可；选中块后右侧检查器修改全部参数。
- **连线两种方式**：① 从块右侧输出圆点拖到另一个块左侧输入圆点；② 点击一个输出端点，再点击目标输入端点，也能连线。
- 右侧“用户变量”：输入名字、类型（int/float/double/bool 等）与初值，点“新建变量”；之后外设/流程积木的“保存到变量/变量”下拉框可选已建变量，也可自定义名字。
- 多实例：同一类传感器/模组可添加多个实例（如两个 DHT11、多个共享 SPI 不同 CS 的 LoRa），每个实例可选独立实例名、总线与 CS 引脚；读取结果可保存到不同变量再分别判断。

### 第 4 步：使用 AI 工程助手

1. 点击右下角绿色 AI 按钮（或 Ctrl+B）打开对话面板。
2. 输入需求，例如“基于stm32智能防火报警设计”“用 STM32 做 OLED 显示 123”。
3. AI 若返回选项卡，直接点击合适选项；需要确认的操作会出现高危确认卡片，**必须手动点击“确认替换/立即保存当前工程/取消”才会执行**。
4. 如果模型抽风只回“好的。”或格式异常：软件会自动重试（最多 2 次 JSON 纠正）；仍失败会进入本地兜底——识别到防火报警/温湿度/超声波/舵机/继电器/MPU6050/ESP8266/PWM/灌溉等关键词时直接给出对应真实模板工程确认卡；没有匹配关键词时给出“选择要生成的预设工程”卡片，不会再卡在“好的。”。
5. 解释：卡片数据结构以 JSON 为主，XML 只是历史容错；若模型返回 `[上一条卡片选项: ...]` 这类旧格式回显，恢复逻辑也能识别并显示选项按钮。

### 第 5 步：生成代码与复制

- 画布上方切到“生成代码”：左侧是文件树与筛选框，右侧是只读语法高亮代码，**可选中、Ctrl+C 复制**，工具栏提供“复制全文”“导出源码”。
- 如果代码页面顶部提示正在后台下载芯片支持包，等待其完成会自动刷新预览；导出/下载时会使用完整 SDK 包。

### 第 6 步：导入与导出（积木可恢复）

- 顶部“导入”支持导入单个 `.c/.h` 文件逆向识别为积木；识别的块自动恢复，无法识别的语句保留为原生 C 块，保证语义不变。
- “工程 ▾”→“导入工程文件夹”支持 Keil / CMake / C 工程；识别芯片与函数为子程序画布。
- 顶部“导出”或 Ctrl+E：网页版直接下载 ZIP（包含源码、驱动、SDK 工程配置与工程还原文件）；桌面版导出到指定目录。
- 导出 ZIP 中包含工程还原元数据，重新导入时优先恢复原积木，避免退化成纯 C 源码识别；如果只拿到外部纯 C 源码，无法逆向的语句会保留为 C 块（这是无损策略，不会丢逻辑）。

### 第 7 步：编译与烧录（桌面版）

- 点击顶部“编译”：自动探测本机工具链（arm-none-eabi-gcc / Keil / 主机 gcc），在临时目录生成固件并显示错误定位；浏览器版不支持直接调用本地编译器，请导出 ZIP 后在 Keil / CMake 中编译。
- 编译成功后可在“工程 ▾ → 烧录固件”调用本机烧录工具（需已安装对应工具）。

### 第 8 步：查看使用记录并生成“已上线有记录”证据

1. 正常操作软件：应用模板、AI 对话并确认、导出或编译（每次都会写入本机 `usage-log.json`）。
2. 点击顶部“使用记录”查看统计与明细。
3. 点击“导出报告”：网页版下载 `TileMCU-使用记录.md`；桌面版写到本机配置目录（Windows 通常为 `C:\Users\<用户名>\AppData\Roaming\TileMCU\TileMCU-使用记录.md`）。
4. 把报告与截图放入附件4的 `04_使用记录` 附件；具体填表位置见 `docs/附件4填写与上线记录指南.md`。

### 常见问题 FAQ

- **点击 AI 卡片没反应 / 只回“好的。”**：已修复并加兜底。若仍出现，请确认使用的是最新构建，并提供对话内容与截图；软件会优先重试、其次本地模板兜底。
- **点击确认重建工程闪退**：根因是 wasm 同步下载 SDK 死锁，已在 `ai.go` 使用 `GenerateProjectForTargetPreview` 修复；重测确认无闪退。
- **网页版 AI 请求失败 Failed to fetch**：内置 AI 在网页端必须经同源代理 `/api/ai/chat` 或 `ai-proxy.php`；宝塔纯静态站点请上传 `ai-proxy.php` 并开启 PHP，或在“AI 设置”填写自己的可用接口与 Key。
- **打开工程失败：加载资源分块 chip_catalog 失败：Failed to fetch**：99% 是网页版部署缺了 `web/chunks/` 目录，或者直接双击 `index.html` 用 `file://` 打开。处理：① 通过 HTTP/HTTPS 站点访问；② 把整个 `web/chunks/` 文件夹上传到站点对应目录（与 `index.html` 同级）；③ Ctrl+F5 强制刷新。新版已做兼容：即使芯片扩展分块加载失败，使用内置芯片（如 STM32F103C8T6）的工程也能正常打开，但生成代码/导出仍依赖分块，务必补齐 `chunks/`。
- **网页导出/加载慢或 SDK 缺失**：确认已将 `web/sdk/` 完整上传到站点根目录；首次打开某芯片时浏览器会按需下载对应 SDK 包，之后缓存复用。
- **刷新后要重新加载 wasm**：新版本已做缓存；若浏览器保留了旧缓存，请 Ctrl+F5 强制刷新一次。
- **导出工程再导入变成纯 C**：确认导入的是包含 `.tilemcu` 元数据的导出 ZIP；纯外部 C 源码无法恢复原积木属于预期，无法识别的语句会保留为 C 代码块，不会丢失逻辑。

---

## 六、真实性与边界说明

- 本报告中的自动化测试结果来自本机真实执行；浏览器截图与使用记录 JSON 来自无头 Edge + 本地 HTTP 服务的真实操作，AI 回复由本地 mock 精确模拟线上模型“点击卡片后返回纯文本 `好的。`”的故障，不冒充真实模型输出。
- 2026-12-23 曾用当前配置的真实模型探针确认该模型会偶发返回纯文本 `好的。`；修复后的自动化与浏览器测试证明无论模型返回纯文本还是正常 JSON，流程都能推进或兜底。
- 所有 22 个模板均通过主机 GCC 编译测试；尚未逐个在实体开发板上烧录验证，实物引脚以各模板说明和芯片引脚图为准。
- 附件4中的姓名、部门、赛道、钉盘链接、录播视频、价值分自评 A 等字段需要用户按真实情况填写，本报告与指南不编造个人或单位信息。