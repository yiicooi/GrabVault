package capture

import (
	"context"
	"errors"
	"image"
	"image/draw"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/history"
	"grabvault/internal/l10n"
	"grabvault/internal/ocr"
	"grabvault/internal/uikit"
)

var ocrIcon = uikit.ActionSVG(`<path d="M8 3H3v5M16 3h5v5M21 16v5h-5M8 21H3v-5M8 8h8M12 8v9M9 17h6"/>`, false)

type ocrSession struct {
	editor                   *Editor
	source                   *image.RGBA
	area                     image.Rectangle
	text, message            string
	running, copying, closed bool
	cancel                   context.CancelFunc
	epoch                    uint64
}

// Snapshot the original physical pixels, never the preview or rendered marks.
func (e *Editor) beginOCR() *ocrSession {
	defer e.state.Refresh()
	if e.closed || e.busy || e.ocr != nil || e.doc == nil || e.owner != nil && e.owner.dragging {
		return nil
	}
	area := e.exportArea().Intersect(e.doc.Base.Bounds())
	if area.Empty() {
		e.message = "请先选择截图区域"
		return nil
	}
	e.commitText()
	source := image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
	draw.Draw(source, source.Bounds(), e.doc.Base, area.Min, draw.Src)
	s := &ocrSession{editor: e, source: source, area: area}
	e.ocr = s
	return s
}

func (e *Editor) extractText() {
	if e.ocr != nil {
		e.ocr.start()
		return
	}
	s := e.beginOCR()
	if s == nil {
		return
	}
	s.start()
	s.invalidate()
}

func (s *ocrSession) active() bool { return !s.closed && !s.editor.closed && s.editor.ocr == s }

