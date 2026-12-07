package capture

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"grabvault/internal/annotate"
	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/platform"
)

func (e *Editor) export(save bool) {
	defer e.state.Refresh()
	if e.busy || e.closed || e.owner != nil && e.owner.dragging {
		return
	}
	e.commitText()
	if e.draft != nil {
		e.doc.Add(*e.draft)
		e.draft = nil
		e.render()
	}
	area := e.exportArea()
	if area.Empty() {
		e.message = "请先选择截图区域"
		return
	}
	e.busy = true
	e.message = "正在生成 PNG…"
	marks := append([]annotate.Mark(nil), e.doc.Marks...)
	base := e.doc.Base
	name := "截图 " + time.Now().Format("2006-01-02 15:04:05")
	e.host.config.Task(func() {
		var path string
		var err error
		if save {
			path, err = e.saveDialog()
			if err == nil && path == "" {
				e.win.Update(func() { defer e.state.Refresh(); e.busy = false; e.message = "已取消保存" })
				return
			}
		}
		var b bytes.Buffer
		if err == nil {
			im := renderRegion(base, marks, area)
			err = png.Encode(&b, im)
		}
		content := history.Content{Kind: history.Image, Name: name, Data: b.Bytes()}
		if err == nil {
			if save {
				err = savePNG(e.host.config.Context, path, content.Data)
			} else {
				err = e.host.config.Clipboard.Write(e.host.config.Context, content)
			}
		}
		var historyErr error
		var recorded history.Entry
		recordHistory := !e.host.config.Paused()
		if err == nil && recordHistory {
			recorded, historyErr = e.host.config.Store.Add(e.host.config.Context, content)
		}
		e.win.Update(func() {
			defer e.state.Refresh()
			e.busy = false
			if e.closed {
				return
			}
			if err != nil {
				e.message = "复制失败：" + err.Error()
				if save {
					e.message = "保存失败：" + err.Error()
				}
				return
			}
			e.message = "已复制，按 Ctrl+V 粘贴"
			if save {
				e.message = "已保存：" + filepath.Base(path)
			}
			if historyErr != nil {
				e.message += "；未写入历史：" + historyErr.Error()
				e.host.config.Report(historyErr)
			} else if !recordHistory {
				e.message += "；记录已暂停，未写入历史"
			} else {
				e.host.config.CapacityAvailable()
			}
			if !save && historyErr == nil && recorded.ID > 0 {
				e.host.config.HistoryChanged(recorded.ID)
			} else {
				e.host.config.HistoryChanged(0)
			}
			// Keep failures visible so the user can distinguish a successful
			// clipboard write from a failed history write, and can retry.
			if !save && historyErr == nil && e.host.config.Settings().CloseEditorAfterCopy {
				e.host.config.Notice(e.message, false)
				e.close()
			}
		})
	})
}

func (e *Editor) saveDialog() (string, error) {
	owner := e.owner
	if owner != nil {
		mygo.RunOnMain(func() {
			for _, win := range owner.windows {
				win.Hide()
			}
		})
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: e.win, Title: l10n.T("保存截图"), DefaultPath: "GrabVault-" + time.Now().Format("20060102-150405") + ".png", Filters: []mygo.FileFilter{{Name: l10n.T("PNG 图片"), Extensions: []string{"png"}}}})
	if owner != nil {
		mygo.RunOnMain(func() {
			if owner.closed {
				return
			}
			for _, win := range owner.windows {
				win.Show()
			}
			if e.win != nil {
				e.win.Focus()
			}
		})
	}
	return path, err
}

func savePNG(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if filepath.Ext(path) == "" {
		path += ".png"
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".grabvault-*.png")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return platform.ReplaceFile(tmp, path)
}
