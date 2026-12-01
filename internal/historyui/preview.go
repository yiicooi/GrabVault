package historyui

import (
	"context"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
)

func (a *Controller) loadPreview(e history.Entry) {
	a.previewVersion++
	version := a.previewVersion
	if a.previewCancel != nil {
		a.previewCancel()
	}
	ctx, cancel := context.WithCancel(a.config.Context)
	a.previewCancel = cancel
	if a.previewGate == nil {
		a.previewGate = make(chan struct{}, 1)
	}
	gate := a.previewGate
	a.previewID = e.ID
	a.previewText = "正在读取…"
	a.previewImage = nil
	a.task(func() {
		defer cancel()
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		case <-ctx.Done():
			return
		}
		content, err := a.config.Store.ReadPreview(ctx, e.ID)
		if ctx.Err() != nil {
			return
		}
		var bm *ui.Bitmap
		var text string
		if err == nil {
			if content.Kind == history.Image {
				bm, err = ui.DecodeBitmapScaled(content.Data, 1200)
			} else {
				text = string(content.Data)
				r := []rune(text)
				if len(r) > 20000 {
					text = string(r[:20000]) + "\n\n（预览已截断，复制会保留完整内容）"
				}
			}
		}
		if ctx.Err() != nil {
			return
		}
		a.update(func() {
			if a.previewID != e.ID || a.previewVersion != version || (a.win != nil && a.win.IsDestroyed()) {
				return
			}
			if err != nil {
				a.previewText = "读取失败：" + err.Error()
				return
			}
			a.previewText, a.previewImage = text, bm
		})
	})
}
