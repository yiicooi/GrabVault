# 开发与构建

[返回项目首页](../README.md) · [模块结构](architecture.md) · [Windows 人工验收](acceptance.md)

## 环境

- Go 1.27.3 或更新版本，依赖清单见 [go.mod](../go.mod)。
- MyGo 固定为 v1.0.0-beta.4，使用 Go 原生 UI，无需 Node、Bun 或 WebView2。
- 应用和剪贴板适配使用 MyGo 的跨平台实现，已通过 Linux amd64、macOS amd64 和 arm64 编译；macOS arm64 已通过本机自动测试与原生桌面冒烟测试，完整范围见 [macOS 测试记录](acceptance-macos.md)。macOS Intel 与 Linux 的桌面行为仍待实机验证。
- 截图采集和选区窗口定位支持 Windows 和 macOS 14+；统一发布流程包含 Windows x64 安装版、便携版及 macOS Apple Silicon、Intel DMG。

首次运行需要下载 Go 依赖和对应平台的 MyGo 官方 SQLite 运行库；Windows 发布包包含 `Sqlitecore.dll`，终端用户运行时无需另行下载。Linux 桌面需安装 GTK 4.14 或更新版本；纯原生 UI 不需要 WebKitGTK。

MyGo 1.0 使用保留式、信号驱动的原生 UI。视图入口为 `func()`；`internal/uikit` 将控制器状态接到控件信号，异步结果在 UI 线程更新后通知绑定，结构变化使用 `ui.DynamicOn` / `ui.Show`，历史列表按记录 ID 保留行。`go tool mygo vet` 同时运行 Go vet 和原生 UI 检查。

