# 模块结构

GrabVault 按功能组织代码。`app` 负责应用装配和桌面生命周期，功能包各自拥有状态；功能之间通过回调交换结果。

```text
main.go
cmd/
├── icon/                  应用图标生成工具
└── package/               便携包与校验文件生成工具
internal/
├── app/                   启动、托盘、快捷键、窗口生命周期、功能装配
├── capture/               截图、选区、标注编辑、文字输入与移动、PNG 导出
├── historyui/             列表、搜索、分页、预览、记录操作、清理界面
├── settings/              设置窗口、草稿、验证、保存与快捷键回滚
├── clipboard/             系统剪贴板适配、事件监听、暂停与重试
├── history/               数据模型、SQLite、图片存储、分类与清理规则
├── codeinfo/              有界代码语言识别、Markdown 代码围栏处理
├── annotate/              标注模型、坐标换算与图片渲染
├── platform/              系统采集、窗口定位、文件替换等平台接口
├── ocr/                   本地工作进程、资源校验、超时与取消
├── uikit/                 共用按钮、图标、输入选项和格式化函数
├── branding/              应用图标
└── testutil/              仅供测试使用的共享夹具
resources/                 随应用发布的资源和第三方许可
native/ocr/                PP-OCRv6 small C++ CPU 推理工作进程
scripts/                   构建脚本
build/                     中间构建文件，忽略版本控制
dist/                     发布文件，忽略版本控制
```

## 依赖方向

```mermaid
flowchart TD
    App[app 应用装配] --> Capture[capture 截图]
    App --> HistoryUI[historyui 历史界面]
    App --> Settings[settings 设置]
    App --> Clipboard[clipboard 监听与适配]
    App --> History[history 存储与数据模型]
    Capture --> Annotate[annotate 标注渲染]
    Capture --> Platform[platform 系统接口]
    Capture --> History
    HistoryUI --> History
    Settings --> History
    Clipboard --> History
    Clipboard --> Platform
    Capture --> UI[uikit 共用界面组件]
    HistoryUI --> UI
    Settings --> UI
```

生产代码中，`capture`、`historyui` 和 `settings` 相互独立，也不导入 `app`。测试可以在各自包中访问私有状态；截图的 Windows 测试通过 `historyui` 的公开接口构造宿主窗口，用于验证恢复流程。

`history` 和 `historyui` 共用 `codeinfo` 的语言识别。高亮分词由 MyGo `ui/editor` 提供，在预览任务中生成浅色、深色的不可变文本片段；原始剪贴板字节不变。文件记录使用 JSON 路径列表存储在现有文本字段中，无需变更数据库结构；系统适配负责恢复原生文件格式，清理仅删除记录，不管理原文件。

## 状态与接口

| 模块 | 拥有的状态 | 对外连接 |
| --- | --- | --- |
| `app` | 应用上下文、任务组、窗口、托盘、已保存设置、模块实例 | 在 `features.go` 中注入依赖与回调 |
| `capture` | 冻结画面、选区、编辑文档、文字草稿、渲染及导出状态 | `Start`、`Cancel`、显示器变更通知、截图结果回调 |
| `historyui` | 搜索和筛选、分页窗口、选中记录、预览、备注及清理弹窗 | `View`、`Copied`、`Reload`、`Release` |
| `settings` | 设置窗口、可编辑草稿、输入值、保存状态 | 当前设置读取、保存成功通知、快捷键注册接口 |
| `clipboard` | 事件队列、监听订阅、暂停状态 | 只向存储写入内容，并报告结果 |
| `history` | 数据库、文件、容量约束、清理计划 | `HistoryStore`；截图和监听只依赖其中的写入能力 |

设置的持久化数据结构仍定义在 `history` 中，由存储统一读写；`settings` 包管理设置交互与保存流程。数据库格式、存储路径和升级迁移规则保持兼容。

各功能通过注入的 `Task` 提交工作任务，通过 `Update` 或窗口的 `Update` 回到 UI 线程。任务生命周期由应用的上下文与任务组管理；主历史窗口销毁后，后台监听仍可运行。

`app` 将 `ocr.Recognizer` 注入截图模块。截图模块复制当前原始选区，在当前截图窗口的右侧栏管理识别、编辑和复制状态，不创建新窗口。选区截图保持原始显示坐标，侧栏优先放在选区右侧，空间不足时停靠屏幕右边；独立编辑器使用左右并排布局。图片工具栏始终与侧栏并存，窄屏时调整面板位置避免遮挡；识别完成后释放忙碌状态，图片操作继续可用。改变选区会取消旧识别、清空旧结果并要求重新识别，标注不会影响原图识别。收起侧栏时取消任务并恢复画布焦点，迟到结果通过会话标识丢弃。`ocr` 校验随包清单，通过标准输入向原生工作进程发送 PNG，从标准输出读取 JSON；每次识别结束进程退出，模型不常驻主程序。原生工作进程使用 PP-OCRv6 small 和 ONNX Runtime CPU，支持中英文；非 Windows x64 的应用返回不支持提示。数据库结构不变。

## 跨功能流程

1. 剪贴板事件由 `clipboard.Monitor` 读取并写入存储，`app` 把结果交给 `historyui.Copied`。历史界面清空筛选、定位记录，隐藏时保留定位请求。
2. 截图模块生成 PNG，复制或另存，并按暂停状态决定是否写入历史。它通过结果回调通知 `app`，由应用触发历史刷新；截图模块不操作历史列表内部状态。
3. 设置保存先验证输入并注册快捷键，持久化成功后通知 `app` 更新当前设置。注册失败或保存失败会恢复原有快捷键。
4. 历史清理界面向存储提交用户确认的清理计划。成功保存保留月份后通过回调更新应用设置和设置草稿，随后请求监听器重新检查当前剪贴板。
5. 隐藏历史约两秒后，`app` 检查截图与设置是否仍需窗口，再调用 `historyui.Release` 取消过期读取并释放预览，销毁闲置窗口。再次打开时重新绑定窗口并加载历史。

## 验证

界面和行为测试与所属功能放在一起；应用协调测试留在 `app`。共享夹具位于 `testutil`，使用临时数据库和内存剪贴板。

普通测试、竞态检查、Windows 桌面集成测试及预览生成命令见 [开发与构建](development.md)。不同原生界面测试包需要依次运行，避免争用焦点；真实桌面行为的检查见 [Windows 人工验收](acceptance.md)。
