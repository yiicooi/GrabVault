package settings

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) tr(c *ui.Context, text string) string {
	language := a.draft.Language
	if language == "" {
		language = "zh-Hans"
	}
	if language == "system" {
		language = l10n.Language()
		if mygo.App.IsReady() {
			language = l10n.Preferred(mygo.App.PreferredLanguages())
		} else if c != nil {
			language = c.Locale()
		}
	}
	return l10n.Tr(language, text)
}
func (a *Controller) view(c *ui.Context) {
	dark := c.Theme().Dark
	if a.draft.Theme == "light" {
		dark = false
	}
	if a.draft.Theme == "dark" {
		dark = true
	}
	t := uikit.PanelTheme(dark)
	if a.recording != "" {
		c.After(250 * time.Millisecond)
		if !c.Now().Before(a.recordUntil) {
			a.stopRecording(false)
		}
	}
	ui.Themed(c, t).Column().Fill().Background(t.Background).Padding(20).Gap(14).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			uikit.BrandIcon(c, 30)
			ui.Column(c).Gap(3).Children(func() {
				ui.Text(c, a.tr(c, "设置")).FontSize(18).FontWeight(650)
				ui.Text(c, a.tr(c, "让 GrabVault 更适合你的工作习惯")).FontSize(11).TextColor(t.TextMuted)
			})
			ui.Spacer(c)
			ui.Text(c, "v"+a.config.Version).Label(a.tr(c, "当前版本")).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		})
		ui.Row(c).Gap(4).Padding(4).Radius(10).Background(t.SurfaceHover).Children(func() {
			for _, tab := range []struct{ key, label, name string }{{"", "常规", "常规设置"}, {"shortcuts", "快捷键", "快捷键设置"}, {"history", "历史与存储", "历史设置"}, {"capture", "截图", "截图设置"}, {"about", "关于", "关于与更新"}} {
				button := ui.Button(c.Key(tab.key), a.tr(c, tab.label)).Label(a.tr(c, tab.name)).Tooltip(a.tr(c, tab.label)).Disabled(a.updateInstalling).FontSize(12).Height(32).Grow(1).Basis(0).MinWidth(0).PaddingX(5).Border(0, t.Border).Radius(7).TextColor(t.TextMuted)
				if a.section == tab.key {
					button.Background(t.Surface).TextColor(t.Accent).FontWeight(600)
				} else {
					button.Background(ui.Transparent)
				}
				if button.Clicked() {
					a.stopRecording(false)
					a.section = tab.key
				}
			}
		})
		ui.Scroll(c.Key(a.section)).Grow(1).FillWidth().MinHeight(0).Padding(0, 8, 0, 0).Children(func() { a.form(c) })
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.tr(c, a.status)).FontSize(11).TextColor(t.TextMuted).MaxLines(2).Grow(1).MinWidth(0)
			if ui.Button(c, a.tr(c, "关闭")).Disabled(a.saving || a.updateInstalling).Clicked() {
				a.stopRecording(false)
				if a.win != nil {
					a.win.Close()
				}
			}
			if ui.PrimaryButton(c, a.tr(c, "保存设置")).Disabled(a.Busy() || a.recording != "").Clicked() {
				a.save()
			}
		})
	})
}
func (a *Controller) card(c *ui.Context, title string, body func()) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(14).Gap(12).Radius(12).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, a.tr(c, title)).FontSize(13).FontWeight(650)
		body()
	})
}
func (a *Controller) hint(c *ui.Context, text string) {
	ui.Text(c, a.tr(c, text)).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(3)
}
func (a *Controller) choices(c *ui.Context, title string, value *string, choices []struct{ value, label string }) {
	ui.Column(c).Gap(7).FillWidth().Children(func() {
		ui.Text(c, a.tr(c, title)).FontSize(12)
		ui.Row(c).Gap(6).FillWidth().Children(func() {
			for _, choice := range choices {
				t := c.Theme()
				button := ui.Button(c.Key(choice.value), a.tr(c, choice.label)).Label(a.tr(c, title+"："+choice.label)).FontSize(12).Height(32).Grow(1).Basis(0).MinWidth(0).PaddingX(6).Radius(8).Disabled(a.saving || a.updateInstalling)
				selected := *value
				if selected == "" {
					selected = "system"
					if title == "语言" {
						selected = "zh-Hans"
					}
				}
				active := selected == choice.value
				if active {
					button.Background(t.Accent.Alpha(.13)).Border(1, t.Accent).TextColor(t.Accent)
				}
				if button.Clicked() && *value != choice.value {
					*value = choice.value
					a.changeAppearance()
				}
			}
		})
	})
}
func (a *Controller) form(c *ui.Context) {
	ui.Column(c).Gap(12).FillWidth().Children(func() {
		switch a.section {
		case "about":
			a.about(c)
		case "shortcuts":
			a.card(c, "全局快捷键", func() {
				a.shortcutRow(c, "history", "打开剪贴板历史", &a.draft.HistoryShortcut)
				ui.Divider(c)
				a.shortcutRow(c, "capture", "区域截图", &a.draft.CaptureShortcut)
				a.hint(c, "点击快捷键输入框，然后按下键盘组合键或鼠标按键。Esc 取消，15 秒后自动取消。")
				a.hint(c, "支持中键、后退侧键、前进侧键；左键或右键需搭配修饰键。鼠标全局快捷键当前支持 Windows。")
			})
		case "history":
			a.card(c, "历史与存储", func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tr(c, "历史容量（MB）")).FontSize(12).Grow(1)
					ui.TextInput(c, &a.limitInput).Label(a.tr(c, "历史容量（MB）")).Width(100).Disabled(a.saving || a.updateInstalling)
				})
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tr(c, "清理时保留最近（月）")).FontSize(12).Grow(1)
					ui.TextInput(c, &a.settingsMonths).Label(a.tr(c, "默认保留月份")).Width(100).Disabled(a.saving || a.updateInstalling)
				})
				a.hint(c, "空间不足时提示，由你确认按月份清理。有备注、已收藏或已置顶的内容不会被批量清理。")
				ui.Text(c, a.config.Directory).FontSize(11).TextColor(c.Theme().TextMuted).MaxLines(3)
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c, a.tr(c, "打开数据目录")).FontSize(12).Clicked() {
						a.config.Task(func() { err := mygo.Shell.OpenPath(a.config.Directory); a.config.Update(func() { a.report(err) }) })
					}
					if ui.Button(c, a.tr(c, "按月份清理…")).FontSize(12).Clicked() {
						a.config.OpenCleanup()
					}
				})
				a.hint(c, "剪贴板历史保存在本机，普通存储，不加密。")
			})
		case "capture":
			a.card(c, "截图与标注", func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.tr(c, "截图默认粗细")).FontSize(12).Grow(1)
					if a.annotationWidthInput == "" {
						a.annotationWidthInput = strconv.Itoa(a.draft.DefaultAnnotationWidth)
					}
					if ui.Select(c.Key("default-annotation-width"), &a.annotationWidthInput, uikit.AnnotationWidths).Label(a.tr(c, "截图默认粗细选项")).Width(90).Disabled(a.saving || a.updateInstalling).Changed() {
						a.draft.DefaultAnnotationWidth, _ = strconv.Atoi(a.annotationWidthInput)
					}
				})
				a.hint(c, "3–16 · 保存后用于新截图")
				ui.Checkbox(c, &a.draft.HideMainOnCapture, a.tr(c, "截图时隐藏主界面")).Disabled(a.saving || a.updateInstalling)
				a.hint(c, "关闭后，主界面可一起截入图片；截图结束或取消后会恢复原来的显示状态。")
				ui.Checkbox(c, &a.draft.CloseEditorAfterCopy, a.tr(c, "复制截图后关闭编辑器")).Disabled(a.saving || a.updateInstalling)
				a.hint(c, "关闭后可继续编辑和复制。另存图片始终保留编辑界面。")
			})
		default:
			a.card(c, "外观与语言", func() {
				a.choices(c, "主题", &a.draft.Theme, []struct{ value, label string }{{"system", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}})
				a.choices(c, "语言", &a.draft.Language, []struct{ value, label string }{{"system", "跟随系统"}, {"zh-Hans", "简体中文"}, {"en", "English"}})
				a.hint(c, "主题和语言立即生效并自动保存。")
			})
			a.card(c, "窗口与启动", func() {
				ui.Checkbox(c, &a.draft.HideOnBlur, a.tr(c, "失焦自动隐藏")).Disabled(a.saving || a.updateInstalling)
				a.hint(c, "切换到其他应用时收起历史窗口；关闭后可保持展开，方便整理记录。")
				if ui.Checkbox(c, &a.startup, a.tr(c, "随系统启动")).Changed() {
					if err := mygo.App.SetOpenAtLogin(a.startup); err != nil {
						a.startup = !a.startup
						a.report(err)
					}
				}
			})
		}
	})
}

// Keep the native window title in sync with the selected language.
func (a *Controller) RefreshTitle() {
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.SetTitle(strings.ReplaceAll(a.tr(nil, "GrabVault · 设置"), "\n", " "))
	}
}
