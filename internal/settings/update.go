package settings

import (
	"context"
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/update"
)

func (a *Controller) cancelUpdate() {
	if a.updateInstalling {
		return
	}
	a.updateRevision++
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	if a.updateChecking || a.updateDownloading {
		a.updateStatus = "已取消更新操作"
	}
	a.updateChecking, a.updateDownloading = false, false
	if a.updatePackage.Path != "" {
		a.updateStatus = "更新下载已清理，请重新下载"
	}
	a.updatePackage.Cleanup()
	a.updatePackage = update.Package{}
}
func (a *Controller) checkUpdate() {
	if a.config.Updates == nil || a.updateChecking || a.updateDownloading || a.updateInstalling {
		return
	}
	a.cancelUpdate()
	revision := a.updateRevision
	ctx, cancel := context.WithCancel(a.config.Context)
	a.updateCancel = cancel
	a.updateChecking = true
	a.updateRelease = nil
	a.updateStatus = "正在检查更新…"
	a.config.Task(func() {
		release, err := a.config.Updates.Check(ctx, a.config.Version)
		a.config.Update(func() {
			if revision != a.updateRevision {
				return
			}
			cancel()
			a.updateChecking = false
			a.updateCancel = nil
			if err != nil {
				a.updateStatus = "检查更新失败：" + err.Error()
			} else {
				a.updateRelease = &release
				if release.Available {
					a.updateStatus = fmt.Sprintf("发现新版本 v%s", release.Version)
				} else {
					a.updateStatus = "当前已是最新版本"
				}
			}
			a.invalidate()
		})
	})
}
func (a *Controller) downloadUpdate() {
	if a.updateRelease == nil || !a.updateRelease.Available || a.config.Updates == nil || a.updateDownloading || a.updateInstalling || a.updatePackage.Path != "" {
		return
	}
	release := *a.updateRelease
	revision := a.updateRevision
	ctx, cancel := context.WithCancel(a.config.Context)
	a.updateCancel = cancel
	a.updateDownloading = true
	a.updateStatus = "正在下载更新…"
	a.updateProgress = update.Progress{}
	a.config.Task(func() {
		pkg, err := a.config.Updates.Download(ctx, release, func(p update.Progress) {
			a.config.Update(func() {
				if revision == a.updateRevision {
					a.updateProgress = p
					a.invalidate()
				}
			})
		})
		a.config.Update(func() {
			if revision != a.updateRevision {
				pkg.Cleanup()
				return
			}
			cancel()
			a.updateDownloading = false
			a.updateCancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					a.updateStatus = "已取消更新操作"
				} else {
					a.updateStatus = "下载更新失败：" + err.Error()
				}
			} else {
				a.updatePackage = pkg
				a.updateStatus = "下载已完成，校验通过"
			}
			a.invalidate()
		})
	})
}
func (a *Controller) installUpdate() {
	if a.updatePackage.Path == "" || a.Busy() || a.recording != "" {
		return
	}
	if a.config.CaptureActive() {
		a.updateStatus = "请先完成或关闭当前截图"
		return
	}
	a.updateInstalling = true
	a.updateStatus = "正在准备更新，请稍候…"
	pkg := a.updatePackage
	a.config.Task(func() {
		err := a.config.InstallUpdate(a.config.Context, pkg)
		a.config.Update(func() {
			if err != nil {
				a.updateInstalling = false
				a.updateStatus = "安装更新失败：" + err.Error()
				a.invalidate()
				return
			}
			a.config.QuitForUpdate()
		})
	})
}
func (a *Controller) about(c *ui.Context) {
	a.card(c, "版本与更新", func() {
		ui.Text(c, "GrabVault v"+a.config.Version).FontSize(16).FontWeight(650)
		switch a.config.UpdateMode {
		case update.Installer:
			a.hint(c, "安装版 · Windows x64")
		case update.Portable:
			a.hint(c, "便携版 · Windows x64")
		default:
			a.hint(c, "当前平台请前往发布页面下载更新。")
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, a.tr(c, "检查更新")).Label(a.tr(c, "检查更新")).Disabled(a.config.Updates == nil || a.updateChecking || a.updateDownloading || a.updateInstalling).Clicked() {
				a.checkUpdate()
			}
			if ui.Button(c, a.tr(c, "发布页面")).Disabled(a.updateInstalling).Clicked() {
				url := update.ReleasesURL
				if a.updateRelease != nil {
					url = a.updateRelease.URL
				}
				a.report(a.config.OpenRelease(url))
			}
		})
		ui.Text(c, a.tr(c, a.updateStatus)).FontSize(12).MaxLines(4)
		if a.updateDownloading {
			p := a.updateProgress
			if p.Total > 0 {
				ui.Text(c, fmt.Sprintf("%.1f / %.1f MB · %d%%", float64(p.Downloaded)/1e6, float64(p.Total)/1e6, 100*p.Downloaded/p.Total)).FontSize(11)
			}
		}
		if a.updateChecking || a.updateDownloading {
			if ui.Button(c, a.tr(c, "取消更新操作")).Clicked() {
				a.cancelUpdate()
			}
		}
		if a.updateRelease != nil && a.updateRelease.Available && a.updateRelease.Mode != update.Unsupported && !a.updateDownloading {
			if a.updatePackage.Path == "" {
				if ui.PrimaryButton(c, a.tr(c, "下载更新")).Disabled(a.updateInstalling).Clicked() {
					a.downloadUpdate()
				}
			} else {
				text := "立即更新并重启"
				if a.updatePackage.Mode == update.Installer {
					text = "退出并安装更新"
				}
				if ui.PrimaryButton(c, a.tr(c, text)).Disabled(a.Busy() || a.recording != "" || a.config.CaptureActive()).Clicked() {
					a.installUpdate()
				}
			}
			if a.config.UpdateMode == update.Installer {
				a.hint(c, "更新时将退出 GrabVault 并打开安装程序，历史数据保留。")
			} else {
				a.hint(c, "更新时将退出 GrabVault，替换当前目录中的程序文件并重启，历史数据保留。")
			}
		}
	})
	if a.updateRelease != nil && a.updateRelease.Notes != "" {
		a.card(c, "更新说明", func() { ui.Text(c, a.updateRelease.Notes).FontSize(12).MaxLines(30).Selectable() })
	}
}