func (s *ocrSession) start() {
	defer s.editor.state.Refresh()
	if !s.active() || s.running || s.copying || s.editor.busy || s.editor.owner != nil && s.editor.owner.dragging {
		return
	}
	e := s.editor
	e.commitText()
	area := e.exportArea().Intersect(e.doc.Base.Bounds())
	if area.Empty() {
		return
	}
	if s.source == nil || s.area != area {
		s.source = image.NewRGBA(image.Rect(0, 0, area.Dx(), area.Dy()))
		draw.Draw(s.source, s.source.Bounds(), e.doc.Base, area.Min, draw.Src)
		s.area = area
	}
	e.busy = true
	ctx, cancel := context.WithTimeout(s.editor.host.config.Context, ocr.Timeout)
	s.cancel = cancel
	s.epoch++
	epoch := s.epoch
	s.running, s.text, s.message = true, "", "正在本地识别文字…"
	source, engine := s.source, s.editor.host.config.OCR
	s.editor.host.config.Task(func() {
		var text string
		var err error
		if engine == nil {
			err = ocr.ErrUnavailable
		} else {
			text, err = engine.Recognize(ctx, source)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		cancel()
		s.editor.host.config.Update(func() {
			defer s.editor.state.Refresh()
			if !s.active() || epoch != s.epoch {
				return
			}
			s.editor.busy = false
			s.running = false
			s.message = "识别完成，可编辑后复制"
			switch {
			case errors.Is(err, context.DeadlineExceeded):
				s.message = "识别超时，请缩小区域后重试"
			case errors.Is(err, context.Canceled):
				s.message = "已取消识别"
			case err != nil:
				s.message = err.Error()
			case strings.TrimSpace(text) == "":
				s.message = "未识别到文字，可调整选区后重试"
			default:
				s.text = text
			}
			s.invalidate()
		})
	})
}

func (s *ocrSession) invalidate() {
	s.editor.state.Refresh()
	if win := s.editor.win; win != nil && !win.IsDestroyed() {
		win.Invalidate()
	}
}

func (s *ocrSession) dispose() {
	defer s.editor.state.Refresh()
	if s.closed {
		return
	}
	s.closed = true
	s.epoch++
	if s.cancel != nil {
		s.cancel()
	}
	s.source, s.text = nil, ""
}

func (s *ocrSession) back() {
	if !s.active() || s.copying {
		return
	}
	e := s.editor
	if s.running {
		e.busy = false
	}
	s.dispose()
	e.ocr = nil
	if e.host.config.Quitting() {
		return
	}
	s.invalidate()
	e.canvas.Focus()
	if e.win != nil && !e.win.IsDestroyed() {
		e.win.Focus()
	}
}

// Results belong to the captured area. Keep the sidebar open when the crop
// changes, but require recognition of the new area before copying its text.
func (s *ocrSession) regionChanged() {
	defer s.editor.state.Refresh()
	if !s.active() || s.editor.exportArea() == s.area {
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.epoch++
	if s.running {
		s.editor.busy = false
	}
	s.running, s.text, s.source = false, "", nil
	s.message = "选区已变化，请重新识别"
	s.invalidate()
}

func (s *ocrSession) copyText() {
	defer s.editor.state.Refresh()
	if !s.active() || s.running || s.copying || s.editor.busy || strings.TrimSpace(s.text) == "" {
		return
	}
	config := s.editor.host.config
	ctx, cancel := context.WithCancel(config.Context)
	s.cancel = cancel
	s.copying, s.message = true, "正在复制文字…"
	s.editor.busy = true
	content := history.Content{Kind: history.Text, Name: "截图文字 " + time.Now().Format("2006-01-02 15:04:05"), Data: []byte(s.text)}
	recordHistory, closeAfter := !config.Paused(), config.Settings().CloseEditorAfterCopy
	config.Task(func() {
		err := ctx.Err()
		if err == nil {
			err = config.Clipboard.Write(ctx, content)
		}
		var recorded history.Entry
		var historyErr error
		if err == nil && recordHistory {
			recorded, historyErr = config.Store.Add(ctx, content)
		}
		cancel()
		config.Update(func() {
			defer s.editor.state.Refresh()
			if !s.active() {
				return
			}
			s.copying = false
			s.editor.busy = false
			if err != nil {
				s.message = "复制失败：" + err.Error()
				s.invalidate()
				return
			}
			s.message = "已复制，按 Ctrl+V 粘贴"
			if historyErr != nil {
				s.message += "；未写入历史：" + historyErr.Error()
				config.Report(historyErr)
			} else if !recordHistory {
				s.message += "；记录已暂停，未写入历史"
			} else {
				config.CapacityAvailable()
			}
			config.HistoryChanged(recorded.ID)
			if closeAfter && historyErr == nil {
				config.Notice(s.message, false)
				e := s.editor
				s.dispose()
				e.ocr, e.busy = nil, false
				e.close()
			} else {
				s.invalidate()
			}
		})
	})
}

func (s *ocrSession) view() {
	s.editor.state.Mount()
	s.sidebar(0, 0)
}

func (s *ocrSession) sidebar(w, h float32) {
	if s.closed {
		return
	}
	panel := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12), style.Gap(10), style.Background(style.Palette.Surface))
	size := panel.Size()
	panel.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(28), style.NoShrink(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(l10n.T("提取文字")).Style(style.FontSize(18), style.FontWeight(style.Bold), style.Grow(1))
			uikit.IconAction(closeIcon, "收起文字侧栏", false, false).Tooltip(func() string {
				s.editor.state.Track()
				if s.running {
					return l10n.T("取消识别并收起侧栏 · Esc")
				}
				return l10n.T("收起侧栏 · Esc")
			}).Style(style.Width(28), style.Height(28)).Disabled(func() bool { s.editor.state.Track(); return s.copying }).OnClick(s.back)
		})
		ui.ScrollView().Key("ocr-sidebar-scroll").Style(style.Grow(1), style.Basis(0), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(func() style.Length {
				sz := size.Get()
				actions := float32(32)
				if sz.Width < 260 {
					actions = 72
				}
				return style.Px(max(160, sz.Height-28-actions-44))
			}), style.Gap(10)).Children(func() {
				ui.Text(l10n.T("识别自原始截图 · 忽略所有标注，包括马赛克")).Style(style.FontSize(11), style.MaxLines(3), style.TextColor(style.Palette.TextMuted))
				uikit.TextArea(&s.editor.state, &s.text).Placeholder(l10n.T("识别结果将显示在这里，可编辑后复制")).Key("ocr-result").Label(l10n.T("识别结果")).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(60)).AutoFocus().Disabled(func() bool { s.editor.state.Track(); return s.running || s.copying })
				ui.Text(func() string { s.editor.state.Track(); return l10n.T(s.message) }).Label(l10n.T("识别状态")).Style(style.FontSize(12), style.MaxLines(3), style.TextColor(style.Palette.TextMuted))
			})
		})
		ui.DynamicOn(func() bool {
			width := size.Get().Width
			if width == 0 {
				width = w
			}
			return width < 260
		}, func(narrow bool) {
			height := float32(32)
			direction := style.Horizontal
			if narrow {
				height = 72
				direction = style.Vertical
			}
			ui.Box().Style(style.Direction(direction), style.Width(style.Fill), style.Height(height), style.NoShrink(true), style.Gap(8)).Children(func() {
				ui.Button(l10n.T("重新识别")).Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0)).Disabled(func() bool { s.editor.state.Track(); return s.running || s.copying || s.editor.busy }).OnClick(s.start)
				ui.PrimaryButton(l10n.T("复制文字")).Style(style.Width(style.Fill), style.Grow(1), style.MinWidth(0)).Disabled(func() bool {
					s.editor.state.Track()
					return s.running || s.copying || s.editor.busy || strings.TrimSpace(s.text) == ""
				}).OnClick(s.copyText)
			})
		})
	})
}
