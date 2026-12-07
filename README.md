[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/grabvault)


**GrabVault:使用Go + MyGo 原生实现。一款本地的、简单的、跨平台的剪贴板历史与截图工具。**

 - 找回复制过的内容，对复制内容备注、收藏、置顶。

 - 在截图中直接标注，再复制或保存。

 - 通过本地 OCR 提取截图中的中英文，在右侧栏校对并复制。

**本地存储 · 离线 OCR · Go + MyGo 原生界面**

[使用指南](docs/usage.md) · [开发与构建](docs/development.md) · [模块结构](docs/architecture.md)

## 平台支持

| 平台 | 剪贴板、界面与存储 | 屏幕截图 + OCR文字识别|
| --- | --- | --- |
| Windows x64 | 已实现，当前发布目标 | 已实现 |
| macOS Apple Silicon（14+） | 已通过本机自动测试与原生桌面冒烟测试，见 [测试记录](docs/acceptance-macos.md) | 已实现，真实采集需屏幕录制授权 |
| macOS Intel（14+） | 共享实现，待实机验证 | 已实现，待实机验证 |
| Linux amd64 | 共享实现，已通过编译，待桌面验证 | 尚未实现 |

Linux 的剪贴板监听、托盘和全局快捷键受桌面环境影响。[GitHub Releases](https://github.com/yiicooi/GrabVault/releases) 同时提供 Windows 和 macOS Apple Silicon、Intel 安装包。推送 `main` 时也会生成 [macOS 测试构建](https://github.com/yiicooi/GrabVault/actions/workflows/build-macos.yml)。macOS、Linux 可从源码构建，功能范围和命令见 [开发与构建](docs/development.md)。

## 界面预览

| 剪贴板历史 | 截图与文字标注 |
| --- | --- |
| ![剪贴板历史：搜索、分类与内容预览](docs/images/history.png) | ![截图标注：透明文字输入框与浮动工具栏](docs/images/capture-overlay-text.png) |

[深色界面](docs/images/history-dark.png) · [代码高亮](docs/images/history-code-dark.png) · [文件历史](docs/images/history-files.png) · [截图工具栏](docs/images/capture-overlay.png) · [选区调整](docs/images/selection-adjust.png) · [截图设置](docs/images/settings-capture.png) · [主题与语言](docs/images/settings-english-dark.png) · [快捷键录入](docs/images/settings-shortcuts.png) · [版本与更新](docs/images/settings-update.png) · [OCR 任务栏避让](docs/images/capture-ocr-workarea.png)

## 核心功能

- **剪贴板历史**：记录文字、图片、文件和文件夹，自动识别链接与常见代码；支持搜索、分类筛选和重复内容去重。
- **代码预览**：自动识别常见语言并高亮，支持 JSON 格式化、换行切换和浅色 / 深色主题；复制保留原始内容。
- **文件历史**：支持多文件与文件夹，查看完整路径、使用默认应用打开，并恢复为系统文件剪贴板；仅保存路径，原文件需保持可访问。
- **内容管理**：收藏、置顶和备注；按月份预览并确认清理，保留有保护标记的记录。
- **截图与标注**：区域或全屏截图，支持多显示器选择、选区移动与缩放，以及矩形、箭头、文字和马赛克。
- **透明文字编辑**：直接在截图上输入中文和多行文字，拖动手柄调整位置，支持撤销、重做和 PNG 导出。
- **本地 OCR（文字识别）**：Windows x64 使用 PP-OCRv6 small，macOS 使用系统 Apple Vision 离线识别中英文，在截图右侧栏编辑和复制文字，图片工具栏同时保留。
- **托盘常驻**：通过快捷键唤起，主界面隐藏后继续记录；默认切到其他应用时自动隐藏，可在设置中关闭，历史与设置之间切换保持显示。
- **个性设置**：浅色、深色或跟随系统主题，简体中文 / English / 跟随系统语言；点击输入框录入键盘快捷键或 Windows 鼠标快捷键。
- **版本与更新**：设置中显示版本号，手动检查 GitHub Releases；Windows 安装版和便携版均支持下载校验与更新。

## 安装与快速开始

Windows x64：[安装版 EXE](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Setup-x64.exe) · [便携版 ZIP](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Portable-x64.zip) · [SHA-256 校验值](https://github.com/yiicooi/GrabVault/releases/latest/download/SHA256SUMS.txt)。

macOS 14+：[Apple Silicon DMG](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-macOS-arm64.dmg) · [Intel DMG](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-macOS-amd64.dmg)。打开镜像并将 GrabVault 拖入“应用程序”。

**macOS 首次打开：允许应用运行**

当前 macOS 包使用 ad hoc 签名，尚未完成 Apple 公证。首次打开时，系统可能提示“无法验证开发者”或“Apple 无法验证 GrabVault 是否包含恶意软件”，并阻止启动。确认应用下载自本项目的 [GitHub Releases](https://github.com/yiicooi/GrabVault/releases) 后，可按以下步骤允许打开：

1. 在“应用程序”中双击 GrabVault，出现安全提示后关闭提示窗口。
2. 打开 **苹果菜单 → 系统设置 → 隐私与安全性**，向下滚动至“安全性”区域。
3. 找到 GrabVault 被阻止打开的提示，点击 **“仍要打开”**，并按系统提示确认。
4. 在再次出现的确认窗口中点击 **“打开”**。之后即可正常双击启动应用。

“仍要打开”选项需先尝试启动被阻止的应用后才会出现。操作说明见 [Apple 官方支持](https://support.apple.com/zh-cn/102445)。

**macOS 首次截图：授予屏幕录制权限**

启动应用后，首次截图还需在 **系统设置 → 隐私与安全性 → 屏幕与系统音频录制** 中允许 GrabVault，并按系统提示重新打开应用。

以下安装与截图步骤适用于当前 Windows x64 发布包：

| 包类型 | 使用方式 |
| --- | --- |
| 安装版 | 运行 `GrabVault-Setup-x64.exe`，按提示安装 |
| 便携版 | 解压 `GrabVault-Portable-x64.zip`，运行其中的 `GrabVault.exe`；保留同目录的 `Sqlitecore.dll` 和完整 `ocr` 目录 |

发布包由构建流程单独生成，不随源码提交。只有源码时，请按 [开发与构建](docs/development.md) 生成应用。

1. 启动 GrabVault，复制一段文字或图片。
2. 按 `Ctrl+Shift+V` 打开历史，双击记录，再到目标应用按 `Ctrl+V` 粘贴。
3. 按 `Ctrl+Shift+A` 框选截图，在工具栏添加标注，按 Enter 复制，或另存为 PNG。
4. 需要提取图中文字时，点击“提取文字”，在右侧栏校对结果后点击“复制文字”。

文字编辑时，Enter 用于确认文字。更新前先从托盘退出旧版；关闭主界面后程序仍在托盘运行，完整退出请使用托盘菜单。

## 截图 OCR

Windows x64 采用 **PP-OCRv6 small + ONNX Runtime CPU**，模型和运行库随发布包提供。macOS 14+ 使用系统 **Apple Vision**，无需额外模型资源。识别在本地离线完成，不上传截图，运行时无需 Python 或另行下载模型。

macOS 首次截图需在“系统设置 → 隐私与安全性 → 屏幕与系统音频录制”中允许 GrabVault，并按系统提示重新打开应用。按 `Ctrl+Shift+A` 框选后，使用同一工具栏标注、复制、保存或提取文字。

- **原位提取**：框选后点击“提取文字”，结果显示在截图右侧栏，不新开窗口。
- **图片操作保留**：识别后仍可标注、撤销、复制和保存图片，侧栏不会遮挡图片工具栏。
- **校对与重试**：结果可编辑后复制；修改选区后点击“重新识别”。按 Escape 收起侧栏，保留选区和标注。

识别读取选区内的**原始截图**，忽略所有标注，包括马赛克；被遮挡的原文也会参与识别。OCR 可能混淆字母、数字或代码符号，复制前请校对。仅识别不新增历史，主动复制文字时遵循现有记录设置。

## 常用快捷键

| 操作 | 默认快捷键 |
| --- | --- |
| 打开历史 | `Ctrl+Shift+V` |
| 区域截图 | `Ctrl+Shift+A` |
| 复制截图 / 另存 PNG | 画布获得焦点时按 Enter 或 `Ctrl+C` / `Ctrl+S` |
| 确认文字 / 换行 | Enter / `Shift+Enter` |
| 撤销 / 重做标注 | `Ctrl+Z` / `Ctrl+Shift+Z` 或 `Ctrl+Y` |
| 取消当前编辑 / 截图 | Escape |

历史和截图快捷键可在设置的“快捷键”页点击录入，支持恢复默认值。Windows 还支持中键、侧键和带修饰键的鼠标按键。完整操作见 [使用指南](docs/usage.md)。

## 数据与隐私

应用不上传剪贴板内容，本地数据库和图片文件未加密。Windows 数据目录为 `%LOCALAPPDATA%\GrabVault\`；macOS、Linux 的路径见 [存储位置](docs/usage.md#存储位置与隐私)。

默认容量为 **500 MB**。空间不足时提示并停止新增历史，已有记录保留；截图仍可复制或另存。清理需要确认，**有备注、已收藏或已置顶**的记录会保留。卸载保留历史数据。

## 开发

要求 **Go 1.27.3 或更新版本**，依赖固定为 **MyGo v0.11.1**；无需 Node、Bun 或 WebView2。

```sh
go mod download
go tool mygo dev
```

在 Windows PowerShell 中执行 `./scripts/build-windows.ps1`，可运行测试、静态检查并生成发布包。交叉编译、图标生成和测试说明见 [开发与构建](docs/development.md)。

macOS 可运行 `./scripts/build-macos.sh arm64`（Apple Silicon）或 `./scripts/build-macos.sh amd64`（Intel），生成 DMG 和 SHA-256 校验文件。CI 构建采用 ad hoc 签名，尚未配置 Apple Developer ID 签名和公证。

构建 OCR 工作进程另需 Visual Studio C++ x64 工具链和 CMake 3.24+。构建时下载并校验模型、运行库及图像处理依赖；发布包运行时无需 Python、联网或另行下载模型。

## 更多文档

- [使用指南](docs/usage.md)：历史管理、截图标注、设置、数据清理与常见问题。
- [开发与构建](docs/development.md)：本地运行、打包、测试与界面预览。
- [模块结构](docs/architecture.md)：目录职责、依赖关系与跨功能流程。
- [Windows 人工验收](docs/acceptance.md)：真实桌面上的功能检查。
- [内存验证](docs/memory.md)：历史版本的内存测量与复测方法。
- [第三方许可说明](resources/THIRD_PARTY_NOTICES.md)：随应用分发的组件许可。
