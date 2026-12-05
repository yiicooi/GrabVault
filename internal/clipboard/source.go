package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"

	"grabvault/internal/history"
	"grabvault/internal/platform"
)

var ErrChanged = errors.New("clipboard changed while reading")
var ErrConcealed = errors.New("clipboard content is concealed")

type ClipboardSource interface {
	Watch(func()) func()
	Read(context.Context) (history.Content, error)
	Write(context.Context, history.Content) error
}
type Native struct{}

func (Native) Watch(fn func()) func() { return mygo.Clipboard.OnChanged(fn) }
func (Native) Read(ctx context.Context) (history.Content, error) {
	if err := ctx.Err(); err != nil {
		return history.Content{}, err
	}
	var content history.Content
	var err error
	mygo.RunOnMain(func() {
		if ctx.Err() != nil {
			err = ctx.Err()
			return
		}
		before := platform.ClipboardSequence()
		if platform.ClipboardConcealed() {
			err = ErrConcealed
			return
		}
		var data transfer.Data
		data, err = mygo.Clipboard.Read(transfer.FileList, transfer.URIList, transfer.PNG, transfer.Text)
		if err != nil {
			return
		}
		content, err = readContent(data)
		if platform.ClipboardConcealed() {
			err = ErrConcealed
			return
		}
		if before != platform.ClipboardSequence() {
			err = ErrChanged
		}
	})
	if ctx.Err() != nil {
		return content, ctx.Err()
	}
	return content, err
}
func (Native) Write(ctx context.Context, c history.Content) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := contentData(c)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return mygo.Clipboard.Write(data)
}

func readContent(data transfer.Data) (history.Content, error) {
	paths, err := data.Files()
	if err != nil && !errors.Is(err, transfer.ErrFormat) {
		return history.Content{}, err
	}
	if len(paths) > 0 {
		return history.NewFiles(paths)
	}
	if format, ok := data.Preferred(transfer.PNG, transfer.Text); ok {
		payload, err := data.Read(format)
		kind := history.Text
		if format == transfer.PNG {
			kind = history.Image
		}
		return history.Content{Kind: kind, Data: payload}, err
	}
	return history.Content{}, history.ErrEmpty
}

// Validate every path before replacing the system clipboard; a missing file
// leaves its previous contents available and reports which item disappeared.
func contentData(c history.Content) (transfer.Data, error) {
	if c.Kind == history.Files {
		paths, err := c.FilePaths()
		if err != nil {
			return transfer.Data{}, err
		}
		for _, path := range paths {
			if _, err := os.Stat(path); err != nil {
				return transfer.Data{}, fmt.Errorf("无法复制“%s”：文件或文件夹已移动、删除或无法访问：%w", filepath.Base(path), err)
			}
		}
		return transfer.FileData(paths...)
	}
	f := transfer.Text
	switch c.Kind {
	case history.Image:
		f = transfer.PNG
	case history.Text:
	default:
		return transfer.Data{}, history.ErrEmpty
	}
	return transfer.New(transfer.NewItem(transfer.Bytes(f, c.Data))), nil
}
