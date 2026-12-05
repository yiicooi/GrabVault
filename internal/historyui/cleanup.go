package historyui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/uikit"
)

func (a *Controller) openCleanup() {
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

func (a *Controller) cleanupView(c *ui.Context) {
	panel := ui.Modal(c, &a.cleanupOpen, func() {
		ui.Column(c).Width(460).MaxWidthPercent(100).Gap(12).Children(func() {
			ui.Text(c, l10n.T("按月份清理历史")).FontSize(20).Bold()
			ui.Text(c, l10n.T("仅删除没有备注、没有收藏且没有置顶的旧记录。")).MaxLines(2).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, l10n.T("保留最近"))
				if ui.TextInput(c.Key("cleanup-months"), &a.monthsInput).Label(l10n.T("保留月份")).Width(78).Disabled(a.cleanupBusy).Changed() {
					a.previewCleanup()
				}
				ui.Text(c, l10n.T("个月"))
				for _, months := range []int{1, 3, 6, 12} {
					value := strconv.Itoa(months)
					if ui.Button(c.Key(value), value).Tooltip(l10n.T("保留最近 ") + value + l10n.T(" 个月")).Disabled(a.cleanupBusy).Clicked() {
						a.monthsInput = value
						a.previewCleanup()
					}
				}
			})
			if a.cleanupPlan != nil {
				ui.Text(c, l10n.T("清理界限：")+a.cleanupPlan.Before.Format("2006-01-02 15:04")+l10n.T(" 之前")).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			ui.Text(c, l10n.T(a.cleanupMessage)).MaxLines(3)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, l10n.T("关闭清理")).Disabled(a.cleanupBusy).Clicked() {
					a.cleanupOpen = false
				}
				if ui.PrimaryButton(c, l10n.T("一键清理")).Disabled(a.cleanupBusy || a.cleanupPlan == nil || len(a.cleanupPlan.Candidates) == 0).Clicked() {
					a.requestCleanup()
				}
			})
		})
	})
	if panel.Dismissed() && a.cleanupBusy {
		a.cleanupOpen = true
	}
}
