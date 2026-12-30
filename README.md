# TileMCU

TileMCU 是一个用 Go + [mygo](https://github.com/egoist/mygo) 构建的桌面应用，界面由 mygo 的 GPU 能力直接绘制，编译成单个可执行文件，把框图编辑器、AI 版图、代码生成、导入/导出工程、引脚图、账户与管理页面整合在同一个工作区中。

> #嘉立创EDA AI生态热身赛
## 特点

- **完整功能**：内置框图编辑器、AI 版图、代码生成、导入/导出工程、引脚图、账户/管理页面等功能。
- **单一 Go 二进制**：Go 1.27 + mygo v0.11.1（Windows 使用系统 WebView2），启动快、编译快、内存占用低。
- **全套原生能力桥**：提供完整的 `/native/call` 契约（窗口控制、多窗口/窗口通信、文件系统授权与读写、目录/文件选择器、消息框、通知、剪贴板、主题、外部链接等）。
- **本地静态服务**：内嵌 `web/dist`，监听 `127.0.0.1:47990`（被占用时顺延到 47991–47999）；已有本地项目与设置可以直接沿用。
- **在线代理**：保留 `/api/*` 代理与桌面端 WebDAV 代理 `/api/dav-proxy`；可通过环境变量 `TILEMCU_API_BASE` 指定在线服务地址。

## 构建与运行

要求：Windows 10/11（安装 Microsoft Edge WebView2 Runtime，Win11 自带）、Go 1.27.3 及以上。

```powershell
cd D:\tilemcu

# 运行测试
go test ./...

# 构建（单文件，约 29 MB）
go build -trimpath -ldflags "-s -w" -o tilemcu.exe .

# 启动
.\tilemcu.exe
```

首次启动会创建 `1440x900` 的编辑器主窗口。也可以直接下载仓库中的 `tilemcu.exe` 运行。

## 目录结构

```
tilemcu/
├─ main.go          # 应用入口、mygo 窗口与无 WebView2 兜底界面
├─ native.go        # 原生能力桥：窗口/文件/对话框/剪贴板/菜单等
├─ server.go        # 内嵌静态资源服务、/native/call、/kernel/call、/api 代理
├─ server_test.go   # 资源路由、原生能力、文件边界、DAV 代理测试
├─ native_test.go   # 路径安全、参数解析等单元测试
├─ web/dist/        # 内嵌的 tilemcu 前端产物（含 rosetack-shell.js）
├─ go.mod / go.sum
└─ README.md
```

## 原生能力对照

桌面端提供以下原生能力，接口路径与响应格式保持一致：

- 系统/应用：`get-system-info`、`app-info`、`set-theme-source`、`notify`、`open-external`
- 窗口：`window-control`、`window-drag`、`window-open`、`window-swap`、`window-resize`、`window-post`、`set-window-title`、`window-traffic-lights`
- 对话框与剪贴板：`modal`、`context-menu`（mygo 原生菜单）、`clipboard-read`、`clipboard-write`
- 文件系统（仅限已授权目录或用户逐个选择的文件）：`fs-authorize-root`、`fs-pick-directory`、`fs-pick-file`、`fs-list`、`fs-read`、`fs-write`、`fs-mkdir`、`fs-rename`、`fs-remove`
- 其他：`/kernel/call`（返回无内核错误桩）、`/api/*` 与 `/api/dav-proxy` 代理

前端通过 `rosetack-shell.js` 注入的 `window.__MCU_DESKTOP__ = true` 与 `window.__rosetackWindowId` 识别桌面环境；`/native/call` 返回原始 JSON 值。

## 更新前端

当前 `web/dist` 是 TileMCU 的前端构建产物，并完成两处桌面适配：

1. 各 HTML 页面在模块脚本前注入 `<script src="/rosetack-shell.js"></script>`；
2. `rosetack-shell.js` 的 `useNative` 同时兼容原始返回值与 `{ v: ... }` 包装。

如果重新构建了 `tilemcu` 前端，把新的 `dist` 覆盖到 `web/dist` 后按上述两点处理，再重新 `go build` 即可。

## 说明

- 多窗口与 Child WebView 共用同一个本地服务与原生桥；窗口 ID 通过预加载脚本写入 `window.__rosetackWindowId`。
- 文件系统安全边界：授权根目录后仅允许访问根目录内路径（解析符号链接后判断）；未授权根目录时只允许读取/写入用户通过文件选择器明确选中的文件；根目录本身禁止重命名与删除。
- `/native/call` 为桌面端本机回环接口；如使用代理或远程访问，请勿暴露 `47990-47999` 端口。