# GrabVault

<img src="resources/icon.png" alt="GrabVault 红色剪刀与复制图标" width="80" height="80">

**使用Go + MyGo 原生实现。一款本地的、简单的、跨平台的剪贴板历史与截图工具。**

 - 找回复制过的内容，对复制内容备注、收藏、置顶。

 - 在截图中直接标注，再复制或保存。

**本地存储 · Go + MyGo 原生界面**

[Windows 下载](#windows-下载与快速开始) · [使用指南](docs/usage.md) · [开发与构建](docs/development.md) · [模块结构](docs/architecture.md)

## 平台支持

| 平台 | 剪贴板、界面与存储 | 屏幕截图 |
| --- | --- | --- |
| Windows x64 | 已实现，当前发布目标 | 已实现 |
| macOS Intel / Apple Silicon | 共享实现，已通过编译，待实机验证 | 尚未实现 |
| Linux amd64 | 共享实现，已通过编译，待桌面验证 | 尚未实现 |

Linux 的剪贴板监听、托盘和全局快捷键受桌面环境影响。当前构建脚本与发布包面向 Windows；macOS、Linux 可从源码构建，功能范围和命令见 [开发与构建](docs/development.md)。

## 界面预览

| 剪贴板历史 | 截图与文字标注 |
| --- | --- |
| ![剪贴板历史：搜索、分类与内容预览](docs/images/history.png) | ![截图标注：透明文字输入框与浮动工具栏](docs/images/capture-overlay-text.png) |

[深色界面](docs/images/history-dark.png) · [截图工具栏](docs/images/capture-overlay.png) · [选区调整](docs/images/selection-adjust.png) · [截图设置](docs/images/settings-capture.png)

## 核心功能

- **剪贴板历史**：记录文字和图片，自动识别链接与常见代码；支持搜索、分类筛选和重复内容去重。
- **内容管理**：收藏、置顶和备注；按月份预览并确认清理，保留有保护标记的记录。
- **截图与标注**：区域或全屏截图，支持多显示器选择、选区移动与缩放，以及矩形、箭头、文字和马赛克。
- **透明文字编辑**：直接在截图上输入中文和多行文字，拖动手柄调整位置，支持撤销、重做和 PNG 导出。
- **托盘常驻**：通过快捷键唤起，主界面隐藏后继续记录；设置窗口打开期间主界面保持显示。

## Windows 下载与快速开始

以下安装与截图步骤适用于当前 Windows x64 发布包：

| 包类型 | 下载最新版本 | 使用方式 |
| --- | --- | --- |
| 安装版 | [下载 EXE 安装包](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Setup-x64.exe) | 运行下载的安装程序，按提示安装 |
| 便携版 | [下载 ZIP 便携包](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Portable-x64.zip) | 解压后运行 `GrabVault.exe`，保留同目录的 `Sqlitecore.dll` |

[所有发布版本](https://github.com/yiicooi/GrabVault/releases) · [SHA-256 校验文件](https://github.com/yiicooi/GrabVault/releases/latest/download/SHA256SUMS.txt)

首次 Release 发布并上传附件后，下载链接生效。

发布包通过 GitHub Releases 提供，不随源码提交。只有源码时，请按 [开发与构建](docs/development.md) 生成应用。

1. 启动 GrabVault，复制一段文字或图片。
2. 按 `Ctrl+Shift+V` 打开历史，双击记录，再到目标应用按 `Ctrl+V` 粘贴。
3. 按 `Ctrl+Shift+A` 框选截图，在工具栏添加标注，按 Enter 复制，或另存为 PNG。

文字编辑时，Enter 用于确认文字。更新前先从托盘退出旧版；关闭主界面后程序仍在托盘运行，完整退出请使用托盘菜单。

## 常用快捷键

| 操作 | 默认快捷键 |
| --- | --- |
| 打开历史 | `Ctrl+Shift+V` |
| 区域截图 | `Ctrl+Shift+A` |
| 复制截图 / 另存 PNG | 画布获得焦点时按 Enter 或 `Ctrl+C` / `Ctrl+S` |
| 确认文字 / 换行 | Enter / `Shift+Enter` |
| 撤销 / 重做标注 | `Ctrl+Z` / `Ctrl+Shift+Z` 或 `Ctrl+Y` |
| 取消当前编辑 / 截图 | Escape |

历史和截图快捷键可在设置中修改。完整操作见 [使用指南](docs/usage.md)。

## 数据与隐私

应用不上传剪贴板内容，本地数据库和图片文件未加密。Windows 数据目录为 `%LOCALAPPDATA%\GrabVault\`；macOS、Linux 的路径见 [存储位置](docs/usage.md#存储位置与隐私)。

默认容量为 **500 MB**。空间不足时提示并停止新增历史，已有记录保留；截图仍可复制或另存。清理需要确认，**有备注、已收藏或已置顶**的记录会保留。卸载保留历史数据。

## 开发

要求 **Go 1.27.3 或更新版本**，依赖固定为 **MyGo v0.10.0**；无需 Node、Bun 或 WebView2。

```sh
go mod download
go tool mygo dev
```

在 Windows PowerShell 中执行 `./scripts/build-windows.ps1`，可运行测试、静态检查并生成发布包。交叉编译、图标生成和测试说明见 [开发与构建](docs/development.md)。

## 更多文档

- [使用指南](docs/usage.md)：历史管理、截图标注、设置、数据清理与常见问题。
- [开发与构建](docs/development.md)：本地运行、打包、测试与界面预览。
- [模块结构](docs/architecture.md)：目录职责、依赖关系与跨功能流程。
- [Windows 人工验收](docs/acceptance.md)：真实桌面上的功能检查。
- [内存验证](docs/memory.md)：历史版本的内存测量与复测方法。
- [第三方许可说明](resources/THIRD_PARTY_NOTICES.md)：随应用分发的组件许可。
