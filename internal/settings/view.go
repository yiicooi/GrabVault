package settings

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) tr(text string) string {
	language := a.draft.Language
	if language == "" {
		language = "zh-Hans"
	}
	if language == "system" {
		language = l10n.Language()
		if mygo.App.IsReady() {
			language = l10n.Preferred(mygo.App.PreferredLanguages())

		}
	}
	return l10n.Tr(language, text)
}
func (a *Controller) view() {
	a.state.Mount()
	c0 := ui.Current()
	uikit.Dynamic(&a.state, func() string {
		return a.draft.Theme + "|" + a.draft.Language + "|" + strconv.FormatBool(c0.Theme().Dark) + "|" + l10n.Language()
	}, func() {
		c := ui.Current()
		dark := c.Theme().Dark
		if a.draft.Theme == "light" {
			dark = false
		}
		if a.draft.Theme == "dark" {
			dark = true
		}
		t := uikit.PanelTheme(dark)

		ui.Themed(t).Style(s.Direction(s.Vertical), s.Width(s.Fill), s.Height(s.Fill), s.Background(t.Background), s.Padding(20), s.Gap(14)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				uikit.BrandIcon(30)
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text(a.tr("设置")).Style(s.FontSize(18), s.FontWeight(650))
					ui.Text(a.tr("让 GrabVault 更适合你的工作习惯")).Style(s.FontSize(11), s.TextColor(t.TextMuted))
				})
				ui.Spacer()
				ui.Text("v"+a.config.Version).Label(a.tr("当前版本")).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.NoShrink(true))
			})
			ui.Row().Style(s.Gap(4), s.Padding(4), s.Radius(10), s.Background(t.SurfaceHover)).Children(func() {
				for _, tab := range []struct{ key, label, name string }{{"", "常规", "常规设置"}, {"shortcuts", "快捷键", "快捷键设置"}, {"history", "历史与存储", "历史设置"}, {"capture", "截图", "截图设置"}, {"about", "关于", "关于与更新"}} {
					button := ui.Button(a.tr(tab.label)).Key(tab.key).Label(a.tr(tab.name)).Tooltip(a.tr(tab.label)).Disabled(func() bool {
						a.state.Track()
						return a.updateInstalling
					}).Style(s.FontSize(12), s.Height(32), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 5, 0, 5), s.BorderWidth(0), s.BorderColor(t.Border), s.Radius(7), s.TextColor(t.TextMuted))
					button.Style(s.Dynamic(func() s.Attr {
						a.state.Track()
						if a.section == tab.key {
							return s.Of(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Accent), s.FontWeight(600))
						}
						return s.Background(s.Transparent)
					}))
					button.OnClick(func() {
						defer a.state.Refresh()
						a.stopRecording(false)
						a.section = tab.key
					})
				}
			})
			ui.ScrollView().Key(a.section).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 8, 0, 0)).Children(func() { a.form() })
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { a.state.Track(); return a.tr(a.status) }).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.MaxLines(2), s.Grow(1), s.MinWidth(0))
				ui.Button(a.tr("关闭")).Disabled(func() bool {
					a.state.Track()
					return a.saving || a.updateInstalling
				}).OnClick(func() {
					defer a.state.Refresh()
					a.stopRecording(false)
					if a.win != nil {
						a.win.Close()
					}
				})
				ui.PrimaryButton(a.tr("保存设置")).Disabled(func() bool {
					a.state.Track()
					return a.Busy() || a.recording != ""
				}).OnClick(func() {
					defer a.state.Refresh()
					a.save()
				})
			})
		})

	})
}
func (a *Controller) card(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(12), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(a.tr(title)).Style(s.FontSize(13), s.FontWeight(650))
		body()
	})
}
func (a *Controller) hint(text string) {
	ui.Text(a.tr(text)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
}
func (a *Controller) choices(title string, value *string, choices []struct{ value, label string }) {
	ui.Dynamic(func() {
		a.state.Track()
		ui.Column().Style(s.Gap(7), s.Width(s.Fill)).Children(func() {
			ui.Text(a.tr(title)).Style(s.FontSize(12))
			ui.Row().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
				for _, choice := range choices {
					button := ui.Button(a.tr(choice.label)).Key(choice.value).Label(a.tr(title+"："+choice.label)).Style(s.FontSize(12), s.Height(32), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 6, 0, 6), s.Radius(8)).Disabled(func() bool {
						a.state.Track()
						return a.saving || a.updateInstalling
					})
					selected := *value
					if selected == "" {
						selected = "system"
						if title == "语言" {
							selected = "zh-Hans"
						}
					}
					active := selected == choice.value
					if active {
						button.Style(s.Background(s.Palette.Accent.Alpha(.13))).Style(s.BorderWidth(1), s.BorderColor(s.Palette.Accent)).Style(s.TextColor(s.Palette.Accent))
					}

					button.OnClick(func() {
						defer a.state.Refresh()
						if *value != choice.value {
							*value = choice.value
							a.changeAppearance()
						}
					})

				}
			})
		})

	})
}
func (a *Controller) form() {
	uikit.Dynamic(&a.state, func() string { return a.section }, func() {
		ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
			switch a.section {
			case "about":
				a.about()
			case "shortcuts":
				a.card("全局快捷键", func() {
					a.shortcutRow("history", "打开剪贴板历史", &a.draft.HistoryShortcut)
					ui.Divider()
					a.shortcutRow("capture", "区域截图", &a.draft.CaptureShortcut)
					a.hint("点击快捷键输入框，然后按下键盘组合键或鼠标按键。Esc 取消，15 秒后自动取消。")
					a.hint("支持中键、后退侧键、前进侧键；左键或右键需搭配修饰键。鼠标全局快捷键当前支持 Windows。")
				})
			case "history":
				a.card("历史与存储", func() {
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Text(a.tr("历史容量（MB）")).Style(s.FontSize(12), s.Grow(1))
						uikit.TextInput(&a.state, &a.limitInput).Label(a.tr("历史容量（MB）")).Style(s.Width(100)).Disabled(func() bool {
							a.state.Track()
							return a.saving || a.updateInstalling
						})
					})
					ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Text(a.tr("清理时保留最近（月）")).Style(s.FontSize(12), s.Grow(1))
						uikit.TextInput(&a.state, &a.settingsMonths).Label(a.tr("默认保留月份")).Style(s.Width(100)).Disabled(func() bool {
							a.state.Track()
							return a.saving || a.updateInstalling
						})
					})
					a.hint("空间不足时提示，由你确认按月份清理。有备注、已收藏或已置顶的内容不会被批量清理。")
					ui.Text(a.config.Directory).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button(a.tr("打开数据目录")).Style(s.FontSize(12)).OnClick(func() {
							defer a.state.Refresh()
							a.config.Task(func() {
								err := mygo.Shell.OpenPath(a.config.Directory)
								a.config.Update(func() { defer a.state.Refresh(); a.report(err) })
							})
						})
						ui.Button(a.tr("按月份清理…")).Style(s.FontSize(12)).OnClick(func() {
							defer a.state.Refresh()
							a.config.OpenCleanup()
						})
					})
					a.hint("剪贴板历史保存在本机，普通存储，不加密。")
				})
			case "capture":
				a.card("截图与标注", func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(a.tr("截图默认粗细")).Style(s.FontSize(12), s.Grow(1))
						if a.annotationWidthInput == "" {
							a.annotationWidthInput = strconv.Itoa(a.draft.DefaultAnnotationWidth)
						}
						uikit.Select(&a.state, &a.annotationWidthInput, uikit.AnnotationWidths).Key("default-annotation-width").Label(a.tr("截图默认粗细选项")).Style(s.Width(90)).Disabled(func() bool {
							a.state.Track()
							return a.saving || a.updateInstalling
						}).OnChange(func() {
							defer a.state.Refresh()
							a.draft.DefaultAnnotationWidth, _ = strconv.Atoi(a.annotationWidthInput)
						})

					})
					a.hint("3–16 · 保存后用于新截图")
					uikit.Checkbox(&a.state, &a.draft.HideMainOnCapture, a.tr("截图时隐藏主界面")).Disabled(func() bool {
						a.state.Track()
						return a.saving || a.updateInstalling
					})
					a.hint("关闭后，主界面可一起截入图片；截图结束或取消后会恢复原来的显示状态。")
					uikit.Checkbox(&a.state, &a.draft.CloseEditorAfterCopy, a.tr("复制截图后关闭编辑器")).Disabled(func() bool {
						a.state.Track()
						return a.saving || a.updateInstalling
					})
					a.hint("关闭后可继续编辑和复制。另存图片始终保留编辑界面。")
				})
			default:
				a.card("外观与语言", func() {
					a.choices("主题", &a.draft.Theme, []struct{ value, label string }{{"system", "跟随系统"}, {"light", "浅色"}, {"dark", "深色"}})
					a.choices("语言", &a.draft.Language, []struct{ value, label string }{{"system", "跟随系统"}, {"zh-Hans", "简体中文"}, {"en", "English"}})
					a.hint("主题和语言立即生效并自动保存。")
				})
				a.card("窗口与启动", func() {
					uikit.Checkbox(&a.state, &a.draft.HideOnBlur, a.tr("失焦自动隐藏")).Disabled(func() bool {
						a.state.Track()
						return a.saving || a.updateInstalling
					})
					a.hint("切换到其他应用时收起历史窗口；关闭后可保持展开，方便整理记录。")
					uikit.Checkbox(&a.state, &a.startup, a.tr("随系统启动")).OnChange(func() {
						defer a.state.Refresh()
						if err := mygo.App.SetOpenAtLogin(a.startup); err != nil {
							a.startup = !a.startup
							a.report(err)
						}
					})

				})
			}
		})

	})
}

// Keep the native window title in sync with the selected language.
func (a *Controller) RefreshTitle() {
	defer a.state.Refresh()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.SetTitle(strings.ReplaceAll(a.tr("GrabVault · 设置"), "\n", " "))
	}
}
