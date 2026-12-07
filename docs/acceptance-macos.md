# macOS 测试记录

[返回项目首页](../README.md) · [开发与构建](development.md)

## 已执行：2026-12-07

环境：Apple Silicon arm64、Darwin 25.4.0、Go 1.27.3、MyGo v0.11.1；应用版本 0.3.23。

| 检查 | 结果与范围 |
| --- | --- |
| `go test ./...` | 全部通过 |
| `go test -race ./...` | 全部通过 |
| `go vet ./...` | 通过 |
| `go tool mygo build -platform darwin/arm64` | 生成 `.app` 与 `.dmg` |
| `codesign --verify --deep --strict --verbose=2 dist/darwin-arm64/GrabVault.app` | 通过；构建使用 ad hoc 签名 |
| 打包应用启动与退出 | 成功加载包内 SQLite 运行库，完成本地历史与桌面初始化，退出事件循环无错误 |
| 原生桌面集成测试 | 托盘对象创建、全局快捷键注册、记录并选中新内容、复制后隐藏并释放窗口、后台继续记录、重新打开与选中最新记录、设置窗口打开及关闭均通过 |
| 菜单栏图标点击 | 通过原生 NSStatusBarButton 的 `performClick:` 验证隐藏、最小化、渲染窗口已释放三种状态下重新打开并获得焦点；刷新菜单后仍生效，连续点击保持显示 |
| 程序坞重新打开 | 原生 `applicationShouldHandleReopen:hasVisibleWindows:` 入口验证隐藏、最小化、渲染窗口已释放、设置窗口仍显示四种状态；修复前隐藏场景超时，接入 `OnActivate` 后全部通过 |
| 已安装应用重新打开 | `/Applications/GrabVault.app` 切到 Finder 后等待 3 秒，系统窗口列表确认历史不在屏幕上；通过 LaunchServices 重新打开后，同一进程收到 reopen 事件并出现 982 × 668 的历史窗口 |
| 系统剪贴板集成测试 | 中文多行文字、PNG 尺寸及像素、多项文件与文件夹路径读写、变更通知均通过；已恢复测试前的剪贴板 |
| 显示器像素与图像转换 | 1×、1.5×、2× 坐标换算、负坐标与工作区域测试通过；CGImage 转 RGBA 的色彩通道与上下方向测试通过 |
| macOS 截图与 OCR 集成测试 | 使用合成屏幕验证原生覆盖窗口完整覆盖显示器、选区保留物理像素、矩形标注、PNG 复制、真实 Vision 侧栏与文字复制、取消后窗口恢复；通过普通运行及竞态检测 |
| Apple Vision OCR | 浅色、深色、小字号、4K 图片的中英文识别及空白图像测试通过；识别在独立子进程中运行 |
| 真实屏幕内容采集 | 已尝试；macOS 未授予测试进程屏幕录制权限，返回明确的权限设置提示，待授权后复测 |

集成测试入口为 [desktop_darwin_test.go](../internal/app/desktop_darwin_test.go)、[截图测试](../internal/capture/native_darwin_test.go) 和 [Vision 测试](../internal/ocr/vision_darwin_test.go)。桌面流程使用临时数据库与内存剪贴板；系统剪贴板测试需显式设置 `GRABVAULT_TEST_SYSTEM_CLIPBOARD=1`，真实采集测试需设置 `GRABVAULT_TEST_SCREEN_CAPTURE=1`，运行方式见开发文档。

启动时发现 MyGo 提示缺少其内置字符串的 `zh-Hans` 翻译导入；当前未阻止启动，原生对话框的内置文案仍可能使用英文。

## 已知功能边界

- macOS 14+ 已实现 ScreenCaptureKit 屏幕采集、显示器枚举、覆盖窗口定位及 Apple Vision OCR。真实采集受系统屏幕录制权限控制；本次尚未完成获授权后的真实桌面验收。
- Retina 与多屏分别通过显示器 ID 定位窗口；混合缩放的真实多屏环境仍需人工检查。
- 已接入机密剪贴板标记与变更序号检测，标记检测行为尚未单独验收。
- 本次未验证 Intel Mac 运行、Developer ID 签名、公证与其他机器上的 Gatekeeper 首次打开行为。

## 待人工验收

- 从 Finder 打开 `.app`；从 DMG 拖入“应用程序”后再次启动。
- 授予 GrabVault 屏幕录制权限后，确认区域和全屏截图、菜单栏与 Dock 对齐、PNG 保存和 OCR；拒绝权限时应保留历史窗口并显示提示。应用与终端测试进程可能需要分别授权。
- 从其他应用复制文字、图片及 Finder 文件，再从 GrabVault 复制并粘贴回目标应用。
- 实际点击菜单栏图标及菜单项，使用默认和自定义全局快捷键唤起历史，检查快捷键冲突反馈。
- 检查切换到其他应用后的自动隐藏、窗口焦点、中文输入法、深浅主题、系统语言及多显示器缩放。
- 检查退出重启后的数据保留、登录启动、睡眠唤醒与重复启动。

自动测试中的快捷键检查只验证注册返回成功；菜单栏左键通过原生按钮动作验证，真实鼠标单击、双击、右键及 Control 点击菜单仍需人工验收。

实现参考：[Apple ScreenCaptureKit](https://developer.apple.com/documentation/ScreenCaptureKit)、[VNRecognizeTextRequest](https://developer.apple.com/documentation/vision/vnrecognizetextrequest)。
