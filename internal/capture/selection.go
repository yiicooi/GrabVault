package capture

import (
	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"grabvault/internal/l10n"
	"grabvault/internal/platform"
	"grabvault/internal/uikit"
)

type frozen struct {
	display platform.Display
	image   *image.RGBA
	bitmap  *ui.Bitmap
}

type selection struct {
	state         uikit.State
	host          *Controller
	frames        []frozen
	windows       []*mygo.Window
	returnWindows []*mygo.Window
	closed        bool
	active        int
	start, end    image.Point
	dragging      bool
	selected      bool
	dragMode      selectionDrag
	dragTolerance int
	dragFrom      image.Point
	dragArea      image.Rectangle
	beforeDrag    selectionState
	cursor        style.CursorShape
	canvases      []ui.Element
	edit          *Editor
	editIndex     int
}

func (s *selection) open() {
	for i, f := range s.frames {
		index := i
		win := mygo.NewWindow(mygo.WindowOptions{Title: l10n.T("GrabVault · 截图与标注，Enter 复制，Esc 取消"), Width: f.image.Bounds().Dx(), Height: f.image.Bounds().Dy(), Frameless: true, AlwaysOnTop: true, SkipTaskbar: true, Hidden: true, DisableResize: true, Content: ui.View(func() { s.view(index) })})
		uikit.SetWindowIcon(win)
		s.windows = append(s.windows, win)
		if s.edit != nil && s.editIndex == index {
			s.edit.win = win
		}
		win.OnClose(func(e *mygo.CloseEvent) {
			if !s.host.config.Quitting() {
				e.PreventDefault()
				s.cancel()
			}
		})
		win.OnReadyToShow(func() {
			if s.closed {
				return
			}
			if err := platform.PlaceOverlay(win.NativeHandle(), s.frames[index].display); err != nil {
				s.cancel()
				s.host.config.Report(err)
				return
			}
			win.Show()
			win.Focus()
		})
	}
}

func (s *selection) destroy() {
	s.state.Reset()

	if s.closed {
		return
	}
	s.closed = true
	s.dropEditor()
	for _, win := range s.windows {
		win.Destroy()
	}
	s.windows = nil
	s.canvases = nil
	s.host.selection = nil
	s.host.capturing = false
}

func (s *selection) cancel() {
	defer s.state.Refresh()
	if s.closed {
		return
	}
	s.destroy()
	restoreWindows(s.returnWindows)
	s.frames, s.returnWindows = nil, nil
	if !s.host.config.Quitting() {
		s.host.config.HistoryChanged(0)
	}
	// A long adjustment can outlive the original hide timer. Recheck idle
	// resources now that the capture no longer needs the history window.
	s.host.config.Finished()
}

// Complete the selected capture without leaving the overlay.
func (s *selection) finish(index int) {
	if s.closed || !s.selected || s.dragging || index != s.active {
		return
	}
	if e := s.ensureEditor(index); e != nil {
		e.export(false)
	}
}
