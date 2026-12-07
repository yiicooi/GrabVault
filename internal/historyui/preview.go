package historyui

import (
	"context"

	"github.com/egoist/mygo/ui"

	"grabvault/internal/codeinfo"
	"grabvault/internal/history"
)

func (a *Controller) loadPreview(e history.Entry) {
	defer a.state.Refresh()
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
	a.previewLoading, a.previewTruncated = true, false
	a.previewImage = nil
	a.previewCode, a.previewFiles, a.previewError = nil, nil, false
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
		var code *codePreview
		var files []string
		var textTruncated bool
		if err == nil {
			if content.Kind == history.Image {
				bm, err = ui.DecodeBitmapScaled(content.Data, 1200)
			} else if content.Kind == history.Files {
				files, err = content.FilePaths()
			} else {
				text = string(content.Data)
				r := []rune(text)
				truncated := len(r) > 20000
				if len(r) > 20000 {
					text = string(r[:20000])
				}
				language, detected := codeinfo.Detect(text)
				if detected || e.Category == history.Code {
					code = prepareCode(text, language, truncated)
				} else {
					textTruncated = truncated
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
			a.previewLoading = false
			if err != nil {
				a.previewText = "读取失败：" + err.Error()
				a.previewError = true
				return
			}
			a.previewText, a.previewImage = text, bm
			a.previewTruncated = textTruncated
			a.previewCode, a.previewFiles = code, files
		})
	})
}
