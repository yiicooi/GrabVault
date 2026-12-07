package historyui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) openCleanup() {
	defer a.state.Refresh()
	if a.config.Store == nil {
		return
	}
	monthsInput := strconv.Itoa(a.settings().KeepMonths)
	if a.config.CleanupMonths != nil {
		monthsInput = a.config.CleanupMonths()
	}
	if a.win != nil {
		a.config.Show()
	}
	a.cleanupOpen = true
	a.cleanupMessage = ""
	a.cleanupPlan = nil
	a.monthsInput = monthsInput
	if a.settings().KeepMonths < 1 {
		a.monthsInput = "3"
	}
	a.previewCleanup()
}

func (a *Controller) previewCleanup() {
	defer a.state.Refresh()
	a.cleanupVersion++
	version := a.cleanupVersion
	a.cleanupPlan = nil
	months, err := strconv.Atoi(strings.TrimSpace(a.monthsInput))
	if err != nil {
		a.cleanupMessage = "保留月份请输入 1 到 120"
		return
	}
	before, err := history.CleanupBefore(time.Now(), months)
	if err != nil {
		a.cleanupMessage = err.Error()
		return
	}
	a.cleanupMessage = "正在统计可清理的记录…"
	a.task(func() {
		plan, err := a.config.Store.PreviewCleanup(a.config.Context, before)
		a.update(func() {
			if version != a.cleanupVersion || !a.cleanupOpen {
				return
			}
			if err != nil {
				a.cleanupMessage = err.Error()
				return
			}
			a.cleanupPlan = &plan
			if len(plan.Candidates) == 0 {
				a.cleanupMessage = "没有符合条件的记录。可减少保留月份，或调大容量。"
			} else {
				a.cleanupMessage = fmt.Sprintf("可清理 %d 条，预计释放 %s", len(plan.Candidates), uikit.FormatBytes(plan.Bytes))
			}
		})
	})
}

func (a *Controller) requestCleanup() {
	defer a.state.Refresh()
	if a.cleanupBusy || a.cleanupPlan == nil || len(a.cleanupPlan.Candidates) == 0 {
		return
	}
	plan := *a.cleanupPlan
	months, err := strconv.Atoi(strings.TrimSpace(a.monthsInput))
	if err != nil {
		return
	}
	a.ask("确认批量清理？", fmt.Sprintf("清理最近使用早于 %s 的 %d 条记录，预计释放 %s。\n\n有备注、已收藏或已置顶的内容都会保留。删除后无法恢复。", plan.Before.Format("2006-01-02 15:04"), len(plan.Candidates), uikit.FormatBytes(plan.Bytes)), "确认清理", func() {
		a.cleanupBusy = true
		a.cleanupMessage = "正在清理已确认的记录…"
		settings := a.settings()
		settings.KeepMonths = months
		a.task(func() {
			result, err := a.config.Store.Cleanup(a.config.Context, plan)
			var settingsErr error
			if err == nil {
				settingsErr = a.config.Store.SaveSettings(a.config.Context, settings)
			}
			a.update(func() {
				a.cleanupBusy = false
				a.cleanupPlan = nil
				if err != nil {
					a.cleanupMessage = "清理失败：" + err.Error()
					a.report(err)
					a.reload(true)
					return
				}
				if settingsErr == nil {
					a.config.SettingsChanged(settings)
				} else {
					a.report(settingsErr)
				}
				a.capacityBlocked = false
				a.previewID = 0
				a.cleanupMessage = fmt.Sprintf("已清理 %d 条记录，释放约 %s。", result.Count, uikit.FormatBytes(result.Bytes))
				a.notice(a.cleanupMessage, false)
				a.reload(true)
				if !a.config.Paused() && a.config.RetryClipboard != nil {
					a.config.RetryClipboard()
				}
			})
		})
	})
}

func (a *Controller) cleanupView() {
	ui.Dialog(uikit.Bind(&a.state, &a.cleanupOpen), func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Background(s.Palette.Surface), s.Radius(12)).Children(func() {
			ui.Column().Style(s.Width(460), s.MaxWidth(s.Percent(100)), s.Gap(12)).Children(func() {
				ui.Text(l10n.T("按月份清理历史")).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(l10n.T("仅删除没有备注、没有收藏且没有置顶的旧记录。")).Style(s.MaxLines(2), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text(l10n.T("保留最近"))
					uikit.TextInput(&a.state, &a.monthsInput).Key("cleanup-months").Label(l10n.T("保留月份")).Style(s.Width(78)).Disabled(func() bool {
						a.state.Track()
						return a.cleanupBusy
					}).OnChange(func() {
						defer a.state.Refresh()
						a.previewCleanup()
					})

					ui.Text(l10n.T("个月"))
					for _, months := range []int{1, 3, 6, 12} {
						value := strconv.Itoa(months)
						ui.Button(value).Key(value).Tooltip(l10n.T("保留最近 ") + value + l10n.T(" 个月")).Disabled(func() bool {
							a.state.Track()
							return a.cleanupBusy
						}).OnClick(func() {
							defer a.state.Refresh()
							a.monthsInput = value
							a.previewCleanup()
						})
					}
				})
				ui.Dynamic(func() {
					a.state.Track()
					if a.cleanupPlan != nil {
						ui.Text(l10n.T("清理界限：")+a.cleanupPlan.Before.Format("2006-01-02 15:04")+l10n.T(" 之前")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					}
				})
				ui.Text(func() string { a.state.Track(); return l10n.T(a.cleanupMessage) }).Style(s.MaxLines(3))
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					ui.Button(l10n.T("关闭清理")).Disabled(func() bool {
						a.state.Track()
						return a.cleanupBusy
					}).OnClick(func() {
						defer a.state.Refresh()
						a.cleanupOpen = false
					})
					ui.PrimaryButton(l10n.T("一键清理")).Disabled(func() bool {
						a.state.Track()
						return a.cleanupBusy || a.cleanupPlan == nil || len(a.cleanupPlan.Candidates) == 0
					}).OnClick(func() {
						defer a.state.Refresh()
						a.requestCleanup()
					})
				})
			})
		})
	})
}