迁移说明：[从 0.x 迁移](https://mygo.run/zh/blog/introducing-mygo-1-0-beta#从-0x-迁移) · [UI 迁移指南](https://mygo.run/zh/docs/ui/migration)。

## 本地运行

在项目根目录执行：

```sh
go mod download
go tool mygo dev
```

代码按功能组织：`app` 装配应用，`capture` 管理截图，`historyui` 管理历史界面，`settings` 管理设置，`clipboard` 管理剪贴板监听。存储、标注渲染和系统接口分别位于 `history`、`annotate`、`platform`。详细依赖见 [模块结构](architecture.md)。

## macOS 与 Linux 构建状态

以下命令已验证可编译应用二进制；它们不生成安装包，也不代表全部桌面功能已经验收。示例在 Linux/macOS shell 中运行：

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o build/platform-check/grabvault-linux-amd64 .
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o build/platform-check/grabvault-darwin-amd64 .
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o build/platform-check/grabvault-darwin-arm64 .
```

剪贴板读写、界面和存储使用共享代码；MyGo 提供三平台的剪贴板观察机制，Linux 上的观察能力取决于桌面是否暴露剪贴板所有权变化。托盘、快捷键和启动项等桌面行为也需要在目标环境中验证。

macOS 的 [截图适配](../internal/platform/desktop_darwin.go) 使用 ScreenCaptureKit，截图保留显示器物理像素，覆盖窗口按 AppKit 点坐标定位；工作区域用于避开菜单栏和 Dock。首次使用需用户授权屏幕录制。Linux 等其他平台的 [截图适配](../internal/platform/desktop_other.go) 仍返回不支持错误。

### macOS 本机打包与桌面测试

在 macOS 的图形登录会话中执行：

```sh
go tool mygo build -platform darwin/arm64
go test -tags integration -p 1 ./internal/app -run '^TestMacOS' -count=1 -v -timeout 90s
go test -tags integration -p 1 ./internal/ocr ./internal/capture -run '^TestMac' -count=1 -v -timeout 120s
```

打包输出为 `dist/darwin-arm64/GrabVault.app` 和带版本号的 `.dmg`，默认使用本机临时签名（ad hoc）；这不代表已完成 Developer ID 签名和公证。Intel 构建目标为 `darwin/amd64`。

macOS OCR 使用 Apple Vision，无需 C++、模型文件或单独的工作进程资源。主程序通过 `--grabvault-ocr` 进入独立 OCR 子进程，从标准输入读取 PNG、向标准输出返回 JSON；该入口在单实例锁、数据库和桌面初始化之前处理。沿用 30 秒超时、单任务限制与取消后终止进程的行为。测试使用浅色、深色、小字号、4K 和空白图片；截图桌面测试使用合成画面验证选区、原生覆盖窗口、标注、PNG 复制及真实 Vision 侧栏。

真实屏幕采集需先完成 macOS 授权；以下测试仅在内存中检查当前屏幕的像素尺寸，不保存或上传截图：

```sh
GRABVAULT_TEST_SCREEN_CAPTURE=1 go test -tags integration -p 1 ./internal/capture -run '^TestMacOSRealScreenCapture$' -count=1 -v -timeout 90s
```

系统可能分别管理应用和终端测试进程的屏幕录制权限；仅授权 GrabVault 不代表终端测试进程也已获授权。

桌面测试使用临时数据库与内存剪贴板，覆盖托盘、快捷键注册、历史窗口释放与重建、后台记录和设置窗口。真实系统剪贴板测试默认跳过；以下命令会临时写入合成文字、PNG、文件及文件夹路径，并在结束后恢复原有剪贴板表示。运行期间请勿复制其他内容，并先退出正式应用，避免它记录测试数据。

```sh
GRABVAULT_TEST_SYSTEM_CLIPBOARD=1 go test -tags integration -p 1 ./internal/app -run '^TestMacOS' -count=1 -v -timeout 90s
```

测试结果与仍需人工验收的项目见 [macOS 测试记录](acceptance-macos.md)。

### macOS 自动构建

[macOS build 工作流](../.github/workflows/build-macos.yml) 在推送 `main`、提交面向 `main` 的 PR 或手动运行时触发。在 [Actions → macOS build](https://github.com/yiicooi/GrabVault/actions/workflows/build-macos.yml) 打开一次成功运行，从 **Artifacts** 下载：

| 构建附件 | 内容 |
| --- | --- |
| `GrabVault-macOS-arm64` | `GrabVault-macOS-arm64.dmg`、`SHA256SUMS-macos-arm64.txt`，适用于 Apple Silicon |
| `GrabVault-macOS-amd64` | `GrabVault-macOS-amd64.dmg`、`SHA256SUMS-macos-amd64.txt`，适用于 Intel |

附件保留 30 天，下载 Actions 附件需登录 GitHub。每种架构分别使用对应架构的 macOS 15 runner，执行普通测试、竞态检测、静态检查、真实 Apple Vision 测试、MyGo 打包、签名及应用和 SQLite 运行库架构检查，最后验证打包后的 OCR 子进程。流程不采集 runner 桌面、不改写系统剪贴板；窗口焦点、菜单栏和 Dock 的原生桌面测试仍在本机运行。

本地执行与 CI 相同的脚本：

```sh
./scripts/build-macos.sh arm64
# Intel 机器默认运行本机 amd64，也可在 Mac 上交叉打包：
./scripts/build-macos.sh amd64
```

下载文件位于 `dist/macos-release-<架构>/`。跨架构运行脚本时，Go 和 Vision 测试使用当前主机架构，跳过目标架构的打包后 OCR 子进程测试；CI 的两台 runner 均执行本机验证。

单独运行此流程时生成 Actions 构建附件。推送版本标签或手动运行 [Release](../.github/workflows/release.yml) 时，统一发布流程复用这两个 macOS 构建任务，并等待 Windows 构建成功后一起公开 GitHub Release。macOS 包使用 ad hoc 签名；正式分发所需的 Developer ID 证书和公证凭据尚未配置。

## Windows 发布构建

在项目根目录的 PowerShell 中运行：

```powershell
./scripts/build-windows.ps1
```

脚本依次执行普通测试、静态检查、MyGo Windows 构建和便携包打包。版本号来自 [mygo.json](../mygo.json)；更新版本时同步应用运行时版本和发布包说明。

输出位于 `dist/windows-amd64/`：

| 文件 | 用途 |
| --- | --- |
| `GrabVault.exe` | 应用程序 |
| `Sqlitecore.dll` | SQLite 运行库 |
| `grabvault-setup-<版本>-amd64.exe` | 安装包 |
| `grabvault-portable-<版本>-amd64.zip` | 便携包 |
| `SHA256SUMS.txt` | 应用、运行库和发布包的 SHA-256 校验值 |
| `README.txt`、图标、许可文件 | 随包分发的说明和资源 |

`build/`、`dist/` 与 MyGo 缓存由 `.gitignore` 排除。发布包上传到 GitHub Releases，源码中仅保留构建与发布流程。

MyGo 在 Windows 上按需下载 NSIS。仅生成便携版时可运行：

```powershell
./scripts/build-windows.ps1 -SkipInstaller
```

便携版需保留 `GrabVault.exe`、`Sqlitecore.dll` 和完整 `ocr` 目录在同一目录。程序数据位于用户的 `%LOCALAPPDATA%\GrabVault\`，不在构建目录中。

### 构建本地 OCR

Windows 发布构建另需 Visual Studio 的“使用 C++ 的桌面开发”x64 工具链（包含可再发行文件）和 CMake 3.24+。可使用 Visual Studio 附带的 CMake。构建脚本先准备 OCR，再调用 MyGo，使安装包与便携包均包含它。

```powershell
./scripts/build-ocr.ps1
go tool mygo dev
```

首次构建下载约 300 MB 的依赖；后续复用 `build/ocr-deps/` 缓存并检查 SHA-256。模型、字典、ONNX Runtime 1.32.0、OpenCV 4.12.0、Clipper2 1.5.4 的来源和摘要固定在 `cmd/ocr-assets/dependencies.json`。模型来自官方 PaddlePaddle PP-OCRv6 small ONNX 仓库，字典与模型配套；不使用 RapidOCR。

生成的 `resources/windows-amd64/ocr/` 不提交 Git。它包含原生工作进程、检测/识别模型、字典、运行库、许可及 `manifest.json`；MyGo 自动将此平台目录合并到 Windows 发布包。便携包生成前和每次识别前均校验清单，缺失或损坏时报告错误，不在运行时下载。Go 主程序仍可用 `CGO_ENABLED=0` 构建；仅开发和 CI 需要 C++ 工具链。

OCR 使用 CPU，检测最长边上限 2048 像素，识别行高 48 像素；检测阈值 0.2、框阈值 0.45、扩张系数 1.4，识别宽度上限 3200。模型线程上限 4，每个任务独立进程，整体超时 30 秒。大图会在检测阶段缩放，原始选区和截图导出分辨率不变。

真实模型冒烟测试使用合成图片，不读取桌面或系统剪贴板：

```powershell
$env:GRABVAULT_OCR_BUNDLE = (Resolve-Path resources/windows-amd64/ocr).Path
go test ./internal/ocr -run '^TestNative' -count=1 -v
Remove-Item Env:GRABVAULT_OCR_BUNDLE
```

Windows 构建脚本自动执行该测试。普通 Go 测试不需要模型或 C++ 工具链，覆盖工作进程通信、取消、超时、资源损坏和界面逻辑。桌面集成测试中的 `TestWindowsOCR*` 使用替代引擎验证侧栏不创建新窗口、截图保持显示、取消和复制关闭。

Windows OCR 工作进程按绝对路径加载随包的 `onnxruntime.dll`，检查 API 版本后再初始化识别引擎，不使用按 DLL 名称解析的静态导入。构建脚本另外生成不随包分发的测试 DLL，并通过 `GRABVAULT_OCR_TEST_RUNTIME` 运行版本冲突回归测试：其他搜索目录中的同名旧 DLL 不影响识别，组件缺失或 API 不兼容会返回结构化错误。

Windows 托盘由 MyGo v1.0.0-beta.4 统一管理：检查 `NIM_ADD` 返回值，失败后保持未注册状态，并在 `TaskbarCreated` 后重试所有非临时图标。应用不轮询、不自行注册第二份图标，也不根据空的 `Bounds` 判断注册失败。托盘在数据库加载之前创建；存储未就绪时只开放历史窗口和退出，其他菜单暂不可用。Windows 发布脚本执行上游 `TestTrayRefused` 验证失败状态；原生集成测试向本测试进程发送 `TaskbarCreated` 验证立即恢复及设置焦点，不重启 Explorer。文件日志优先写入，Windows GUI 没有可用标准错误句柄时也应记录。

与官方 Python 处理流程对照仅用于开发，可在独立 Python 环境安装 `paddleocr==3.7.0` 和 `onnxruntime==1.32.0`，然后执行：

```sh
python native/ocr/verify.py resources/windows-amd64/ocr
```

脚本复用官方 PaddleX 的预处理、DB 后处理、排序、裁剪及 CTC 解码，使用同一份本地 ONNX 模型；不下载模型。报告写入 `build/ocr-verification.json`。非 Windows 可使用 `go run ./cmd/ocr-assets -platform linux/amd64 -out build/ocr-linux` 准备验证依赖，再通过 CMake 构建相同工作进程；该验证方式不代表 Linux 截图功能已实现。

## 发布到 GitHub Releases

项目仓库为 [yiicooi/GrabVault](https://github.com/yiicooi/GrabVault)，统一发布流程见 [Release](../.github/workflows/release.yml)。

可以进入 **Actions → Release → Run workflow**，或推送版本标签触发。流程读取 `mygo.json` 的版本号，在 Windows 和两种架构的 macOS runner 上构建并测试。三个平台任务全部成功后，发布任务合并附件、检查所有 SHA-256 清单，在草稿中上传七个文件，最后公开对应的 `v<版本>` Release。仅发布任务持有 `contents: write`；使用仓库自带的 `GITHUB_TOKEN`，无需在源码中保存个人访问令牌。

后续发布时，先同步 `mygo.json`、应用运行时版本和发布说明，再提交更改并推送相应版本标签；也可以再次手动运行流程。标签中的版本必须与 `mygo.json` 一致，已经发布的版本不会被覆盖。

```powershell
$version = (Get-Content -LiteralPath mygo.json -Raw | ConvertFrom-Json).version
git tag "v$version"
git push origin "v$version"
```

在 Windows 本地生成与自动发布流程相同的附件：

```powershell
./scripts/build-windows.ps1 -PrepareRelease
```

也可以直接整理已经构建的发布文件：

```sh
go run ./cmd/package -release-dir dist/windows-release
```

公开下载附件位于 `dist/windows-release/`：

| 附件 | 下载入口 |
| --- | --- |
| `GrabVault-Setup-x64.exe` | [最新版安装包](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Setup-x64.exe) |
| `GrabVault-Portable-x64.zip` | [最新版便携包](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-Portable-x64.zip) |
| `SHA256SUMS.txt` | [两份下载文件的校验值](https://github.com/yiicooi/GrabVault/releases/latest/download/SHA256SUMS.txt) |
| `GrabVault-macOS-arm64.dmg` | [Apple Silicon 安装镜像](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-macOS-arm64.dmg) |
| `GrabVault-macOS-amd64.dmg` | [Intel 安装镜像](https://github.com/yiicooi/GrabVault/releases/latest/download/GrabVault-macOS-amd64.dmg) |
| `SHA256SUMS-macos-arm64.txt` | [Apple Silicon 校验值](https://github.com/yiicooi/GrabVault/releases/latest/download/SHA256SUMS-macos-arm64.txt) |
| `SHA256SUMS-macos-amd64.txt` | [Intel 校验值](https://github.com/yiicooi/GrabVault/releases/latest/download/SHA256SUMS-macos-amd64.txt) |

macOS 附件本地位于 `dist/macos-release-<架构>/`。稳定的附件名让 README 下载链接无需随版本更改。版本标签仍区分每次发布；本地原始打包文件继续保留版本号。发布前运行 `python3 -m unittest discover -s scripts/tests -v` 验证缺件、损坏、已有公开版本、错误草稿和上传失败不会导致不完整的 Release 被公开。

## 从其他系统交叉编译

在项目根目录执行：

```sh
go test ./...
go tool mygo vet
go tool mygo build -platform windows/amd64
go run ./cmd/package
```

生成安装包需要安装 NSIS，并让 `makensis` 在 PATH 中；没有 NSIS 时，MyGo 会跳过安装程序。

若目录中没有可用的 Git 元数据而构建报错，可为构建命令设置 `GOFLAGS=-buildvcs=false`。Windows 构建脚本已经处理此选项。

## 图标生成

主界面标识、窗口标题栏与任务栏、托盘和安装包共用红色剪刀与复制纸张组合图标。几何源文件为 [internal/branding/icon.go](../internal/branding/icon.go)，发布 PNG 为 [resources/icon.png](../resources/icon.png)，`mygo.json` 显式指定该打包图标。[uikit/branding.go](../internal/uikit/branding.go) 为界面和运行时窗口提供同源图标，因此直接 `go run` 的窗口也有正确标识。

修改几何代码后，重新生成图标并构建应用：

```sh
go generate ./...
```

生成其他尺寸以检查托盘中的辨识度：

```sh
go run ./cmd/icon -size 32 -out build/icon-tray-32.png
go run ./cmd/icon -size 256 -out build/icon-preview.png
```

`resources/icon.png` 是随源码保留的发布资源，`build/` 中的预览属于生成产物。

## 自动测试与静态检查

```sh
go test ./...
go test -race ./...
go tool mygo vet
```

在 Linux 或 macOS 上准备 Windows 版本时，还需检查 Windows 专用文件：

```sh
GOOS=windows GOARCH=amd64 go vet . ./cmd/... ./internal/...
```

该命令覆盖应用源码，排除本地 `build/` 中的临时测试夹具。Windows 发布流程仍运行完整的 `go tool mygo vet`；Windows 普通测试还会通过原生回调验证鼠标事件指针的参数传递与松开后触发动作的行为。

普通测试覆盖数据库迁移、内容分类、搜索与分页、收藏及备注、清理保护、标注导出、透明文字输入与拖动、窗口布局，以及设置保存失败时的快捷键回滚。

普通 Windows 测试还会在临时目录运行更新助手子进程，验证便携版替换、保留用户文件和重启；发布构建再检查完整应用复制到无资源目录后能进入更新助手模式。可用 `GRABVAULT_CHECK_RELEASE_METADATA=1 go test ./internal/update -run TestOfficialReleaseMetadata -count=1` 手动验证官方发布元数据，该检查不下载更新包。

默认测试不打开原生桌面窗口。界面测试通过 MyGo 的测试环境运行，数据库测试使用临时目录。

## Windows 桌面集成测试

在具备真实 Windows 桌面的环境运行：

```powershell
go test -tags integration -p 1 ./internal/platform ./internal/historyui ./internal/capture ./internal/app -run TestWindows -v -timeout 90s
```

- `platform`：显示器采集与物理坐标。
- `historyui`：原生备注、收藏和删除确认。
- `capture`：选区、标注、复制、PNG 导出和窗口恢复。
- `app`：历史监听、托盘、失焦自动隐藏开关、历史与设置的焦点切换、隐藏历史的独立释放、休眠恢复与跨模块刷新。

每个原生界面测试包启动独立的 MyGo 事件循环。`-p 1` 让它们依次运行，避免多个测试进程争用窗口焦点。测试使用临时数据库、内存剪贴板和合成画面，不修改系统剪贴板；平台采集测试在内存中验证真实采集，可见性测试仅读取本程序测试窗口内的 80×80 区域，不保存或上传图像。

交叉编译测试程序后，将发布包中的 `Sqlitecore.dll` 放在测试程序旁。Linux 上的测试与交叉编译可以检查逻辑、界面布局和链接，不能替代 Windows 桌面测试。多屏混合缩放、快捷键冲突和开机启动的检查见 [人工验收](acceptance.md)。

截图准备使用平台层的 DWM 同步：先隐藏需要隐藏的窗口，再等待桌面呈现完成。实现见 [desktop_windows.go](../internal/platform/desktop_windows.go)。

## 生成界面预览

在项目根目录的 PowerShell 中指定绝对输出路径，并禁用测试结果缓存：

```powershell
$env:GRABVAULT_PREVIEW_DIR = Join-Path (Get-Location) "build/previews"
go test ./internal/historyui ./internal/capture ./internal/settings -count=1
Remove-Item Env:GRABVAULT_PREVIEW_DIR
```

预览集中输出到项目根目录的 `build/previews/`，由 Git 忽略。选用的文档配图保存在 `docs/images/`。

历史版本的内存采样结果与诊断方法见 [内存验证](memory.md)。第三方组件许可见 [许可说明](../resources/THIRD_PARTY_NOTICES.md)。
