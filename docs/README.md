# TileMCU 文档索引（2026-12-23，v1.3.0）

| 文件 | 用途 |
|---|---|
| `AI对话测试报告与新手完整教程.md` | 本次修复说明、自动化测试报告、浏览器实测步骤与截图、最终产物清单、从启动到上线与提交附件的新手完整教程 |
| `附件4填写与上线记录指南.md` | 按《附件4_交付物登记提交表_20261222.xlsx》逐单元格填写说明、附件命名清单、如何体现“已上线有记录”与提交前操作步骤 |
| `evidence/` | 真实浏览器操作截图（01~11）、浏览器真实使用记录原始 JSON、软件导出的 Markdown 使用记录报告 |

## 本次新增/更新的关键代码

- `ai_chat_recover.go`：裸确认识别 + JSON 纠正重试
- `ai_chat_fallback.go`：AI 死路本地模板兜底与模板选择卡
- `ai_chat_llm.go`：JSON-first 提示、点击语义、死路兜底、`__template__` 分支、确认记录
- `ai.go`：修复网页版确认重建时 wasm 同步下载 SDK 导致的 deadlock 闪退
- `templates.go`：预设模板由 12 个扩充到 22 个（全部通过 GCC 编译测试）
- `usage_log.go` / `usage_ui.go`：真实使用记录与“使用记录”导出弹窗
- `ai_chat_flow_test.go` / `usage_log_test.go`：新增回归测试

## 最新构建

- 桌面版：`D:\tilemcu\tilemcu.exe`
- 网页版：`D:\tilemcu\web\`（整目录上传，包含 `sdk/` 芯片支持包与 `ai-proxy.php`）
- 构建命令：`D:\tilemcu\build.ps1`

## 快速验证

```powershell
Set-Location D:\tilemcu
$env:Path="$env:LOCALAPPDATA\Programs\go\bin;$env:Path"
go vet .
go test -count=1 -timeout 600s .
```